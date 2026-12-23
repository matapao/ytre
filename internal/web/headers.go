// Package web holds what ytre tells a browser and what it checks of a
// browser's requests: the headers that keep each answer to its origin, its
// frame and its type; the checks of Origin, Fetch Metadata and the header only
// the person's page sends; and what every origin has under /.webapps/. The
// code that serves a page calls it for each rule and keeps its own logic. It
// holds no state.
package web

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
)

const policy = "Content-Security-Policy"

// NoSniff: the answer is read only as its Content-Type says.
func NoSniff(h http.Header) { h.Set("X-Content-Type-Options", "nosniff") }

// HTTPSOnly: a name reached over HTTPS is reached only over HTTPS, for a
// year.
func HTTPSOnly(h http.Header) { h.Set("Strict-Transport-Security", "max-age=31536000") }

// NoReferrer: what the answer links to or asks for learns no address of it.
func NoReferrer(h http.Header) { h.Set("Referrer-Policy", "no-referrer") }

// SameOriginReferrer: only its own origin learns its address. A form's POST
// keeps its Origin, which no-referrer makes null.
func SameOriginReferrer(h http.Header) { h.Set("Referrer-Policy", "same-origin") }

// OriginReferrer: what it posts to learns its origin alone, and only over
// HTTPS: a form's POST keeps its Origin without disclosing the address.
func OriginReferrer(h http.Header) { h.Set("Referrer-Policy", "strict-origin") }

// SameOriginOnly: only a page of the same origin may read the answer.
func SameOriginOnly(h http.Header) { h.Set("Cross-Origin-Resource-Policy", "same-origin") }

// AnyOrigin: a page of any origin may call method and read the answer, which
// carries nothing a cookie gives.
func AnyOrigin(h http.Header, method string) {
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", method+", OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, MCP-Protocol-Version")
}

// AllowOrigin: the page at origin may read the answer, which differs by it.
func AllowOrigin(h http.Header, origin string) {
	h.Set("Vary", "Origin")
	h.Set("Access-Control-Allow-Origin", origin)
}

// Unframed: no page frames it.
func Unframed(h http.Header) { h.Set(policy, "frame-ancestors 'none'") }

// FramedBy: only its own origin and the origins given frame it.
func FramedBy(h http.Header, origins ...string) { h.Set(policy, "frame-ancestors "+self(origins)) }

// Inert: nothing in it loads or runs, and no page frames it.
func Inert(h http.Header) { h.Set(policy, "default-src 'none'; frame-ancestors 'none'") }

// Data: an answer fetched as data, which never runs as a page.
func Data(h http.Header) {
	h.Set(policy, "default-src 'none'; sandbox")
	NoSniff(h)
}

// Picture: a picture, with nothing in it that runs, never read as anything
// else.
func Picture(h http.Header) {
	h.Set(policy, "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	NoSniff(h)
}

// Text: a page of text with its own style, with nothing that runs or posts,
// never framed.
func Text(h http.Header) {
	h.Set(policy, "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
}

// OwnFiles: a page of its own origin's files and inline pictures, which posts
// nowhere, never framed.
func OwnFiles(h http.Header) {
	h.Set(policy, "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}

// SandboxedFile: an app's file that runs in a sandbox of its own, framed by
// its own origin and the origins given, which a page of any origin may
// fetch.
func SandboxedFile(h http.Header, framers ...string) {
	h.Set(policy, "sandbox allow-scripts allow-pointer-lock; frame-ancestors "+self(framers))
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
}

// SignInPage: a page with the one style given, which posts to its own origin
// and to the origins given, never framed. It tells what it posts to its
// origin alone.
func SignInPage(h http.Header, style string, postsTo ...string) {
	sum := sha256.Sum256([]byte(style))
	h.Set(policy, "default-src 'none'; style-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+
		"'; form-action "+self(postsTo)+"; frame-ancestors 'none'; base-uri 'none'")
	OriginReferrer(h)
	h.Set("X-Frame-Options", "DENY")
}

// DevicePage: a page with its own style, which posts to its own origin, with
// the framing the answer has. With a nonce, its one script runs, connects to
// its own origin and any HTTPS one, and may frame a page of any HTTPS one.
func DevicePage(h http.Header, nonce string) {
	csp := "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; " + h.Get(policy)
	if nonce != "" {
		csp += "; script-src 'nonce-" + nonce + "'; connect-src 'self' https:; frame-src https:"
	}
	h.Set(policy, csp)
}

// KeepPage: a page of its own origin's scripts, worker and connections
// alone, with the framing the answer has.
func KeepPage(h http.Header) {
	h.Set(policy, "default-src 'none'; script-src 'self'; worker-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; "+h.Get(policy))
}

// App: an app's page, at page, its origin: its own files and inline code,
// with in-memory modules, workers, WebAssembly and its own frames, which
// connects to its origin and its socket there. Some browsers need the socket
// named even when it is the page's own origin. It adds to the policy the
// answer has.
func App(h http.Header, page string) {
	const app = "default-src 'self'; base-uri 'self'; form-action 'self'; object-src 'none'; " +
		"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' data: blob:; style-src 'self' 'unsafe-inline' data: blob:; " +
		"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data: blob:; " +
		"worker-src 'self' blob:; frame-src 'self' blob:; connect-src 'self' data: blob: ws"
	csp := h.Get(policy)
	if csp != "" {
		csp += "; "
	}
	h.Set(policy, csp+app+strings.TrimPrefix(page, "http"))
	SameOriginReferrer(h)
	h.Set("X-DNS-Prefetch-Control", "off")
}

// Relayed are the headers of a page's answer that a relay passes on.
var Relayed = []string{"Content-Type", policy, "Content-Disposition", "Content-Range", "Accept-Ranges", "Referrer-Policy",
	"X-Content-Type-Options", "X-DNS-Prefetch-Control", "Cross-Origin-Resource-Policy", "Location", "X-WebApps-Shell",
	"X-WebApps-Page", "X-WebApps-Worker", "ETag", "Last-Modified", "Date", "Permissions-Policy", "Retry-After"}

func self(origins []string) string {
	return strings.Join(append([]string{"'self'"}, origins...), " ")
}
