package shell

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/matapao/indre/x/reach"
)

// provider is a fake OAuth provider and the API behind it: its sign-in
// page sends the browser straight back with a code, its token address hands
// out tokens, and its API answers with the Authorization it was given.
type provider struct {
	*httptest.Server
	mu        sync.Mutex
	challenge string
	tokens    int
	forms     []url.Values
	auths     []string
	refused   bool
	revoked   []string // each revocation: its Basic credentials, header and form
	meanwhile func()   // happens as a token request is answered
}

func newProvider(t *testing.T) *provider {
	p := &provider{}
	mux := http.NewServeMux()
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p.mu.Lock()
		p.challenge = q.Get("code_challenge")
		p.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=the-code&state="+url.QueryEscape(q.Get("state")), http.StatusFound) //nolint:gosec // the fake provider sends the test's browser back where it asked
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		p.mu.Lock()
		meanwhile := p.meanwhile
		p.mu.Unlock()
		if meanwhile != nil {
			meanwhile()
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.forms = append(p.forms, r.PostForm)
		u, pw, _ := r.BasicAuth()
		p.auths = append(p.auths, u+":"+pw+" "+r.Header.Get("X-Sub"))
		if r.PostForm.Get("grant_type") == "authorization_code" && !pkceOK(r.PostForm.Get("code_verifier"), p.challenge) {
			writeJSON(w, 400, map[string]any{"error": "invalid_grant"})
			return
		}
		p.tokens++
		writeJSON(w, 200, map[string]any{"access_token": fmt.Sprintf("tok-%d", p.tokens), "refresh_token": "ref", "expires_in": 3600})
	})
	mux.HandleFunc("/revoke", func(_ http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		u, pw, _ := r.BasicAuth()
		p.mu.Lock()
		defer p.mu.Unlock()
		p.revoked = append(p.revoked, u+":"+pw+" "+r.Header.Get("X-Sub")+" "+r.PostForm.Encode())
	})
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.auths = append(p.auths, r.Method+" "+r.URL.RawQuery+" "+string(b))
		p.mu.Unlock()
		writeJSON(w, 200, map[string]any{"value": map[string]any{"token": "session-tok"}})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		refused := p.refused
		p.refused = false
		p.mu.Unlock()
		if refused {
			w.WriteHeader(401)
			return
		}
		writeJSON(w, 200, map[string]any{"auth": r.Header.Get("Authorization")})
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

// pkceOK is whether a verifier matches a challenge.
func pkceOK(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
}

func (e *shellEnv) connect(t *testing.T, auth map[string]any, base string) {
	t.Helper()
	e.connectAs(t, "acct", auth, base)
}

func (e *shellEnv) connectAs(t *testing.T, id string, auth map[string]any, base string) {
	t.Helper()
	conn := map[string]any{"app": "demo", "id": id, "kind": "http", "base_url": base, "enabled": true, "auth": auth,
		"nodes": map[string]any{"me": map[string]any{"description": "Who am I.", "annotations": map[string]any{"readOnlyHint": true},
			"behind": map[string]any{"call": map[string]any{"method": "GET", "path": "/api/me"}}}}}
	b, _ := json.Marshal(conn)
	if res, body := e.do("POST", "/shell/connections", string(b), nil); res.StatusCode != 200 {
		t.Fatalf("add: %d %s", res.StatusCode, body)
	}
}

func (e *shellEnv) callMe(t *testing.T) (string, error) {
	t.Helper()
	n := e.s.g.Node("acct_me")
	r, err := e.s.g.Plan(n, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.SendContext(t.Context())
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

func (e *shellEnv) view(t *testing.T) connView {
	t.Helper()
	_, body := e.do("GET", "/shell/connections?app=demo", "", nil)
	var list struct{ Connections []connView }
	_ = json.Unmarshal([]byte(body), &list)
	if len(list.Connections) != 1 {
		t.Fatalf("connections: %s", body)
	}
	return list.Connections[0]
}

// A sign-in in the browser: the provider's page with PKCE and the app's
// client, the person sent back to the shell's listener, the code taken for a
// token there; each call then carries it, one the service refuses gets a new
// one from the refresh token, and a sign-out forgets it. The token is never
// shown.
func TestSignInInTheBrowser(t *testing.T) {
	p := newProvider(t)
	e := newShell(t)
	e.connect(t, map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "{client_id}",
		"clientSecret": "client_secret", "scopes": []string{"read", "write"}, "authParams": map[string]string{"prompt": "consent"}}, p.URL)
	if _, err := e.callMe(t); err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatalf("a call before the sign-in: %v", err)
	}
	if res, body := e.do("POST", "/shell/connections/demo/acct/signin", "", nil); res.StatusCode != 400 || !strings.Contains(body, "values") {
		t.Fatalf("a sign-in before its values: %d %s", res.StatusCode, body)
	}
	e.do("POST", "/shell/connections/demo/acct/inputs", `{"inputs":{"client_id":"app-1","client_secret":"s3cret"}}`, nil)
	if _, err := e.s.registry.SetApps("demo", "acct", []string{"other"}, nil, e.view(t).Revision); err != nil {
		t.Fatal(err)
	}
	res, body := e.do("POST", "/shell/connections/demo/acct/signin", "", nil)
	var started struct{ URL string }
	_ = json.Unmarshal([]byte(body), &started)
	u, _ := url.Parse(started.URL)
	q := u.Query()
	if res.StatusCode != 200 || q.Get("client_id") != "app-1" || q.Get("scope") != "read write" || q.Get("prompt") != "consent" ||
		q.Get("code_challenge_method") != "S256" || !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
		t.Fatalf("sign-in page: %d %s", res.StatusCode, started.URL)
	}
	if v := e.view(t); !v.SigningIn || v.SignedIn {
		t.Fatalf("while signing in: %+v", v)
	}
	// A malformed redirect cannot claim or consume the pending sign-in.
	for _, suffix := range []string{"code=first&state=another", "code=first&code=second", "code=first&error=denied", "code=first&other=%zz", "code=", "error="} {
		address := q.Get("redirect_uri") + "?state=" + q.Get("state") + "&" + suffix
		req, err := http.NewRequestWithContext(t.Context(), "GET", address, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != 400 || !e.view(t).SigningIn {
			t.Fatalf("ambiguous redirect %s consumed the sign-in (%d)", suffix, res.StatusCode)
		}
	}
	// The browser: the provider's page, then back to the shell's listener.
	req, err := http.NewRequestWithContext(t.Context(), "GET", started.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	back, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(back.Body)
	_ = back.Body.Close()
	if !strings.Contains(string(page), "Signed in") {
		t.Fatalf("back at the shell: %d %s", back.StatusCode, page)
	}
	v := e.view(t)
	if !v.SignedIn || v.SigningIn || v.Grant != "code" {
		t.Fatalf("signed in: %+v", v)
	}
	if e.s.registry.Lets("demo.acct", "other") {
		t.Fatal("an app the connector was shared with may use the account signed in to since")
	}
	if strings.Contains(fmt.Sprint(e.view(t)), "tok-1") {
		t.Fatal("the token is shown")
	}
	if p.forms[0].Get("client_secret") != "s3cret" || p.forms[0].Get("code") != "the-code" {
		t.Fatalf("token request: %v", p.forms[0])
	}
	if out, err := e.callMe(t); err != nil || !strings.Contains(out, "Bearer tok-1") {
		t.Fatalf("call: %v %s", err, out)
	}
	p.mu.Lock()
	p.refused = true
	p.mu.Unlock()
	_, _ = e.callMe(t)
	if out, err := e.callMe(t); err != nil || !strings.Contains(out, "Bearer tok-2") || p.forms[1].Get("grant_type") != "refresh_token" {
		t.Fatalf("after a refusal: %v %s %v", err, out, p.forms)
	}
	e.do("POST", "/shell/connections/demo/acct/signout", "", nil)
	if v := e.view(t); v.SignedIn {
		t.Fatal("still signed in")
	}
}

// Client credentials, the client proving itself with HTTP Basic and the
// recipe's own headers; and a login, the person's values sent, the token
// taken from the answer and carried as Basic with its user.
func TestSignInWithoutTheBrowser(t *testing.T) {
	p := newProvider(t)
	e := newShell(t)
	e.connect(t, map[string]any{"grant": "client", "tokenUrl": p.URL + "/token", "clientId": "{app_key}", "clientSecret": "client_key",
		"tokenAuth": "basic", "tokenHeaders": map[string]string{"X-Sub": "{sub}"}}, p.URL)
	e.do("POST", "/shell/connections/demo/acct/inputs", `{"inputs":{"app_key":"A","client_key":"K","sub":"S"}}`, nil)
	if out, err := e.callMe(t); err != nil || !strings.Contains(out, "Bearer tok-1") || p.auths[0] != "A:K S" ||
		p.forms[0].Get("grant_type") != "client_credentials" {
		t.Fatalf("client grant: %v %s %v", err, out, p.auths)
	}

	e2 := newShell(t)
	e2.connect(t, map[string]any{"grant": "login", "tokenUrl": p.URL + "/session", "tokenBody": map[string]string{"consumerToken": "{consumer}"},
		"tokenUntil": "expirationDate", "tokenField": "value.token", "tokenTtl": 86400, "basicUser": "0"}, p.URL)
	e2.do("POST", "/shell/connections/demo/acct/inputs", `{"inputs":{"consumer":"C"}}`, nil)
	out, err := e2.callMe(t)
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("0:session-tok"))
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("login grant: %v %s", err, out)
	}
	last := p.auths[len(p.auths)-1]
	if !strings.HasPrefix(last, "PUT  {") || !strings.Contains(last, `"consumerToken":"C"`) || !strings.Contains(last, `"expirationDate":`) {
		t.Fatalf("login sent: %s", last)
	}
}

// A sign-in the person gave up, or that failed, leaves the way free for the
// next one, also at a service that sends them back to one port alone.
func TestSignInAfterOneGivenUp(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	port := freePort(t)
	e.connect(t, map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "public", "redirectPort": port}, p.URL)
	begin := func() (page, state string) {
		t.Helper()
		res, body := e.do("POST", "/shell/connectors/demo/acct/signin", fmt.Sprintf(`{"revision":%d}`, e.view(t).Revision), nil)
		var started struct{ URL string }
		if json.Unmarshal([]byte(body), &started) != nil || res.StatusCode != 200 || started.URL == "" {
			t.Fatalf("sign-in: %d %s", res.StatusCode, body)
		}
		u, err := url.Parse(started.URL)
		if err != nil {
			t.Fatal(err)
		}
		return started.URL, u.Query().Get("state")
	}
	visit := func(address string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	given, _ := begin()
	_, state := begin()
	if status := visit(given); status != 400 || e.view(t).SignedIn || !e.view(t).SigningIn {
		t.Errorf("the one given up answered %d, and changed the next", status)
	}
	if status := visit(fmt.Sprintf("http://127.0.0.1:%d/callback?error=denied&state=%s", port, state)); status != 200 || e.view(t).SignInError == "" {
		t.Errorf("a refusal answered %d", status)
	}
	next, _ := begin()
	if status := visit(next); status != 200 || !e.view(t).SignedIn {
		t.Errorf("the next answered %d and signed nobody in", status)
	}
}

// freePort is a port nothing listens on.
func freePort(t *testing.T) int {
	t.Helper()
	free, err := reach.Listen(t.Context(), "127.0.0.1:0", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, taken, _ := net.SplitHostPort(free.Addr().String())
	port, _ := strconv.Atoi(taken)
	if err := free.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// Two services can send people back to the same port. A sign-in given up there
// makes way for the other's, and one whose code has come is finished.
func TestSignInsOnOnePort(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	r := e.s.registry
	auth := map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "public", "redirectPort": freePort(t)}
	e.connect(t, auth, p.URL)
	e.connectAs(t, "other", auth, p.URL)
	is := func(id string) (signingIn, signedIn bool) {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.signIns["demo."+id] != nil, r.conns["demo."+id].signedIn()
	}
	if _, err := r.SignIn(t.Context(), "demo", "acct"); err != nil {
		t.Fatal(err)
	}
	page, err := r.SignIn(t.Context(), "demo", "other")
	if err != nil {
		t.Fatal(err)
	}
	if under, _ := is("acct"); under {
		t.Error("the one given up is still under way")
	}
	p.mu.Lock()
	p.meanwhile = func() {
		if _, err := r.SignIn(t.Context(), "demo", "acct"); err != nil {
			t.Error(err)
		}
	}
	p.mu.Unlock()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, page, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if _, in := is("other"); !in {
		t.Error("one whose code had come wasn't finished")
	}
	if under, _ := is("acct"); !under {
		t.Error("the next isn't under way")
	}
}

// The service sends the person back to the computer, so a paired device is
// told at once that a sign-in is done there, and leaves one under way alone.
func TestSignInFromADevice(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	grantDemoDevice(e.s.remote)
	e.connect(t, map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "public"}, p.URL)
	page, err := e.s.registry.SignIn(t.Context(), "demo", "acct")
	if err != nil {
		t.Fatal(err)
	}
	if said := e.writeOnDevice("POST", "/shell/connections/demo/acct/signin", "", false, 400); !strings.Contains(said, "on the computer") {
		t.Errorf("a device was told %s", said)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, page, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if !e.view(t).SignedIn {
		t.Error("a device ended the sign-in on the computer")
	}
}

func TestBrowserSignInUsesOnlyPublicFields(t *testing.T) {
	p := newProvider(t)
	e := newShell(t)
	const private = "private-canary-917"
	for name, patch := range map[string]map[string]any{
		"authorization URL":  {"authorizationUrl": p.URL + "/authorize/{key}"},
		"parameter value":    {"authParams": map[string]string{"hint": "prefix-{key}"}},
		"parameter name":     {"authParams": map[string]string{"{key}": "fixed"}},
		"reserved query":     {"authorizationUrl": p.URL + "/authorize?state=other"},
		"reserved parameter": {"authParams": map[string]string{"code_challenge": "fixed"}},
		"private ID":         {"clientId": "{key}"},
		"mixed ID":           {"clientId": "app-{client_id}"},
		"secret alias":       {"clientId": "{client_id}", "clientSecret": "client_id"},
		"token alias":        {"clientId": "{app_key}", "refreshToken": "app_key"},
	} {
		t.Run(name, func(t *testing.T) {
			auth := map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "public", "clientSecret": "key"}
			maps.Copy(auth, patch)
			e.connect(t, auth, p.URL)
			raw := `{"inputs":{"client_id":"` + private + `","app_key":"` + private + `","key":"` + private + `"}}`
			if res, _ := e.do("POST", "/shell/connections/demo/acct/inputs", raw, nil); res.StatusCode != 200 {
				t.Fatalf("setting inputs: %d", res.StatusCode)
			}
			res, body := e.do("POST", "/shell/connections/demo/acct/signin", "", nil)
			if res.StatusCode != 400 || strings.Contains(body, private) || e.view(t).SigningIn {
				t.Fatalf("accepted a non-public field or echoed an input (%d)", res.StatusCode)
			}
		})
	}
	for _, id := range []string{"public", "{app_key}", "{client_id}"} {
		if err := browserFields(&authSpec{AuthorizationURL: p.URL + "/authorize", ClientID: id, ClientSecret: "secret", AuthParams: map[string]string{"prompt": "consent"}}); err != nil {
			t.Errorf("public id %s: %v", id, err)
		}
	}
}

func TestSignInShutdown(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	e.connect(t, map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "public"}, p.URL)
	r := e.s.registry
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.ctx = ctx
	defer r.closeSignIns()
	page, err := r.SignIn(t.Context(), "demo", "acct")
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, page, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusConflict || e.view(t).SignedIn {
		t.Error("a late callback saved a credential after shutdown")
	}
	r.closeSignIns()
	if e.view(t).SigningIn {
		t.Error("the callback listener survived shutdown")
	}
	if _, err := r.SignIn(t.Context(), "demo", "acct"); err == nil {
		t.Error("a sign-in started after shutdown")
	}
}

// rotating is a stand-in service that takes each refresh token once: as it
// takes one, only the next works, which its answer carries.
type rotating struct {
	*httptest.Server
	came   chan struct{} // a token request has come
	answer chan struct{} // closed, it answers them

	mu     sync.Mutex
	issued int
	asked  int                       // token requests
	say    func(http.ResponseWriter) // its answer in place of a token
}

func newRotating(t *testing.T) *rotating {
	s := &rotating{came: make(chan struct{}, 8), answer: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked++
		ok, say := r.PostFormValue("refresh_token") == fmt.Sprint("r", s.issued), s.say
		if ok && say == nil {
			s.issued++
		}
		n := s.issued
		s.mu.Unlock()
		s.came <- struct{}{}
		<-s.answer
		switch {
		case say != nil:
			say(w)
		case !ok:
			writeJSON(w, 400, map[string]any{"error": "invalid_grant"})
		default:
			writeJSON(w, 200, map[string]any{"access_token": fmt.Sprint("a", n), "refresh_token": fmt.Sprint("r", n), "expires_in": 3600})
		}
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	t.Cleanup(s.resume)
	return s
}

func (s *rotating) resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.answer:
	default:
		close(s.answer)
	}
}

// wait waits for a token request to come.
func (s *rotating) wait(t *testing.T) {
	t.Helper()
	select {
	case <-s.came:
	case <-time.After(5 * time.Second):
		t.Fatal("no token request came")
	}
}

// answers has it answer token requests with say, or with a token when say is nil.
func (s *rotating) answers(say func(http.ResponseWriter)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.say = say
}

func (s *rotating) requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

// signedInAt connects demo to the service with a sign-in whose access token
// has run out, and gives its generation and what refuses that token.
func (e *shellEnv) signedInAt(t *testing.T, s *rotating) (string, func()) {
	t.Helper()
	e.connect(t, map[string]any{"authorizationUrl": s.URL + "/authorize", "tokenUrl": s.URL + "/token", "clientId": "public"}, s.URL)
	r := e.s.registry
	r.mu.Lock()
	c := r.conns["demo.acct"]
	c.Token = &token{Access: "a0", Refresh: "r0"}
	gen := c.Generation
	r.mu.Unlock()
	_, refuse, err := r.authHeaders(t.Context(), "demo.acct", gen)
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	c.Token.Expiry = time.Unix(1, 0)
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	return gen, refuse
}

// A service may end the old refresh token as it sends the new one: whatever
// happens here in the meantime, the connector keeps what it sent.
func TestRefreshKeepsWhatCame(t *testing.T) {
	for name, meanwhile := range map[string]func(t *testing.T, r *registry, leave, refuse func()){
		"its caller left":       func(_ *testing.T, _ *registry, leave, _ func()) { leave() },
		"the old token refused": func(_ *testing.T, _ *registry, _, refuse func()) { refuse() },
		"turned off": func(t *testing.T, r *registry, _, _ func()) {
			if _, err := r.Change("demo", "acct", "disable", nil, nil); err != nil {
				t.Error(err)
			}
		},
		"the file can't be written": func(t *testing.T, r *registry, _, _ func()) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.file = filepath.Join(t.TempDir(), "missing", "registry.json")
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, s := newShell(t), newRotating(t)
			gen, refuse := e.signedInAt(t, s)
			r := e.s.registry
			file := r.file
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			left := make(chan struct{})
			go func() { defer close(left); _, _, _ = r.authHeaders(ctx, "demo.acct", gen) }()
			s.wait(t)
			meanwhile(t, r, func() { cancel(); <-left }, refuse)
			s.resume()
			<-left
			if _, err := r.Change("demo", "acct", "enable", nil, nil); err != nil && r.file == file {
				t.Fatal(err)
			}
			if h, _, err := r.authHeaders(t.Context(), "demo.acct", gen); err != nil || h["Authorization"] != "Bearer a1" {
				t.Errorf("the next call: %v %v", h, err)
			}
			kept, _, err := readRegistry(file)
			if err != nil {
				t.Fatal(err)
			}
			if tok := kept.conns["demo.acct"].Token; tok == nil || tok.Refresh != "r1" {
				t.Error("the new refresh token isn't on the disk")
			}
		})
	}
}

// waiter says when it is waited on.
type waiter struct {
	context.Context
	once sync.Once
	on   chan struct{}
}

func (w *waiter) Done() <-chan struct{} {
	w.once.Do(func() { close(w.on) })
	return w.Context.Done()
}

// Calls that need a token at once share one request for it, and its failure.
func TestCallersShareATokenRequest(t *testing.T) {
	for _, status := range []int{200, 503} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			e, s := newShell(t), newRotating(t)
			gen, _ := e.signedInAt(t, s)
			if status != 200 {
				s.answers(func(w http.ResponseWriter) { w.WriteHeader(status) })
			}
			done := make(chan error, 2)
			ask := func(ctx context.Context) {
				_, _, err := e.s.registry.authHeaders(ctx, "demo.acct", gen)
				done <- err
			}
			go ask(t.Context())
			s.wait(t)
			second := &waiter{Context: t.Context(), on: make(chan struct{})}
			go ask(second)
			<-second.on
			s.resume()
			for range 2 {
				if err := <-done; (err == nil) != (status == 200) {
					t.Errorf("answered %d, a caller got %v", status, err)
				}
			}
			if n := s.requests(); n != 1 {
				t.Errorf("%d token requests", n)
			}
		})
	}
}

// A shell that closes finishes the token requests it has sent, and sends no
// more.
func TestShutdownFinishesRefresh(t *testing.T) {
	e, s := newShell(t), newRotating(t)
	gen, _ := e.signedInAt(t, s)
	r := e.s.registry
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	r.mu.Lock()
	r.ctx = ctx
	r.mu.Unlock()
	left := make(chan struct{})
	go func() { defer close(left); _, _, _ = r.authHeaders(ctx, "demo.acct", gen) }()
	s.wait(t)
	stop()
	<-left
	closed := make(chan struct{})
	go func() { defer close(closed); r.closeSignIns() }()
	s.resume()
	<-closed
	kept, _, err := readRegistry(r.file)
	if err != nil {
		t.Fatal(err)
	}
	if tok := kept.conns["demo.acct"].Token; tok == nil || tok.Refresh != "r1" {
		t.Fatal("the new refresh token isn't on the disk")
	}
	r.mu.Lock()
	r.conns["demo.acct"].Token.Expiry = time.Unix(1, 0)
	r.mu.Unlock()
	if _, _, err := r.authHeaders(t.Context(), "demo.acct", gen); err == nil || s.requests() != 1 {
		t.Errorf("after closing: %v, %d token requests", err, s.requests())
	}
}

// A shell that closes as a sign-in's code is exchanged keeps the token that
// comes of it: the code is good once.
func TestShutdownFinishesSignIn(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	e.connect(t, map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "clientId": "public"}, p.URL)
	r := e.s.registry
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	r.mu.Lock()
	r.ctx = ctx
	r.mu.Unlock()
	closed := make(chan struct{})
	p.mu.Lock()
	p.meanwhile = func() {
		stop()
		go func() { defer close(closed); r.closeSignIns() }()
	}
	p.mu.Unlock()
	page, err := r.SignIn(t.Context(), "demo", "acct")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, page, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := http.DefaultClient.Do(req); err != nil {
		t.Error("the tab was cut off:", err)
	} else {
		_ = res.Body.Close()
	}
	<-closed
	kept, _, err := readRegistry(r.file)
	if err != nil {
		t.Fatal(err)
	}
	if tok := kept.conns["demo.acct"].Token; tok == nil || tok.Access != "tok-1" {
		t.Fatalf("the sign-in isn't on the disk: %v", e.view(t).SignInError)
	}
}

// A service that won't renew a sign-in has ended it, and the connector says
// so wherever it is shown, until the service takes it after all or the person
// signs in anew. One that is busy, failing or gone ends none.
func TestSignInTheServiceEnded(t *testing.T) {
	says := func(status int, code string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { writeJSON(w, status, map[string]any{"error": code}) }
	}
	for name, c := range map[string]struct {
		say   func(http.ResponseWriter)
		ended bool
	}{
		"refused":            {says(400, "invalid_grant"), true},
		"refused with a 200": {says(200, "bad_refresh_token"), true},
		"refused, no code":   {func(w http.ResponseWriter) { w.WriteHeader(401) }, true},
		"busy":               {says(429, "rate_limited"), false},
		"busy, by its code":  {says(400, "temporarily_unavailable"), false},
		"failing":            {says(503, "server_error"), false},
		"moved":              {func(w http.ResponseWriter) { w.Header().Set("Location", "/elsewhere"); w.WriteHeader(302) }, false},
		"no token":           {func(w http.ResponseWriter) { _, _ = w.Write([]byte("<p>Sign in to this network")) }, false},
		"gone":               {func(http.ResponseWriter) { panic(http.ErrAbortHandler) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			e, s := newShell(t), newRotating(t)
			s.resume()
			s.answers(c.say)
			gen, _ := e.signedInAt(t, s)
			r := e.s.registry
			shown := func(ended bool) {
				t.Helper()
				if v := e.view(t); v.SignedIn == ended || (v.SignInError != "") != ended {
					t.Errorf("to its app: signed in %v, %q", v.SignedIn, v.SignInError)
				}
				if said := textOf(e.s.connectorTools(false)[0].run(nil)); strings.Contains(said, "not signed in") != ended {
					t.Errorf("in the list: %s", said)
				}
				kept, _, err := readRegistry(r.file)
				if err != nil {
					t.Fatal(err)
				}
				if c := kept.conns["demo.acct"]; c.signedIn() == ended {
					t.Errorf("after a restart: signed in %v", c.signedIn())
				}
			}
			for range 2 {
				_, _, err := r.authHeaders(t.Context(), "demo.acct", gen)
				if err == nil || strings.Contains(err.Error(), "sign in to it again") != c.ended {
					t.Errorf("the call: %v", err)
				}
				shown(c.ended)
			}
			s.answers(nil)
			if h, _, err := r.authHeaders(t.Context(), "demo.acct", gen); err != nil || h["Authorization"] != "Bearer a1" {
				t.Errorf("once the service answers: %v %v", h, err)
			}
			shown(false)
		})
	}
}

// Without a refresh token a sign-in ends as its token runs out or is refused,
// and the connector says so before a call finds out.
func TestSignInThatRanOut(t *testing.T) {
	e, s := newShell(t), newRotating(t)
	gen, _ := e.signedInAt(t, s)
	r := e.s.registry
	holds := func(tok *token) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.conns["demo.acct"].Token = tok
	}
	ended := func(how string) {
		t.Helper()
		if v := e.view(t); v.SignedIn || v.SignInError == "" {
			t.Errorf("%s: signed in %v, %q", how, v.SignedIn, v.SignInError)
		}
		if _, _, err := r.authHeaders(t.Context(), "demo.acct", gen); err == nil || !strings.Contains(err.Error(), "sign in to it again") {
			t.Errorf("%s: the call: %v", how, err)
		}
	}
	holds(&token{Access: "a0"})
	if v := e.view(t); !v.SignedIn || v.SignInError != "" {
		t.Fatalf("a token that lasts: signed in %v, %q", v.SignedIn, v.SignInError)
	}
	_, refuse, err := r.authHeaders(t.Context(), "demo.acct", gen)
	if err != nil {
		t.Fatal(err)
	}
	refuse()
	ended("refused")
	holds(&token{Access: "a0", Expiry: time.Unix(1, 0)})
	ended("ran out")
	if n := s.requests(); n != 0 {
		t.Errorf("%d token requests with nothing to renew", n)
	}
}

// What signs in with its own values says when the service refuses them.
func TestValuesTheServiceRefused(t *testing.T) {
	e, s := newShell(t), newRotating(t)
	s.resume()
	e.connect(t, map[string]any{"grant": "client", "tokenUrl": s.URL + "/token", "clientId": "app"}, s.URL)
	if v := e.view(t); v.SignedIn || v.SignInError != "" {
		t.Fatalf("before any call: %+v", v)
	}
	if _, err := e.callMe(t); err == nil || strings.Contains(err.Error(), "sign in") {
		t.Errorf("a refused call: %v", err)
	}
	if v := e.view(t); v.SignedIn || v.SignInError == "" {
		t.Errorf("after it: signed in %v, %q", v.SignedIn, v.SignInError)
	}
}

func TestSignOutCancelsRefresh(t *testing.T) {
	e := newShell(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	revoked := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/revoke" {
			revoked <- r.PostFormValue("token")
			<-release
			return
		}
		once.Do(func() { close(started) })
		<-release
		writeJSON(w, 200, map[string]string{"access_token": "late-token", "refresh_token": "late-refresh"})
	}))
	defer server.Close()
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	e.connect(t, map[string]any{"authorizationUrl": server.URL + "/auth", "tokenUrl": server.URL + "/token", "revocationUrl": server.URL + "/revoke",
		"clientId": "public"}, server.URL)
	r := e.s.registry
	const key = "demo.acct"
	r.mu.Lock()
	c := r.conns[key]
	c.Token = &token{Access: "expired", Refresh: "test-refresh", Expiry: time.Unix(1, 0)}
	generation := c.Generation
	r.mu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, _, err := r.authHeaders(t.Context(), key, generation)
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the provider never received a refresh")
	}
	if _, err := r.Change("demo", "acct", "signout", nil, nil); err != nil {
		t.Fatal(err)
	}
	resume()
	if err := <-done; !errors.Is(err, errChanged) {
		t.Fatalf("stale refresh accepted: %v", err)
	}
	if e.view(t).SignedIn {
		t.Fatal("signed in again after sign-out")
	}
	r.work.Wait()
	close(revoked)
	// Each is ended with a request of its own, and either can arrive first.
	ended := []string{<-revoked, <-revoked}
	slices.Sort(ended)
	if !slices.Equal(ended, []string{"late-refresh", "test-refresh"}) {
		t.Errorf("ended %q, not the sign-in it had and the one that came late", ended)
	}
}

// signIn signs demo's connector in as the person does in their browser.
func (e *shellEnv) signIn(t *testing.T) {
	t.Helper()
	page, err := e.s.registry.SignIn(t.Context(), "demo", "acct")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, page, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if !e.view(t).SignedIn {
		t.Fatalf("not signed in: %d", res.StatusCode)
	}
}

// revocations are those the service got, once all that were sent are done.
func (e *shellEnv) revocations(p *provider) []string {
	e.s.registry.work.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.revoked
	p.revoked = nil
	return got
}

// A connector that loses its sign-in has the service end it, as the client
// that signed in. Signing in again ends none: a service may count both as one.
func TestLostSignInIsRevoked(t *testing.T) {
	for tokenAuth, want := range map[string]string{
		"post":  ": S client_id=app-1&client_secret=s%26cret&token=ref",
		"basic": "app-1:s%26cret S token=ref",
		"none":  ": S client_id=app-1&token=ref",
	} {
		t.Run(tokenAuth, func(t *testing.T) {
			e, p := newShell(t), newProvider(t)
			auth := map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "revocationUrl": p.URL + "/revoke",
				"clientId": "{client_id}", "clientSecret": "client_secret", "tokenAuth": tokenAuth, "tokenHeaders": map[string]string{"X-Sub": "{sub}"}}
			inputs := map[string]string{"client_id": "app-1", "client_secret": "s&cret", "sub": "S"}
			r := e.s.registry
			for name, lose := range map[string]func() error{
				"signout": func() error { _, err := r.Change("demo", "acct", "signout", nil, nil); return err },
				"remove":  func() error { _, err := r.Change("demo", "acct", "remove", nil, nil); return err },
				"inputs": func() error {
					_, err := r.Change("demo", "acct", "inputs", map[string]string{"client_id": "app-2"}, nil)
					return err
				},
				"another recipe": func() error {
					e.connect(t, map[string]any{"grant": "client", "tokenUrl": p.URL + "/token"}, p.URL)
					return nil
				},
				"its app deleted": func() error { return r.ForgetApp("demo") },
				"signout, not saved": func() error {
					in := func(file string) {
						r.mu.Lock()
						defer r.mu.Unlock()
						r.file = file
					}
					defer in(r.file)
					in(filepath.Join(t.TempDir(), "missing", "registry.json"))
					if _, err := r.Change("demo", "acct", "signout", nil, nil); err == nil {
						return errors.New("saved where there is no folder")
					}
					return nil
				},
			} {
				e.connect(t, auth, p.URL)
				if _, err := r.Change("demo", "acct", "inputs", inputs, nil); err != nil {
					t.Fatal(err)
				}
				e.signIn(t)
				e.signIn(t)
				if _, err := r.Change("demo", "acct", "disable", nil, nil); err != nil {
					t.Fatal(err)
				}
				if got := e.revocations(p); len(got) != 0 {
					t.Errorf("%s: revoked while signed in: %q", name, got)
				}
				if err := lose(); err != nil {
					t.Fatal(err)
				}
				if got := e.revocations(p); len(got) != 1 || got[0] != want {
					t.Errorf("%s: revoked %q, not %q", name, got, want)
				}
			}
		})
	}
}

// The code that a service sends the person back with is good once. A tab closed
// as it is exchanged loses nothing, and a sign-in that comes of it is ended
// when the connector has changed since or can't be saved.
func TestCodeExchangeOutlivesItsTab(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	r := e.s.registry
	e.connect(t, map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "revocationUrl": p.URL + "/revoke", "clientId": "app"}, p.URL)
	back := func(tab context.Context) {
		t.Helper()
		page, err := r.SignIn(context.WithoutCancel(tab), "demo", "acct")
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(page)
		if err != nil {
			t.Fatal(err)
		}
		p.mu.Lock()
		p.challenge = u.Query().Get("code_challenge")
		p.mu.Unlock()
		r.mu.Lock()
		s := r.signIns["demo.acct"]
		r.mu.Unlock()
		s.srv.Handler.ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequestWithContext(tab, http.MethodGet, s.redirect+"?code=the-code&state="+s.state, nil))
	}
	tab, closeTab := context.WithCancel(t.Context())
	closeTab()
	back(tab)
	if !e.view(t).SignedIn {
		t.Fatal("a closed tab lost the sign-in")
	}
	p.mu.Lock()
	p.meanwhile = func() {
		if _, err := r.Change("demo", "acct", "signout", nil, nil); err != nil {
			t.Error(err)
		}
	}
	p.mu.Unlock()
	back(t.Context())
	if got := e.revocations(p); e.view(t).SignedIn || len(got) != 2 {
		t.Errorf("signed in after signing out, or the late sign-in not ended: %q", got)
	}
	missing := filepath.Join(t.TempDir(), "missing", "registry.json")
	p.mu.Lock()
	p.meanwhile = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.file = missing
	}
	p.mu.Unlock()
	back(t.Context())
	v, got := e.view(t), e.revocations(p)
	if v.SignedIn || v.SignInError != "the sign-in could not be saved" || len(got) != 1 {
		t.Errorf("a sign-in that couldn't be saved: signed in %v, says %q, ended %q", v.SignedIn, v.SignInError, got)
	}
}

// Only what the service gave is ended: not a refresh token the person gave,
// nor a sign-in while another connector is signed in with the same client.
func TestRevokesNothingElse(t *testing.T) {
	e, p := newShell(t), newProvider(t)
	r := e.s.registry
	auth := map[string]any{"grant": "refresh", "tokenUrl": p.URL + "/token", "revocationUrl": p.URL + "/revoke", "clientId": "app", "refreshToken": "own"}
	for own, want := range map[string]string{"ref": "token=tok-", "used": "token=ref"} {
		e.connect(t, auth, p.URL)
		if _, err := r.Change("demo", "acct", "inputs", map[string]string{"own": own}, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := e.callMe(t); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Change("demo", "acct", "remove", nil, nil); err != nil {
			t.Fatal(err)
		}
		if got := e.revocations(p); len(got) != 1 || !strings.Contains(got[0], want) {
			t.Errorf("given %q, revoked %q", own, got)
		}
	}

	auth = map[string]any{"authorizationUrl": p.URL + "/authorize", "tokenUrl": p.URL + "/token", "revocationUrl": p.URL + "/revoke", "clientId": "app"}
	e.connect(t, auth, p.URL)
	e.signIn(t)
	r.mu.Lock()
	same := r.conns["demo.acct"].Auth
	r.mu.Unlock()
	if _, err := r.Put(&connection{App: "demo", ID: "other", Kind: "http", BaseURL: p.URL, Auth: same}); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.conns["demo.other"].Token = &token{Access: "tok"}
	r.mu.Unlock()
	for i, id := range []string{"other", "acct"} {
		if _, err := r.Change("demo", id, "signout", nil, nil); err != nil {
			t.Fatal(err)
		}
		if got := e.revocations(p); len(got) != i {
			t.Errorf("signing %s out revoked %q", id, got)
		}
	}
}

func TestRefreshIncludesConfiguredAudience(t *testing.T) {
	e := newShell(t)
	p := newProvider(t)
	e.connect(t, map[string]any{"grant": "refresh", "tokenUrl": p.URL + "/token", "clientId": "app", "refreshToken": "refresh", "tokenParams": map[string]string{"audience": "books"}}, p.URL)
	if _, err := e.s.registry.Change("demo", "acct", "inputs", map[string]string{"refresh": "sample"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.callMe(t); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.forms) != 1 || p.forms[0].Get("audience") != "books" {
		t.Error("refresh omitted configured parameters")
	}
}

func TestTokenRequestsUseSeparateConnections(t *testing.T) {
	var connections atomic.Int32
	revoked := make(chan struct{})
	provider := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/revoke" {
			close(revoked)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, 200, map[string]string{"access_token": "access", "refresh_token": "refresh"})
	}))
	provider.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	provider.StartTLS()
	old := authTransport
	authTransport = func() *http.Transport {
		t := reach.Loopback.Transport()
		t.TLSClientConfig.RootCAs = x509.NewCertPool()
		t.TLSClientConfig.RootCAs.AddCert(provider.Certificate())
		return t
	}
	defer func() { authTransport = old }()
	defer provider.Close()

	r := &registry{ctx: t.Context()}
	login := &connection{App: "a", ID: "acct", Auth: &authSpec{Grant: "login", TokenURL: provider.URL, TokenField: "access_token"}}
	if _, err := r.fetchToken(t.Context(), login, nil); err != nil {
		t.Fatal(err)
	}
	client := &connection{App: "b", ID: "acct", Auth: &authSpec{Grant: "client", TokenURL: provider.URL, ClientID: "app"}}
	tok, err := r.fetchToken(t.Context(), client, nil)
	if err != nil {
		t.Fatal(err)
	}
	refresh := &connection{App: "b", ID: "other", Auth: &authSpec{TokenURL: provider.URL,
		TokenParams: map[string]string{"audience": "books"}}}
	if _, err := r.fetchToken(t.Context(), refresh, &token{Refresh: "other"}); err != nil {
		t.Fatal(err)
	}
	client.Auth.RevocationURL = provider.URL + "/revoke"
	r.revoke(client, tok)
	select {
	case <-revoked:
	case <-time.After(5 * time.Second):
		t.Fatal("missing revocation")
	}
	if n := connections.Load(); n != 4 {
		t.Fatalf("login, client credentials, refresh and revocation used %d TLS connections", n)
	}
}

func TestLateUnauthorizedResponse(t *testing.T) {
	e := newShell(t)
	p := newProvider(t)
	started, release := make(chan struct{}), make(chan struct{})
	finish := sync.OnceFunc(func() { close(release) })
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			close(started)
			<-release
			w.WriteHeader(401)
		case 2:
			w.WriteHeader(401)
		default:
			writeJSON(w, 200, map[string]bool{"ok": true})
		}
	}))
	defer srv.Close()
	defer finish()
	e.connect(t, map[string]any{"grant": "client", "tokenUrl": p.URL + "/token", "clientId": "app"}, srv.URL)
	plan, err := e.s.g.Plan(e.s.g.Node("acct_me"), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _, _ = plan.SendContext(t.Context()) }()
	select {
	case <-started:
	case <-done:
		t.Fatal("initial request failed")
	case <-time.After(5 * time.Second):
		t.Fatal("initial request timed out")
	}
	if _, err = e.callMe(t); err == nil {
		t.Fatal("expected rejection")
	}
	if _, err = e.callMe(t); err != nil {
		t.Fatal(err)
	}
	finish()
	<-done
	if _, err = e.callMe(t); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tokens != 2 {
		t.Errorf("%d token issues for one rejected credential", p.tokens)
	}
}

// A web API is told which program calls it, unless the connection says.
func TestAPIToldWhoCalls(t *testing.T) {
	e := newShell(t)
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.UserAgent()
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	e.connect(t, nil, srv.URL)
	for _, want := range []string{agent(), "own"} {
		if _, err := e.callMe(t); err != nil {
			t.Fatal(err)
		}
		if said := <-got; said != want {
			t.Errorf("said %q, not %q", said, want)
		}
		if _, err := e.s.registry.Change("demo", "acct", "headers", map[string]string{"user-agent": "own"}, nil); err != nil {
			t.Fatal(err)
		}
	}
}
