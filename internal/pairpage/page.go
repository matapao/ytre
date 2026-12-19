// Package pairpage is the page a device opens first from a pairing code, before
// it trusts the shell the code came from. A gateway serves it under a name its
// own certificate covers. The shell's root and the pairing link travel in the
// address's fragment, which a browser never sends. The page shows the root's
// fingerprint, offers the root for installation and goes on to the link.
package pairpage

import (
	"embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/matapao/ytre/internal/identity"
)

//go:embed pair.html pair.js
var files embed.FS

var page = template.Must(template.ParseFS(files, "pair.html"))

type words struct {
	Lang, Title, Why, Compare, Apple, Other, Next, Remove, Incomplete string
}

// In is the page's words, in its browser's first language.
func in(language string) words {
	language = strings.ToLower(language)
	switch {
	case strings.HasPrefix(language, "nn"):
		return words{Lang: "nn", Title: "Stol på {product}", Why: "{product} brukar sitt eige sertifikat for private samband.",
			Compare: "Installer sertifikatet berre om heile fingeravtrykket er likt det {product} viser på datamaskina.",
			Apple:   "Installer på iPhone eller iPad", Other: "Installer på Android eller ei datamaskin", Next: "Hald fram",
			Remove:     "Fjern sertifikatet frå denne eininga når du sluttar å bruke {product} på ho.",
			Incomplete: "Lenkja er ikkje fullstendig. Skann koden i {product} på nytt."}
	case strings.HasPrefix(language, "nb"), strings.HasPrefix(language, "no"):
		return words{Lang: "nb", Title: "Stol på {product}", Why: "{product} bruker sitt eget sertifikat for private forbindelser.",
			Compare: "Installer sertifikatet bare hvis hele fingeravtrykket er likt det {product} viser på datamaskinen.",
			Apple:   "Installer på iPhone eller iPad", Other: "Installer på Android eller en datamaskin", Next: "Fortsett",
			Remove:     "Fjern sertifikatet fra denne enheten når du slutter å bruke {product} på den.",
			Incomplete: "Lenken er ikke fullstendig. Skann koden i {product} på nytt."}
	}
	return words{Lang: "en", Title: "Trust {product}", Why: "{product} uses its own certificate for private connections.",
		Compare: "Install the certificate only if its entire fingerprint matches the one {product} shows on the computer.",
		Apple:   "Install on iPhone or iPad", Other: "Install on Android or a computer", Next: "Continue",
		Remove:     "Remove the certificate from this device when you stop using {product} on it.",
		Incomplete: "This link is incomplete. Scan the code in {product} again."}
}

// Handler serves the page for shells whose names are under zone.
func Handler(zone string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		switch r.URL.Path {
		case "/":
			t := in(r.Header.Get("Accept-Language"))
			for _, s := range []*string{&t.Title, &t.Why, &t.Compare, &t.Remove, &t.Incomplete} {
				*s = identity.Say(*s)
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			_ = page.Execute(w, struct {
				words
				Zone, Name, Stem string
			}{t, strings.ToLower(zone), identity.This.Name, identity.This.Stem})
		case "/pair.js":
			h.Set("Content-Type", "text/javascript")
			http.ServeFileFS(w, r, files, "pair.js")
		default:
			http.NotFound(w, r)
		}
	})
}
