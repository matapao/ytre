package web

import (
	"net/http"
	"slices"
	"strings"
)

// SameOrigin says whether got is expected, an origin or a host, compared as
// ASCII without case.
func SameOrigin(got, expected string) bool {
	for i := range len(got) {
		if got[i] >= 0x80 {
			return false
		}
	}
	return strings.EqualFold(got, expected)
}

// OriginIsOrAbsent says whether r has no Origin, or exactly the one
// expected. It checks the whole header, before any proxy rewrites it.
func OriginIsOrAbsent(r *http.Request, expected string) bool {
	values, sent := r.Header["Origin"]
	return !sent || len(values) == 1 && SameOrigin(values[0], expected)
}

// OriginIs says whether r has exactly the one Origin expected.
func OriginIs(r *http.Request, expected string) bool {
	values := r.Header.Values("Origin")
	return len(values) == 1 && SameOrigin(values[0], expected)
}

// FromPage says whether a page sent r: a browser sends Origin with a
// socket's request and with a POST.
func FromPage(r *http.Request) bool { return r.Header.Get("Origin") != "" }

// PostedFrom says whether r is a post from origin's own page: Origin or Fetch
// Metadata says so, and neither contradicts it nor has more than one value.
func PostedFrom(r *http.Request, origin string) bool {
	origins, sites := r.Header.Values("Origin"), r.Header.Values("Sec-Fetch-Site")
	return len(origins)+len(sites) != 0 &&
		(len(origins) == 0 || slices.Equal(origins, []string{origin})) &&
		(len(sites) == 0 || slices.Equal(sites, []string{"same-origin"}))
}

// BrowserHeader is what the person's page sends to say it is the browser
// that asks: a header no form sends, and no other origin's page without the
// preflight the shell never answers.
const BrowserHeader = "X-WebApps-Browser"

// FromOwnScript says whether origin's own page sent r from its script: its
// one Origin, BrowserHeader, and Fetch Metadata, when sent, that agrees.
func FromOwnScript(r *http.Request, origin string) bool {
	site := r.Header.Values("Sec-Fetch-Site")
	return slices.Equal(r.Header.Values("Origin"), []string{origin}) &&
		slices.Equal(r.Header.Values(BrowserHeader), []string{"1"}) &&
		(site == nil || slices.Equal(site, []string{"same-origin"}))
}
