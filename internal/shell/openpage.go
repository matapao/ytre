package shell

// The page a person opens to reach their own shell as themselves: open.html
// in the data folder, which only their account can read, forwards to the
// shell with a one-time secret in the fragment. Holding the secret proves the
// same account (the same-user ticket). Each use turns it into a new one.
//
// What the next opening opens on (app=…, add=…, offer=…) is written into the
// page as a launcher asks (launch.go), never put in the file's address: a
// system's opener can drop what follows the # of a file's address.

import (
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/matapao/ytre/internal/identity"
)

const openPageFile = "open.html"

// writeOpenPageLocked writes a new open page. The caller holds launches.mu.
func (s *shell) writeOpenPageLocked() error {
	secret := randID() + randID()
	address := "http://" + s.addr + "/#launch=" + secret
	if then := s.launches.then.Encode(); then != "" {
		address += "&" + then
	}
	// JSON escapes <, > and &, so the address stays a string inside the script.
	target, err := json.Marshal(address)
	if err != nil {
		return err
	}
	page := `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><title>` +
		html.EscapeString(identity.This.Name) + `</title><script>location.replace(` + string(target) + `)</script>` + "\n"
	if err := writeStored(filepath.Join(s.data, openPageFile), []byte(page)); err != nil {
		return err
	}
	s.launches.page = secret
	return nil
}

// OpenPage is the address of data's open page: what a launcher opens, in a
// window or a browser.
func OpenPage(data string) (string, error) {
	abs, err := filepath.Abs(data)
	if err != nil {
		return "", err
	}
	p := filepath.ToSlash(filepath.Join(abs, openPageFile))
	if strings.HasPrefix(p, "//") {
		return "", errors.New(identity.Say("{product} can't be opened from a data folder on a network share"))
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/… on Windows
	}
	return (&url.URL{Scheme: "file", Path: p}).String(), nil
}
