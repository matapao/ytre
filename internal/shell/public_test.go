package shell

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/identity"
)

func TestRemotePublicDownloads(t *testing.T) {
	r := newRemote(t)
	dir := r.s.remote.dir
	if err := os.Mkdir(filepath.Join(dir, "downloads"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(file, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	name := "/" + identity.This.Name
	mac := name + ".dmg"
	image := `{"system":"macos","arch":"universal","url":"https://` + homeName + mac + `","version":"0.1.5","signing":"notarized"}`
	list := `[` + image + `,
		{"system":"linux","arch":"amd64","url":"https://` + homeName + name + `-linux-amd64.run","version":"0.1.3","signing":"unsigned"},
		{"system":"linux","arch":"arm64","url":"https://` + homeName + name + `-linux-arm64.run","version":"0.1.3","signing":"unsigned"},
		{"system":"windows","arch":"x64","url":"https://` + homeName + name + `-windows-x64-setup.exe","version":"0.1.3","signing":"unsigned"},
		{"system":"windows","arch":"arm64","url":"https://` + homeName + name + `-windows-arm64-setup.exe","version":"0.1.3","signing":"unsigned"},
		{"system":"raspberrypi","arch":"arm64","url":"https://` + homeName + name + `-raspberrypi.img.xz","version":"0.1.3","signing":"unsigned"}]`
	write("installers.json", list)
	if status, body, _ := r.fetch("GET", homeName, "/shell/public"); status != 200 ||
		strings.Count(body, `"signing":"notarized"`) != 1 || strings.Count(body, `"signing":"unsigned"`) != 5 ||
		strings.Count(body, `"version":"0.1.5"`) != 1 || strings.Count(body, `"version":"0.1.3"`) != 5 {
		t.Errorf("installer versions and signing status: %d %s", status, body)
	}
	if st, _, _ := r.fetch("GET", homeName, mac); st != 404 {
		t.Fatalf("missing file: %d", st)
	}
	for _, item := range []struct{ path, media string }{
		{mac, "application/x-apple-diskimage"},
		{name + "-linux-amd64.run", "application/octet-stream"},
		{name + "-linux-arm64.run", "application/octet-stream"},
		{name + "-windows-x64-setup.exe", "application/octet-stream"},
		{name + "-windows-arm64-setup.exe", "application/octet-stream"},
		{name + "-raspberrypi.img.xz", "application/x-xz"},
	} {
		write("downloads"+item.path, "installer "+item.path)
		status, body, h := r.fetch("GET", homeName, item.path)
		if status != 200 || body != "installer "+item.path || h.Get("Content-Type") != item.media ||
			h.Get("Content-Disposition") != `attachment; filename="`+item.path[1:]+`"` ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v", item.path, status, h)
		}
		if st, b, head := r.fetch("HEAD", homeName, item.path); st != 200 || b != "" ||
			head.Get("Content-Length") == "" || head.Get("Content-Length") != h.Get("Content-Length") {
			t.Errorf("HEAD %s: %d %v", item.path, st, head)
		}
		if st, _, _ := r.fetch("GET", pubName, item.path); st != 404 {
			t.Errorf("public app offered %s: %d", item.path, st)
		}
	}
	if st, b, h := r.at(homeName, "GET", mac, "", map[string]string{"Range": "bytes=2-5"}); st != 206 ||
		b != "stal" || h.Get("Content-Range") != fmt.Sprintf("bytes 2-5/%d", len("installer "+mac)) {
		t.Errorf("resume: %d %v", st, h)
	}
	if st, _, h := r.at(homeName, "GET", mac, "", map[string]string{"Range": fmt.Sprintf("bytes=%d-", len("installer "+mac))}); st != 416 ||
		h.Get("Content-Range") != fmt.Sprintf("bytes */%d", len("installer "+mac)) {
		t.Errorf("past end: %d %v", st, h)
	}
	if st, _, _ := r.fetch("POST", homeName, mac); st != 405 {
		t.Errorf("POST: %d", st)
	}
	if st, _, _ := r.at(homeName, "GET", mac, "", map[string]string{"Host": pubName}); st != 421 {
		t.Errorf("wrong host: %d", st)
	}
	for _, path := range []string{"/downloads/", "/downloads" + mac, "/installers.json", "/remote.json",
		mac + "/", fmt.Sprintf("/%%%X", mac[1]) + mac[2:], "/other/.." + mac, mac + "?as=another", mac + "?"} {
		if st, _, _ := r.fetch("GET", homeName, path); st != 404 {
			t.Errorf("unexpected download at %s: %d", path, st)
		}
	}
	for _, other := range []string{
		strings.Replace(list, "macos", "windows", 1),
		strings.Replace(list, "notarized", "unknown", 1),
		strings.Replace(list, "unsigned", "notarized", 1),
		strings.Replace(list, "universal", "arm64", 1),
		strings.Replace(list, homeName, pubName, 1),
		strings.Replace(list, mac, mac+"?old", 1),
		"[]",
	} {
		write("installers.json", other)
		if st, _, _ := r.fetch("GET", homeName, mac); st != 404 {
			t.Errorf("unlisted installer: %d", st)
		}
	}
	write("installers.json", strings.Replace(list, `"arch":"x64"`, `"arch":"arm64"`, 1))
	if st, _, _ := r.fetch("GET", homeName, name+"-windows-x64-setup.exe"); st != 404 {
		t.Fatalf("Windows download with the wrong architecture: %d", st)
	}
	// Retired files must remain unavailable even before an operator replaces an old manifest.
	retired := name + "-Desktop.dmg"
	write("downloads"+retired, "old build")
	write("installers.json", `[`+image+`,
		{"system":"macos","arch":"universal","url":"https://`+homeName+retired+`","bytes":123},
		{"system":"windows","arch":"x64","url":"https://example.com/release`+name+`%2DDesktop-windows-x64-setup.exe?old"},
		{"system":"windows"}]`)
	if status, body, _ := r.fetch("GET", homeName, "/shell/public"); status != 200 ||
		!strings.Contains(body, `"installers":[`+image+`,{"system":"windows"}]`) {
		t.Fatalf("expected the current Mac build and Windows placeholder: %d %s", status, body)
	}
	for _, path := range []string{retired, name + "-windows-x64-setup.exe", name + "-windows-arm64-setup.exe"} {
		for _, method := range []string{"GET", "HEAD"} {
			if st, _, _ := r.fetch(method, homeName, path); st != 404 {
				t.Errorf("unexpected %s download %s: %d", method, path, st)
			}
		}
	}
	// Even a listed URL cannot publish another file from the same directory.
	write("downloads/notes.txt", "private")
	write("installers.json", strings.Replace(list, mac, "/notes.txt", 1))
	if st, b, _ := r.fetch("GET", homeName, "/notes.txt"); st != 404 || strings.Contains(b, "private") {
		t.Errorf("served a listed non-installer: %d", st)
	}
}

// A distribution's name may have a space, which an operator may write either way.
func TestInstallerNameWithSpace(t *testing.T) {
	was := identity.This.Name
	identity.This.Name = "My App"
	t.Cleanup(func() { identity.This.Name = was })
	for _, listed := range []string{"My App.dmg", "My%20App.dmg"} {
		rm := &remote{dir: t.TempDir()}
		backupWrite(t, filepath.Join(rm.dir, "installers.json"), `[{"system":"macos","arch":"universal","url":"https://`+homeName+"/"+listed+`"}]`)
		backupWrite(t, filepath.Join(rm.dir, "downloads", "My App.dmg"), "installer")
		offered := rm.publicInstallers()
		if len(offered) != 1 || offered[0].URL != "https://"+homeName+"/My%20App.dmg" {
			t.Fatalf("listed as %s, offered as %+v", listed, offered)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/My%20App.dmg", nil)
		req.Host = homeName
		rm.public(w, req, nil, homeName, "", true)
		if w.Code != 200 || w.Body.String() != "installer" || w.Header().Get("Content-Disposition") != `attachment; filename="My App.dmg"` {
			t.Errorf("listed as %s: %d %v", listed, w.Code, w.Header())
		}
	}
}

func TestPublicInstallerLinks(t *testing.T) {
	mac := "/" + identity.This.Name + ".dmg"
	dir := appFolder(t, map[string]string{
		"installers.json": `[{"system":"macos","arch":"universal","url":"https://` + homeName + mac + `"}]`,
		mac[1:]:           "private",
	})
	rm := &remote{dir: dir}
	rejected := func() {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), "GET", mac, nil)
		req.Host = homeName
		rm.public(w, req, nil, homeName, "", true)
		if w.Code != 404 || strings.Contains(w.Body.String(), "private") || w.Header().Get("Content-Disposition") != "" {
			t.Errorf("exposed private file: %d", w.Code)
		}
	}
	downloads := filepath.Join(dir, "downloads")
	if err := os.Symlink(".", downloads); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	rejected()
	if err := os.Remove(downloads); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(downloads, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(downloads, mac[1:])
	if err := os.Symlink(".."+mac, file); err != nil {
		t.Fatal(err)
	}
	rejected()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}
	rejected()
}
