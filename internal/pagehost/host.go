// Package pagehost builds the two fixed files shared by the public page
// host and shell. It has no device state and no access to the shell.
package pagehost

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/matapao/ytre/internal/channel"
	"github.com/matapao/ytre/internal/identity"
)

//go:embed index.html
var page string

// Compiled from ui/qr.ts and ui/scan.ts.
//
//go:embed qr.js
var qrJS string

//go:embed scan.js
var scanJS string

// Compiled from ui/keep-worker.ts: what a device keeps answers for a computer
// that is away, here as at an address of the shell's own.
//
//go:embed keep-worker.js
var keepJS string

// The reader of QR codes as one value in the page's own script, the only one
// its policy lets run.
var reader = "(() => {\n" + strings.ReplaceAll(qrJS, "\nexport ", "\n") +
	strings.ReplaceAll(strings.Replace(scanJS, "import { blank, MASKS, times, version } from \"./qr.js\";\n", "", 1), "\nexport ", "\n") +
	"return scan;\n})()"

// Whose an app's address is, which the page and the worker both ask.
//
//go:embed address.js
var addressJS string

// The page has the build's name, so its worker has too. A page host and the
// shells that use it are built with one identity.
var index = strings.NewReplacer("@NAME@", identity.This.Name, "@SCAN@", reader, "@ADDRESS@", addressJS).Replace(page)

//go:embed worker.js
var script string

var worker = buildWorker()
var workerPath = "/sw-" + WorkerHash() + ".js"

// No dynamic import or evaluation of code fetched via the gateway.
func buildWorker() string {
	start, _ := json.Marshal(index)
	return "const startPage = " + string(start) + ";\n" +
		channel.ClientJS + "\n" + keepJS + "\n" + addressJS + "\n" + script
}

func sum(s string, alphabet *base64.Encoding) string {
	d := sha256.Sum256([]byte(s))
	return alphabet.EncodeToString(d[:])
}

// WorkerHash is the SHA-256 digest in the pairing link.
func WorkerHash() string { return sum(worker, base64.RawURLEncoding) }

// WorkerFile is the immutable file to retain while this shell is supported.
func WorkerFile() (name, content string) { return workerPath[1:], worker }

// A page host can upgrade ahead of installed shells. Only explicitly
// packaged worker versions are eligible, never a path from a request.
func priorWorkers(dir fs.FS) (map[string]string, error) {
	files, err := fs.ReadDir(dir, ".")
	if err != nil {
		return nil, err
	}
	versions := make(map[string]string, len(files))
	for _, file := range files {
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() >= 128<<10 {
			return nil, errors.New("invalid archived worker file")
		}
		b, err := fs.ReadFile(dir, file.Name())
		if err != nil || !strings.HasPrefix(string(b), "const startPage = ") ||
			file.Name() != "sw-"+sum(string(b), base64.RawURLEncoding)+".js" {
			return nil, errors.New("invalid archived worker digest")
		}
		versions["/"+file.Name()] = string(b)
	}
	return versions, nil
}

var zoneName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
var pageName = regexp.MustCompile(`^[ha][a-z2-7]{26}$`)

// ValidLabel accepts only the role prefix and a 130-bit identifier.
func ValidLabel(label string) bool { return pageName.MatchString(label) }

// salted begins an app's label that AppLabel made. One in a million of the
// random ones that earlier versions gave begins so too.
const salted = "a2222"

// AppLabel is the label of an app's address, which says whose it is: a digest
// of a random salt with the key its computer signs with (pin, as in a pairing
// link) and its home's origin. A link to the app has all three, and the device
// checks them before anything the link names runs at that address (address.js).
// To anyone without the salt, the label is random.
func AppLabel(salt, pin, home string) string {
	d := sha256.Sum256([]byte(strings.Join([]string{"WebApps app address v1", salt, pin, home}, "\x00")))
	return salted + strings.ToLower(base32.StdEncoding.EncodeToString(d[:])[:22])
}

// Salted reports whether a name is one the device takes only with its salt.
func Salted(name string) bool { return strings.HasPrefix(name, salted) }

// ValidZones reserves space for the longest routing label in each zone.
func ValidZones(pages, gateway string) bool {
	return len(pages) <= 225 && len(gateway) <= 194 && zoneName.MatchString(pages) &&
		zoneName.MatchString(gateway) && pages != gateway &&
		!strings.HasSuffix(pages, "."+gateway) && !strings.HasSuffix(gateway, "."+pages)
}

// WithArchive serves the page and its worker, and from dir, when there is one,
// the workers pinned by previously released shells. Static pages and transport
// need separate DNS zones.
func WithArchive(pages, gateway string, dir fs.FS) (http.Handler, error) {
	if !ValidZones(pages, gateway) {
		return nil, errors.New("expected separate page and gateway zones")
	}
	var previous map[string]string
	if dir != nil {
		var err error
		if previous, err = priorWorkers(dir); err != nil {
			return nil, err
		}
	}
	_, rest, _ := strings.Cut(index, "<script>")
	js, _, _ := strings.Cut(rest, "</script>")
	policy := "default-src 'none'; base-uri 'none'; form-action 'none'; script-src 'sha256-" + sum(js, base64.StdEncoding) + "'; style-src 'unsafe-inline'; connect-src 'self'; worker-src 'self'; frame-src https://*." + pages + "; frame-ancestors "
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store, no-transform")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		h.Set("Origin-Agent-Cluster", "?1")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		label, ok := strings.CutSuffix(r.Host, "."+pages)
		body := previous[r.RequestURI]
		if r.RequestURI == workerPath {
			body = worker
		}
		if !ok || !ValidLabel(label) || r.RequestURI != "/" && body == "" || r.ContentLength != 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			h.Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.RequestURI != "/" {
			h.Set("Content-Type", "text/javascript; charset=utf-8")
			h.Set("Content-Security-Policy", "default-src 'none'; connect-src https://*."+gateway+" 'self'")
		} else {
			ancestor := "'none'"
			if label[0] == 'a' {
				ancestor = "https://*." + pages
			}
			h.Set("Content-Security-Policy", policy+ancestor)
			h.Set("Content-Type", "text/html; charset=utf-8")
			body = index
		}
		h.Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		if r.Method == "GET" {
			// Embedded files and archived workers checked by digest, picked by exact path: nothing of the request.
			// nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
			_, _ = w.Write([]byte(body))
		}
	}), nil
}
