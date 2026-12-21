package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func request(t *testing.T, headers ...string) *http.Request {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1:4721/", nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	return r
}

// An Origin check takes exactly one value, compared as ASCII without case;
// OriginIsOrAbsent also takes none.
func TestOrigin(t *testing.T) {
	const page = "http://demo.localhost:4721"
	for _, test := range []struct {
		headers              []string
		isOrAbsent, is, from bool
	}{
		{nil, true, false, false},
		{[]string{"Origin", page}, true, true, true},
		{[]string{"Origin", "HTTP://Demo.Localhost:4721"}, true, true, true},
		{[]string{"Origin", "http://other.localhost:4721"}, false, false, true},
		{[]string{"Origin", page, "Origin", page}, false, false, true},
		{[]string{"Origin", "http://demo.localhoſt:4721"}, false, false, true}, // ſ folds to s in Unicode, not in ASCII
		{[]string{"Origin", "null"}, false, false, true},
		{[]string{"Origin", ""}, false, false, false},
	} {
		r := request(t, test.headers...)
		if got := OriginIsOrAbsent(r, page); got != test.isOrAbsent {
			t.Errorf("%q: OriginIsOrAbsent %v", test.headers, got)
		}
		if got := OriginIs(r, page); got != test.is {
			t.Errorf("%q: OriginIs %v", test.headers, got)
		}
		if got := FromPage(r); got != test.from {
			t.Errorf("%q: FromPage %v", test.headers, got)
		}
	}
}

// A post is from a page's own origin when Origin or Fetch Metadata says so
// and neither says otherwise.
func TestPostedFrom(t *testing.T) {
	const page = "https://chat.example"
	for _, test := range []struct {
		headers []string
		want    bool
	}{
		{nil, false},
		{[]string{"Origin", page}, true},
		{[]string{"Sec-Fetch-Site", "same-origin"}, true},
		{[]string{"Origin", page, "Sec-Fetch-Site", "same-origin"}, true},
		{[]string{"Origin", page, "Sec-Fetch-Site", "cross-site"}, false},
		{[]string{"Origin", "https://other.example", "Sec-Fetch-Site", "same-origin"}, false},
		{[]string{"Origin", page, "Origin", page}, false},
		{[]string{"Sec-Fetch-Site", "same-origin", "Sec-Fetch-Site", "same-origin"}, false},
		{[]string{"Sec-Fetch-Site", "none"}, false},
	} {
		if got := PostedFrom(request(t, test.headers...), page); got != test.want {
			t.Errorf("%q: %v", test.headers, got)
		}
	}
}

// The person's page's own script sends its one Origin and BrowserHeader,
// with Fetch Metadata, when sent, that agrees.
func TestFromOwnScript(t *testing.T) {
	const page = "http://127.0.0.1:4721"
	for _, test := range []struct {
		headers []string
		want    bool
	}{
		{[]string{"Origin", page, BrowserHeader, "1"}, true},
		{[]string{"Origin", page, BrowserHeader, "1", "Sec-Fetch-Site", "same-origin"}, true},
		{[]string{"Origin", page, BrowserHeader, "1", "Sec-Fetch-Site", "same-site"}, false},
		{[]string{"Origin", page}, false},
		{[]string{BrowserHeader, "1"}, false},
		{[]string{"Origin", page, BrowserHeader, "1", BrowserHeader, "1"}, false},
		{[]string{"Origin", page, BrowserHeader, "true"}, false},
		{[]string{"Origin", "HTTP://127.0.0.1:4721", BrowserHeader, "1"}, false}, // exactly the page's own
	} {
		if got := FromOwnScript(request(t, test.headers...), page); got != test.want {
			t.Errorf("%q: %v", test.headers, got)
		}
	}
}
