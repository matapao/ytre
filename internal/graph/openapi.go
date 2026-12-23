package graph

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/textutil"
)

type oaParam struct {
	Name        string         `json:"name"`
	In          string         `json:"in"`
	Required    bool           `json:"required"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema"`
}

// oaContent is a body, asked for or answered, by content type.
type oaContent struct {
	Required bool `json:"required"`
	Content  map[string]struct {
		Schema map[string]any `json:"schema"`
	} `json:"content"`
}

// oaOp is an operation. Its parameters, body and answers may each refer to
// the document's components instead.
type oaOp struct {
	OperationID string                     `json:"operationId"`
	Summary     string                     `json:"summary"`
	Description string                     `json:"description"`
	Parameters  []json.RawMessage          `json:"parameters"`
	RequestBody json.RawMessage            `json:"requestBody"`
	Responses   map[string]json.RawMessage `json:"responses"`
}

// fromOpenAPI reads the operations a document describes as tools. One that
// needs what a call can't carry isn't offered: left names it and why.
func fromOpenAPI(text string) (found []Discovered, left []string, err error) {
	var doc struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas       map[string]map[string]any  `json:"schemas"`
			Parameters    map[string]json.RawMessage `json:"parameters"`
			RequestBodies map[string]json.RawMessage `json:"requestBodies"`
			Responses     map[string]json.RawMessage `json:"responses"`
		} `json:"components"`
	}
	if err := jsonutil.Decode([]byte(text), &doc); err != nil {
		return nil, nil, fmt.Errorf("openapi: %w (JSON documents only)", err)
	}
	// Depth alone does not bound a document with many references to the
	// same large component. Charge its encoded size on every expansion.
	remaining := maxServiceResponse
	leave := func(what string, why any) {
		line := textutil.Clip(fmt.Sprintf("%s: %v", what, why), 300)
		remaining -= len(line)
		left = append(left, line)
	}
	sizes := map[string]int{}
	missing := "" // what a schema refers to and isn't here
	var resolve func(v any, depth int) any
	resolve = func(v any, depth int) any {
		if remaining < 0 {
			return nil
		}
		switch x := v.(type) {
		case map[string]any:
			if r, ok := x["$ref"].(string); ok {
				if depth == 8 {
					return map[string]any{} // a schema in itself: what is deeper can be anything
				}
				name := strings.TrimPrefix(r, "#/components/schemas/")
				component, known := doc.Components.Schemas[name]
				if !known {
					missing = r
				}
				if sizes[name] == 0 {
					b, err := json.Marshal(component)
					if err != nil {
						remaining = -1
						return nil
					}
					sizes[name] = len(b)
				}
				remaining -= sizes[name]
				return resolve(component, depth+1)
			}
			out := map[string]any{}
			for k, e := range x {
				out[k] = resolve(e, depth)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, e := range x {
				out[i] = resolve(e, depth)
			}
			return out
		}
		return v
	}
	schema := func(s map[string]any) map[string]any {
		if s == nil {
			return nil
		}
		r, _ := resolve(s, 0).(map[string]any)
		return r
	}
	// read takes raw, or what it refers to among components, into v.
	read := func(raw json.RawMessage, kind string, components map[string]json.RawMessage, v any) error {
		for range 8 {
			var at struct {
				Ref string `json:"$ref"`
			}
			if jsonutil.Decode(raw, &at) != nil {
				break
			}
			if at.Ref == "" {
				if jsonutil.Decode(raw, v) == nil {
					return nil
				}
				break
			}
			name, _ := strings.CutPrefix(at.Ref, "#/components/"+kind+"/")
			raw = components[name]
			if remaining -= len(raw); remaining < 0 {
				break
			}
		}
		return fmt.Errorf("its %s can't be read", kind)
	}
	// parameters are an operation's own, and those of its path that it doesn't
	// describe anew.
	parameters := func(own, path []json.RawMessage) ([]oaParam, error) {
		type field struct{ in, name string }
		given := map[field]bool{}
		var params []oaParam
		for i, raw := range slices.Concat(own, path) {
			var p oaParam
			if err := read(raw, "parameters", doc.Components.Parameters, &p); err != nil {
				return nil, err
			}
			if at := (field{p.In, p.Name}); i < len(own) {
				given[at] = true
			} else if given[at] {
				continue
			}
			params = append(params, p)
		}
		return params, nil
	}
	tool := func(m, p string, op oaOp, common []json.RawMessage) (*Node, error) {
		params, err := parameters(op.Parameters, common)
		if err != nil {
			return nil, err
		}
		var body *oaContent
		if op.RequestBody != nil {
			if err := read(op.RequestBody, "requestBodies", doc.Components.RequestBodies, &body); err != nil {
				return nil, err
			}
		}
		missing = ""
		spec, in, err := oaInput(m, p, params, body, schema)
		if err == nil && missing != "" {
			err = fmt.Errorf("its schema refers to %s, which can't be read", missing)
		}
		if err != nil {
			return nil, err
		}
		var outSchema map[string]any
		for _, code := range []string{"200", "201"} {
			var answer oaContent
			if raw := op.Responses[code]; raw != nil && read(raw, "responses", doc.Components.Responses, &answer) == nil {
				if ct, ok := answer.Content["application/json"]; ok {
					if s := schema(ct.Schema); s != nil && s["type"] == "object" {
						outSchema = s
					}
				}
			}
		}
		ann := map[string]any{}
		switch m {
		case "GET":
			ann["readOnlyHint"] = true
		case "DELETE":
			ann["destructiveHint"] = true
		case "PUT":
			ann["idempotentHint"] = true
		}
		desc := op.Summary
		if op.Description != "" {
			desc = strings.TrimSpace(desc + ". " + op.Description)
		}
		call, _ := json.Marshal(spec)
		return &Node{Description: desc, InputSchema: in, OutputSchema: outSchema, Annotations: ann, Behind: &Behind{Call: call}}, nil
	}
	for _, p := range slices.Sorted(maps.Keys(doc.Paths)) {
		if !strings.HasPrefix(p, "/") {
			return nil, nil, fmt.Errorf("OpenAPI paths must be relative to the service")
		}
		var common []json.RawMessage
		if raw := doc.Paths[p]["parameters"]; raw != nil && jsonutil.Decode(raw, &common) != nil {
			return nil, nil, fmt.Errorf("invalid OpenAPI path parameters")
		}
		if doc.Paths[p]["$ref"] != nil {
			leave(p, "its operations are described elsewhere")
		}
		for _, method := range slices.Sorted(maps.Keys(doc.Paths[p])) {
			if remaining < 0 {
				break
			}
			m := strings.ToUpper(method)
			if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE"}, m) {
				continue // what else a path says of itself
			}
			var op oaOp
			var n *Node
			err := jsonutil.Decode(doc.Paths[p][method], &op)
			if err != nil {
				err = fmt.Errorf("it can't be read")
			} else {
				n, err = tool(m, p, op, common)
			}
			id := cmp.Or(op.OperationID, strings.ToLower(m)+"_"+p)
			if err != nil {
				leave(fmt.Sprintf("%s (%s %s)", id, m, p), err)
				continue
			}
			found = append(found, Discovered{Name: id, Node: n})
		}
	}
	if remaining < 0 {
		return nil, nil, fmt.Errorf("OpenAPI schema expansion exceeds 16 MiB")
	}
	return found, left, nil
}

// oaInput builds the public schema and its matching wire mapping together.
// A caller supplies one flat object, so a name in two locations is ambiguous.
func oaInput(method, path string, params []oaParam, body *oaContent, schema func(map[string]any) map[string]any) (httpCall, map[string]any, error) {
	c := httpCall{Method: method, Path: path, Body: "none"}
	props := map[string]any{}
	switch method {
	case "HEAD", "OPTIONS", "TRACE":
		return c, nil, fmt.Errorf("a call with this method isn't offered")
	}
	for _, p := range params {
		switch p.In {
		case "path", "query":
		case "header", "cookie":
			// OpenAPI has these three headers ignored here: the client sends its own.
			ignored := p.In == "header" && slices.Contains([]string{"accept", "content-type", "authorization"}, strings.ToLower(p.Name))
			if p.Required && !ignored {
				return c, nil, fmt.Errorf("it needs the %s %s", p.In, p.Name)
			}
			continue
		default:
			return c, nil, fmt.Errorf("its parameter %s goes in %q, which isn't sent", p.Name, p.In)
		}
		if _, exists := props[p.Name]; exists || p.Name == "" || (p.In == "path") != strings.Contains(path, "{"+p.Name+"}") {
			return c, nil, fmt.Errorf("its parameter %s is ambiguous", p.Name)
		}
		s := map[string]any{}
		maps.Copy(s, schema(p.Schema))
		if p.Description != "" {
			s["description"] = p.Description
		}
		props[p.Name] = s
		if p.Required || p.In == "path" {
			c.Required = append(c.Required, p.Name)
		}
		if p.In == "query" {
			c.Query = append(c.Query, p.Name)
		}
	}
	if body != nil {
		ct, ok := body.Content["application/json"]
		bs := schema(ct.Schema)
		switch {
		case method == "GET":
			return c, nil, fmt.Errorf("a GET is sent without a body, and it takes one")
		case !ok:
			return c, nil, fmt.Errorf("its body is %s, and only application/json is sent",
				cmp.Or(strings.Join(slices.Sorted(maps.Keys(body.Content)), " or "), "of no named type"))
		case bs == nil:
			return c, nil, fmt.Errorf("its body isn't described")
		}
		c.BodyRequired = body.Required
		bp, _ := bs["properties"].(map[string]any)
		if len(bp) == 0 {
			c.Body = "value"
			bp = map[string]any{"body": bs}
			if c.BodyRequired {
				c.Required = append(c.Required, "body")
			}
		} else {
			c.Body = "fields"
			req, _ := bs["required"].([]any)
			for _, raw := range req {
				name, ok := raw.(string)
				if !ok || bp[name] == nil {
					return c, nil, fmt.Errorf("its body requires %v, which it doesn't describe", raw)
				}
				if c.BodyRequired {
					c.Required = append(c.Required, name)
				} else {
					c.RequiredIfBody = append(c.RequiredIfBody, name)
				}
			}
		}
		for k, v := range bp {
			if _, exists := props[k]; exists || strings.Contains(path, "{"+k+"}") {
				return c, nil, fmt.Errorf("%s is in its body and among its parameters", k)
			}
			props[k] = v
		}
	}
	in := map[string]any{"type": "object", "properties": props}
	if len(c.Required) > 0 {
		in["required"] = c.Required
	}
	return c, in, nil
}
