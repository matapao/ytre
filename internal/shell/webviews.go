package shell

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A View is immutable content: text, figures, charts and tables, never code.
// The page draws it (ui/view.ts). Only the owner can save it or turn it into
// an editable app. A second save always has a separate identity.
type webView struct {
	ID string `json:"id"`
	viewContent
}

type viewContent struct {
	Title   string     `json:"title"`
	Items   []viewItem `json:"items"`
	Sources []string   `json:"sources,omitempty"`
}

// An item is text, or figures, a chart or a table with the text about it.
type viewItem struct {
	Name    string       `json:"name"`
	Detail  string       `json:"detail,omitempty"`
	Figures []viewFigure `json:"figures,omitempty"`
	Chart   *viewChart   `json:"chart,omitempty"`
	Table   *viewTable   `json:"table,omitempty"`
}

type viewFigure struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type viewChart struct {
	Type   string       `json:"type"`
	Unit   string       `json:"unit,omitempty"`
	Labels []string     `json:"labels"`
	Series []viewSeries `json:"series"`
}

type viewSeries struct {
	Name   string     `json:"name"`
	Values []*float64 `json:"values"`
}

type viewTable struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// The preview, save and conversion paths accept content alone, never an ID.
// The error says what to change and never repeats the content.
func readViewContent(b []byte) (viewContent, error) {
	var c viewContent
	if json.Unmarshal(b, &c, json.RejectUnknownMembers(true)) != nil {
		return viewContent{}, errors.New("a View has a title, items and perhaps sources, each field once and with its type")
	}
	if err := c.check(); err != nil {
		return viewContent{}, err
	}
	return c, nil
}

// Match the page's private assignments and protocol-relative user info
// even when they occur in prose rather than a JSON object or URL.
var webViewPrivate = regexp.MustCompile(`(?i)(?:authorization|password|passwd|secret|token|api[_-]?key|private[_-]?key|cookie|credential)['"]?\s*[:=]\s*\S|//[^\s/@?#]+@`)

// A View may name where its content came from. An address says so without a
// sign-in, a query or a value in its fragment, which is where keys travel.
var viewAddress = regexp.MustCompile(`https?://[^\s"'<>]+`)

func plainAddress(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.RawQuery != "" || strings.Contains(u.Fragment, "=") || !reviewableAction(u.Path) {
		return address
	}
	return "address"
}

func viewText(s string, maxRunes int) bool {
	if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > maxRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u200b' || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	// Any address left is refused: the copy for review shortens it.
	s = viewAddress.ReplaceAllStringFunc(s, plainAddress)
	return !webViewPrivate.MatchString(s) && reviewableAction(s)
}

// check holds the same limits as ui/webviews.ts.
func (c *viewContent) check() error {
	plain := func(where string, limit int) error {
		return fmt.Errorf("%s: use plain text on one line, up to %d characters, without keys, credentials or what follows ? in an address", where, limit)
	}
	if !viewText(c.Title, 80) {
		return plain("title", 80)
	}
	if len(c.Items) == 0 || len(c.Items) > 64 {
		return errors.New("items: give 1 to 64")
	}
	if len(c.Sources) > 16 {
		return errors.New("sources: give up to 16")
	}
	for i, source := range c.Sources {
		if !viewText(source, 300) {
			return plain(fmt.Sprintf("sources[%d]", i), 300)
		}
	}
	for i := range c.Items {
		item, where := &c.Items[i], fmt.Sprintf("items[%d]", i)
		if !viewText(item.Name, 100) {
			return plain(where+".name", 100)
		}
		if item.Detail != "" && !viewText(item.Detail, 600) {
			return plain(where+".detail", 600)
		}
		shown := 0
		for _, has := range []bool{len(item.Figures) > 0, item.Chart != nil, item.Table != nil} {
			if has {
				shown++
			}
		}
		if shown > 1 || shown == 0 && item.Detail == "" {
			return errors.New(where + ": give detail, or one of figures, chart and table")
		}
		if len(item.Figures) > 12 {
			return errors.New(where + ".figures: give up to 12")
		}
		for j, f := range item.Figures {
			if !viewText(f.Name, 60) || !viewText(f.Value, 40) {
				return plain(fmt.Sprintf("%s.figures[%d]", where, j), 40)
			}
		}
		if item.Chart != nil {
			if err := item.Chart.check(); err != nil {
				return fmt.Errorf("%s.chart: %w", where, err)
			}
		}
		if item.Table != nil {
			if err := item.Table.check(); err != nil {
				return fmt.Errorf("%s.table: %w", where, err)
			}
		}
	}
	return nil
}

func (c *viewChart) check() error {
	most := map[string]int{"line": 400, "bar": 60}[c.Type]
	switch {
	case most == 0:
		return errors.New("type is line or bar")
	case len(c.Labels) == 0 || len(c.Labels) > most:
		return fmt.Errorf("a %s chart has 1 to %d labels", c.Type, most)
	case len(c.Series) == 0 || len(c.Series) > 6:
		return errors.New("give 1 to 6 series")
	case c.Unit != "" && !viewText(c.Unit, 60):
		return errors.New("unit: use plain text, up to 60 characters")
	}
	for _, label := range c.Labels {
		if !viewText(label, 60) {
			return errors.New("labels: use plain text, up to 60 characters each")
		}
	}
	for i, s := range c.Series {
		if !viewText(s.Name, 60) {
			return fmt.Errorf("series[%d].name: use plain text, up to 60 characters", i)
		}
		if len(s.Values) != len(c.Labels) {
			return fmt.Errorf("series[%d] has %d values for %d labels: give one for each, null where there is none", i, len(s.Values), len(c.Labels))
		}
		given := false
		for _, v := range s.Values {
			if v != nil {
				if math.Abs(*v) > 1e15 {
					return fmt.Errorf("series[%d]: a value is too large to draw", i)
				}
				given = true
			}
		}
		if !given {
			return fmt.Errorf("series[%d] has no values", i)
		}
	}
	return nil
}

func (t *viewTable) check() error {
	if len(t.Columns) == 0 || len(t.Columns) > 12 || len(t.Rows) == 0 || len(t.Rows) > 200 {
		return errors.New("give 1 to 12 columns and 1 to 200 rows")
	}
	for _, name := range t.Columns {
		if !viewText(name, 60) {
			return errors.New("columns: use plain text, up to 60 characters each")
		}
	}
	for i, row := range t.Rows {
		if len(row) != len(t.Columns) {
			return fmt.Errorf("rows[%d] has %d cells for %d columns", i, len(row), len(t.Columns))
		}
		for _, cell := range row {
			if cell != "" && !viewText(cell, 200) {
				return fmt.Errorf("rows[%d]: use plain text, up to 200 characters a cell, without keys or credentials", i)
			}
		}
	}
	return nil
}

const maxWebViewStore = 4 << 20

var webViewID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *shell) webViewsFile() string { return filepath.Join(s.data, "webviews.json") }

// vmu serializes saves and deletion with fresh reads for paired guests.
func (s *shell) webViewsLocked() ([]webView, error) {
	b, err := readStored(s.webViewsFile(), maxWebViewStore)
	if errors.Is(err, os.ErrNotExist) {
		return []webView{}, nil
	}
	var views []webView
	if err != nil || json.Unmarshal(b, &views, json.RejectUnknownMembers(true)) != nil || views == nil {
		return nil, errors.New("cannot read the saved Views")
	}
	seen := make(map[string]bool)
	for _, v := range views {
		if !webViewID.MatchString(v.ID) || seen[v.ID] || v.check() != nil {
			return nil, errors.New("invalid saved View")
		}
		seen[v.ID] = true
	}
	return views, nil
}

func (s *shell) savedWebViews() ([]webView, error) {
	s.vmu.Lock()
	defer s.vmu.Unlock()
	return s.webViewsLocked()
}

func (s *shell) webViewByID(id string) (webView, error) {
	if !webViewID.MatchString(id) {
		return webView{}, errNotFound
	}
	views, err := s.savedWebViews()
	if err != nil {
		return webView{}, err
	}
	for _, v := range views {
		if v.ID == id {
			return v, nil
		}
	}
	return webView{}, errNotFound
}

func (s *shell) webViews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Context().Value(deviceKey{}) != nil {
		http.NotFound(w, r)
		return
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		views, err := s.savedWebViews()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"views": views})
		return
	}
	var v webView
	if r.Method == "POST" {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err == nil {
			v.viewContent, err = readViewContent(b)
		}
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if r.URL.Path == "/shell/webviews/convert" {
			app, err := s.convertWebView(v.viewContent)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": "cannot create the app"})
				return
			}
			writeJSON(w, 200, map[string]string{"id": app.ID})
			return
		}
	}
	lockedReply(w, &s.vmu, func() (int, any) {
		views, err := s.webViewsLocked()
		if err != nil {
			return 500, err
		}
		if r.Method == "POST" {
			v.ID = randID()
			views = append(views, v)
		} else {
			i := slices.IndexFunc(views, func(v webView) bool { return v.ID == r.PathValue("id") })
			if i < 0 {
				return 404, nil
			}
			views = slices.Delete(views, i, i+1)
		}
		b, err := json.Marshal(views)
		if len(b) > maxWebViewStore {
			return 413, errors.New("the saved Views take too much space")
		}
		if err != nil || writeStored(s.webViewsFile(), b) != nil {
			return 500, errors.New("cannot save the View")
		}
		if r.Method == "DELETE" {
			return 204, nil
		}
		return 200, v
	})
}

// An app made from a View keeps its content in view.json and draws it with a
// copy of the page's own view.js, so both can be changed in Creator.
const viewAppScript = `import { drawView, viewStyle } from "./view.js";

const style = document.createElement("style");
style.textContent = viewStyle;
document.head.append(style);
const content = await fetch("view.json");
document.body.append(drawView(await content.json(), navigator.language));
`

func (s *shell) convertWebView(c viewContent) (AppInfo, error) {
	dir, err := aside(s.data)
	if err != nil {
		return AppInfo{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	id := "task-" + randID()
	manifest, _ := json.Marshal(map[string]string{"id": id, "name": oneLine(c.Title, maxAppNameRunes), "version": "1.0.0"})
	content, err := json.Marshal(c, jsontext.WithIndent("  "))
	if err != nil {
		return AppInfo{}, err
	}
	draw, err := pageFiles.ReadFile("page/js/view.js")
	if err != nil {
		return AppInfo{}, err
	}
	page := `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
		html.EscapeString(c.Title) + `</title><body><script type="module" src="start.js"></script>`
	if err := editAppFiles(dir, []deployFile{
		{Path: "app.json", Text: string(manifest)}, {Path: "index.html", Text: page}, {Path: "view.json", Text: string(content)},
		{Path: "start.js", Text: viewAppScript}, {Path: "view.js", Text: string(draw)},
	}, nil); err != nil {
		return AppInfo{}, err
	}
	s.storage.mu.Lock()
	defer s.storage.mu.Unlock()
	s.turns.mu.Lock()
	defer s.turns.mu.Unlock()
	return s.applyInstall(dir, "a View", installation{id: id, kind: "folder", newOnly: true, fromChat: true, staged: true})
}
