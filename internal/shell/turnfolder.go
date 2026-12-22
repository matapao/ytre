package shell

// A driver on this computer works in the turn's folder. One in the cloud can't see
// it, so its turn gets the folder as tools: what is in it, and to read and
// write a file. Nothing outside it is reached, no hidden name and no link,
// except that it reads the turn's own long answers from its sources
// (sources.go) by the full path it was told.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/drivers"
)

const (
	maxFolderList  = 1000
	maxFolderText  = 200_000 // of a file, each read
	maxFolderImage = 3 << 20
	maxFolderFile  = 32 << 20 // read or written
)

// seesFolder says whether the turn's driver gets the folder as tools: one in
// the cloud, when the turn has a folder worth seeing.
func (ts *turns) seesFolder(t *turn) bool {
	return drivers.Cloud(t.spec.driver.Kind) && !t.spec.ownerChat && t.spec.choice == nil && (t.spec.Folder != "none" || len(t.spec.Files) > 0)
}

func addFolderTools(srv *mcp.Server, t *turn) {
	file := strProp("The file, as folder_list names it")
	tool := func(name, about string, readOnly bool, properties map[string]any, required []string, do func(root *os.Root, args map[string]any) *mcp.CallToolResult) {
		srv.AddTool(&mcp.Tool{Name: name, Description: about, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly}, InputSchema: map[string]any{"type": "object", "properties": properties, "required": required}},
			toolHandler(func(ctx context.Context, args map[string]any) *mcp.CallToolResult {
				t.mu.Lock()
				dir, answers := t.dir, t.answers
				t.mu.Unlock()
				if name == "folder_read" && answers != "" {
					if p, _ := args["path"].(string); filepath.IsAbs(p) && filepath.Dir(p) == answers {
						dir, args["path"] = answers, filepath.Base(p)
					}
				}
				root, err := confinedRoot(dir)
				if err != nil || ctx.Err() != nil {
					return errorResult("The folder can't be opened.")
				}
				defer func() { _ = root.Close() }()
				return do(root, args)
			}))
	}
	tool("folder_list", "List the files in this task's working folder, with their sizes in bytes.", true, map[string]any{}, []string{},
		func(root *os.Root, _ map[string]any) *mcp.CallToolResult { return folderList(root) })
	tool("folder_read", "Read a file in this task's working folder: text, or a picture.", true, map[string]any{
		"path": file, "offset": map[string]any{"type": "integer", "minimum": 0, "description": "The byte to begin at, for a long file"}}, []string{"path"}, folderRead)
	tool("folder_write", "Write a file in this task's working folder, in place of any there by that name.", false, map[string]any{
		"path": file, "text": strProp("What it holds"), "base64": strProp("What it holds, in base64, when it isn't text")}, []string{"path"}, folderWrite)
}

func folderList(root *os.Root) *mcp.CallToolResult {
	var out strings.Builder
	n := 0
	err := fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil //nolint:nilerr // a file that went meanwhile is not in the list
		}
		if n++; n > maxFolderList {
			return fs.SkipAll
		}
		_, _ = fmt.Fprintf(&out, "%s (%d)\n", p, fi.Size())
		return nil
	})
	switch {
	case err != nil:
		return errorResult("The folder can't be read.")
	case n == 0:
		return textResult("The folder is empty.")
	case n > maxFolderList:
		_, _ = fmt.Fprintf(&out, "and more: only the first %d are listed", maxFolderList)
	}
	return textResult(strings.TrimSpace(out.String()))
}

func folderRead(root *os.Root, args map[string]any) *mcp.CallToolResult {
	name, _ := args["path"].(string)
	f, err := appFile(root, path.Clean(name))
	if err != nil {
		return errorResult("There is no such file in the folder.")
	}
	defer func() { _ = f.Close() }()
	b, err := readLimit(f, maxFolderFile)
	if err != nil {
		return errorResult("The file can't be read, or is over %d MB.", maxFolderFile>>20)
	}
	if kind := http.DetectContentType(b); strings.HasPrefix(kind, "image/") && !utf8.Valid(b) {
		switch kind {
		case "image/png", "image/jpeg", "image/gif", "image/webp":
			if len(b) <= maxFolderImage {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{MIMEType: kind, Data: b}}}
			}
		}
	}
	if !utf8.Valid(b) {
		return errorResult("The file isn't text, or a picture that can be shown: %d bytes.", len(b))
	}
	from, _ := args["offset"].(json.Number)
	offset, _ := from.Int64() // none, or one that isn't whole, is 0
	start := int(min(max(offset, 0), int64(len(b))))
	for start < len(b) && !utf8.RuneStart(b[start]) {
		start++
	}
	end := min(start+maxFolderText, len(b))
	for end < len(b) && !utf8.RuneStart(b[end]) {
		end--
	}
	text := string(b[start:end])
	if end < len(b) {
		text += fmt.Sprintf("\n[%d of %d bytes. Read on from offset %d.]", end, len(b), end)
	}
	return textResult(text)
}

func folderWrite(root *os.Root, args map[string]any) *mcp.CallToolResult {
	name, _ := args["path"].(string)
	text, isText := args["text"].(string)
	data, isData := args["base64"].(string)
	b := []byte(text)
	if isText == isData {
		return errorResult("Give the file's text, or its base64.")
	}
	if isData {
		var err error
		if b, err = base64.StdEncoding.DecodeString(data); err != nil {
			return errorResult("That isn't base64.")
		}
	}
	name = path.Clean(name)
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") || dotted(name) {
		return errorResult("That isn't a name a file here can have.")
	}
	if len(b) > maxFolderFile {
		return errorResult("A file is at most %d MB.", maxFolderFile>>20)
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) { // a link could lead to a hidden folder
		if fi, err := root.Lstat(dir); err == nil && !fi.IsDir() {
			return errorResult("That isn't a folder here.")
		}
	}
	if fi, err := root.Lstat(name); err == nil && !fi.Mode().IsRegular() {
		return errorResult("There is something else by that name.")
	}
	if err := atomicUpload(root, name, bytes.NewReader(b)); err != nil {
		return errorResult("The file can't be written.")
	}
	return textResult("Written.")
}
