package web

import (
	"maps"
	"net/http"
	"testing"
)

// Each rule gives exactly its headers, with the values it has always had.
func TestRules(t *testing.T) {
	const csp = "Content-Security-Policy"
	for name, test := range map[string]struct {
		rule func(http.Header)
		want map[string]string
	}{
		"NoSniff":            {NoSniff, map[string]string{"X-Content-Type-Options": "nosniff"}},
		"HTTPSOnly":          {HTTPSOnly, map[string]string{"Strict-Transport-Security": "max-age=31536000"}},
		"NoReferrer":         {NoReferrer, map[string]string{"Referrer-Policy": "no-referrer"}},
		"SameOriginReferrer": {SameOriginReferrer, map[string]string{"Referrer-Policy": "same-origin"}},
		"OriginReferrer":     {OriginReferrer, map[string]string{"Referrer-Policy": "strict-origin"}},
		"SameOriginOnly":     {SameOriginOnly, map[string]string{"Cross-Origin-Resource-Policy": "same-origin"}},
		"AnyOrigin": {func(h http.Header) { AnyOrigin(h, "POST") }, map[string]string{"Access-Control-Allow-Origin": "*",
			"Access-Control-Allow-Methods": "POST, OPTIONS", "Access-Control-Allow-Headers": "Content-Type, Authorization, MCP-Protocol-Version"}},
		"AllowOrigin": {func(h http.Header) { AllowOrigin(h, "https://a.example") }, map[string]string{"Vary": "Origin",
			"Access-Control-Allow-Origin": "https://a.example"}},
		"Unframed":        {Unframed, map[string]string{csp: "frame-ancestors 'none'"}},
		"FramedBy itself": {func(h http.Header) { FramedBy(h) }, map[string]string{csp: "frame-ancestors 'self'"}},
		"FramedBy a home": {func(h http.Header) { FramedBy(h, "https://home.example") }, map[string]string{csp: "frame-ancestors 'self' https://home.example"}},
		"Inert":           {Inert, map[string]string{csp: "default-src 'none'; frame-ancestors 'none'"}},
		"Data":            {Data, map[string]string{csp: "default-src 'none'; sandbox", "X-Content-Type-Options": "nosniff"}},
		"Picture": {Picture, map[string]string{csp: "default-src 'none'; style-src 'unsafe-inline'; sandbox",
			"X-Content-Type-Options": "nosniff"}},
		"Text":     {Text, map[string]string{csp: "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"}},
		"OwnFiles": {OwnFiles, map[string]string{csp: "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"}},
		"SandboxedFile": {func(h http.Header) { SandboxedFile(h, "https://home.example") }, map[string]string{
			csp:                            "sandbox allow-scripts allow-pointer-lock; frame-ancestors 'self' https://home.example",
			"Access-Control-Allow-Origin":  "*",
			"Cross-Origin-Resource-Policy": "cross-origin"}},
		"SignInPage": {func(h http.Header) { SignInPage(h, "body{}", "https://chat.example") }, map[string]string{
			// The SHA-256 of "body{}".
			csp:               "default-src 'none'; style-src 'sha256-fJgEClQWV1hGkK4qHMO0KotTsVnMYMXTq7/suurGyUo='; form-action 'self' https://chat.example; frame-ancestors 'none'; base-uri 'none'",
			"Referrer-Policy": "strict-origin", "X-Frame-Options": "DENY"}},
		"DevicePage": {func(h http.Header) { Unframed(h); DevicePage(h, "") }, map[string]string{
			csp: "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'"}},
		"DevicePage with its script": {func(h http.Header) { FramedBy(h, "https://home.example"); DevicePage(h, "n0nce") }, map[string]string{
			csp: "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'self' https://home.example; script-src 'nonce-n0nce'; connect-src 'self' https:; frame-src https:"}},
		"KeepPage": {func(h http.Header) { FramedBy(h, "https://home.example"); KeepPage(h) }, map[string]string{
			csp: "default-src 'none'; script-src 'self'; worker-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self' https://home.example"}},
		"App": {func(h http.Header) { App(h, "http://demo.localhost:4721") }, map[string]string{
			csp: "default-src 'self'; base-uri 'self'; form-action 'self'; object-src 'none'; " +
				"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' data: blob:; style-src 'self' 'unsafe-inline' data: blob:; " +
				"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data: blob:; " +
				"worker-src 'self' blob:; frame-src 'self' blob:; connect-src 'self' data: blob: ws://demo.localhost:4721",
			"Referrer-Policy": "same-origin", "X-DNS-Prefetch-Control": "off"}},
		"App in a sandboxed file": {func(h http.Header) { SandboxedFile(h); App(h, "https://demo.example") }, map[string]string{
			csp: "sandbox allow-scripts allow-pointer-lock; frame-ancestors 'self'; default-src 'self'; base-uri 'self'; form-action 'self'; object-src 'none'; " +
				"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' data: blob:; style-src 'self' 'unsafe-inline' data: blob:; " +
				"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data: blob:; " +
				"worker-src 'self' blob:; frame-src 'self' blob:; connect-src 'self' data: blob: wss://demo.example",
			"Access-Control-Allow-Origin": "*", "Cross-Origin-Resource-Policy": "cross-origin",
			"Referrer-Policy": "same-origin", "X-DNS-Prefetch-Control": "off"}},
	} {
		h := http.Header{}
		test.rule(h)
		got := map[string]string{}
		for k, v := range h {
			if len(v) != 1 {
				t.Errorf("%s: %s has %d values", name, k, len(v))
			}
			got[k] = v[0]
		}
		want := map[string]string{}
		for k, v := range test.want {
			want[http.CanonicalHeaderKey(k)] = v
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", name, got, want)
		}
	}
}
