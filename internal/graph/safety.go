package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/textutil"
)

// ValidateAddress is the common policy for service endpoints, including
// discovery. Local HTTP is useful for services on this computer.
func ValidateAddress(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		(u.Scheme != "https" && (u.Scheme != "http" || (!strings.EqualFold(u.Hostname(), "localhost") && !net.ParseIP(u.Hostname()).IsLoopback()))) {
		return errors.New("use an HTTPS service address (or HTTP on this computer) without credentials or a fragment")
	}
	return nil
}

func sameOrigin(base, address string) bool {
	if ValidateAddress(address) != nil {
		return false
	}
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	v, _ := url.Parse(address)
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return u.Scheme == v.Scheme && strings.EqualFold(u.Hostname(), v.Hostname()) && port(u) == port(v)
}

// DisplayEndpoint is a service address as it is shown: its origin alone, as a
// configured one can contain a key anywhere after the host.
func DisplayEndpoint(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return hidden
	}
	base := u.Scheme + "://" + u.Host
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" {
		base += "/…"
	}
	return base
}

// hidden stands where a value isn't shown.
const hidden = "[redacted]"

// What gives a secret away: the shape of a key, or what a text calls it.
const (
	keyText   = `\b(?:sk-[A-Za-z0-9_-]{16,}|AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{30,}|xox[abp]-[A-Za-z0-9-]{10,})|-----BEGIN [A-Z ]*PRIVATE KEY-----`
	namedText = `(?i:password|passwd|api[_-]?key|secret|token|authorization)"?\s*[:=]\s*"?`
)

var (
	privateField = regexp.MustCompile(`(?i)(?:authorization|password|passwd|secret|token|api[_-]?key|private[_-]?key|cookie|credential)`)
	publicField  = regexp.MustCompile(`(?i)secretar[iy]`)
	secretText   = regexp.MustCompile(keyText + `|` + namedText + `[^\s",}\]]{6,}`)
	privateText  = regexp.MustCompile(keyText + `[\s\S]*|(?i:bearer)\s+[^\s",]+|` + namedText + `(?:(?i:bearer|basic)\s+)?[^\s",]+`) // a private key to the end
	addressText  = regexp.MustCompile(`https?://[^\s"'<>)]+`)
)

// LooksSecret says whether a text seems to hold a password, a key or a token.
func LooksSecret(text string) bool { return secretText.MatchString(text) }

// Redact is JSON data for a record or a line of progress, which nobody decides
// about: without the values of fields named as secrets, what looks like a
// password or a key in a text, and what follows the host in an address.
func Redact(v any) any { return copyValue(v, redactText) }

// Review is JSON data for whoever decides about it. Only the values of fields
// named as secrets are left out. A text is whole, whatever it looks like: what
// was left out of it could be what they would refuse.
func Review(v any) any { return copyValue(v, func(text string) string { return text }) }

func redactText(text string) string {
	return textutil.RedactBasic(privateText.ReplaceAllString(addressText.ReplaceAllStringFunc(text, DisplayEndpoint), hidden))
}

// private says whether the value v of a field called name is a secret. A number of tokens isn't.
func private(name string, v any) bool {
	switch v.(type) {
	case json.Number, float64, int:
		name = strings.ReplaceAll(strings.ToLower(name), "tokens", "")
	}
	return privateField.MatchString(publicField.ReplaceAllString(name, ""))
}

// copyValue is a copy of JSON data: whole when text is nil, and otherwise with
// text's word for each text in it and without the values of private fields.
func copyValue(v any, text func(string) string) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return nil
		}
		m := make(map[string]any, len(x))
		for k, elem := range x {
			if text != nil && private(k, elem) {
				m[k] = hidden
			} else {
				m[k] = copyValue(elem, text)
			}
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			out[i] = copyValue(elem, text)
		}
		return out
	case string:
		if text != nil {
			return text(x)
		}
	}
	return v
}

// unhide is what a person made of shown, which they were given in place of
// args, with the secrets they weren't shown where they left the mark for them.
// An item of a list has no name to go by, so it gets its secrets only as it was
// shown and in its place.
func unhide(edited, shown, args any) (any, error) {
	switch x := edited.(type) {
	case map[string]any:
		was, _ := shown.(map[string]any)
		real, _ := args.(map[string]any)
		out := make(map[string]any, len(x))
		for k, elem := range x {
			if secret, given := real[k]; given && elem == hidden && was[k] == hidden {
				out[k] = secret
				continue
			}
			var err error
			if out[k], err = unhide(elem, was[k], real[k]); err != nil {
				return nil, err
			}
		}
		return out, nil
	case []any:
		was, _ := shown.([]any)
		real, _ := args.([]any)
		if digest(was) == digest(real) {
			return edited, nil // nothing was hidden
		}
		out := make([]any, len(x))
		for i, elem := range x {
			switch {
			case len(x) == len(was) && digest(elem) == digest(was[i]):
				elem = real[i]
			case marked(elem):
				return nil, errors.New("an item with a hidden value changed in its list: leave the list as it was, or write the value")
			}
			out[i] = elem
		}
		return out, nil
	}
	return edited, nil
}

// marked says whether the mark of a hidden value is somewhere in v.
func marked(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for _, elem := range x {
			if marked(elem) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, marked)
	}
	return v == hidden
}

func digest(v any) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ConfigDigest includes the kind-specific JSON, independent of its formatting.
func (c *Client) ConfigDigest() string {
	var cfg any
	_ = jsonutil.Decode(c.raw, &cfg)
	return digest([]any{cfg, c, c.Revision, c.Literal})
}
