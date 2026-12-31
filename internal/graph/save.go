package graph

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// save says that what a call answers is a file, which goes in the caller's
// folder and not to the caller. Where to is part of the request the person
// approves, and is never sent to the service.
type save struct {
	To       string `json:"to"`                 // the argument with the path to save it at
	From     string `json:"from,omitempty"`     // the answer's field that holds the file; without it, the answer is the file
	Encoding string `json:"encoding,omitempty"` // of that field: base64 or base64url
}

func (s *save) plan(args map[string]any) (map[string]any, error) {
	if s.To == "" || (s.From == "") != (s.Encoding == "") || s.From != "" && s.Encoding != "base64" && s.Encoding != "base64url" {
		return nil, errors.New("a call that saves a file names the argument that says where, and a field with its encoding or neither")
	}
	path, _ := args[s.To].(string)
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("missing argument(s): %s", s.To)
	}
	p := map[string]any{"path": path}
	if s.From != "" {
		p["from"], p["encoding"] = s.From, s.Encoding
	}
	return p, nil
}

// SavesTo is the path the answer is to be saved at, "" for a call whose answer
// goes to the caller.
func (r *Request) SavesTo() string {
	to, _ := r.wire["save"].(map[string]any)
	path, _ := to["path"].(string)
	return path
}

// File is the file in what the service answered a call that saves one.
func (r *Request) File(out *Outcome) ([]byte, error) {
	to, _ := r.wire["save"].(map[string]any)
	from, _ := to["from"].(string)
	if from == "" {
		return []byte(out.Text), nil
	}
	data, _ := out.Data.(map[string]any)
	text, ok := data[from].(string)
	if !ok {
		return nil, fmt.Errorf("the answer has no file in %s", from)
	}
	enc := base64.RawStdEncoding
	if to["encoding"] == "base64url" {
		enc = base64.RawURLEncoding
	}
	b, err := enc.DecodeString(strings.TrimRight(text, "="))
	if err != nil {
		return nil, fmt.Errorf("the file in %s can't be read", from)
	}
	return b, nil
}
