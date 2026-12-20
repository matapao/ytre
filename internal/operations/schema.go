package operations

// The subset of JSON Schema 2020-12 an operation's schemas may use, and a
// validator for it. operations.js has the same rules (ui/operations.ts), and
// testdata/schemas.json holds the examples both must answer alike.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/matapao/ytre/internal/jsonutil"
)

// Schema is a compiled schema of the subset.
type Schema struct {
	types      []string
	properties map[string]*Schema
	required   []string
	closed     bool    // additionalProperties: false
	additional *Schema // additionalProperties as a schema
	items      *Schema
	enum       []any
	hasConst   bool
	constant   any
	minimum    *float64
	maximum    *float64
	minLength  int
	maxLength  int // -1 for none
	pattern    *regexp.Regexp
}

var typeNames = []string{"object", "array", "string", "number", "integer", "boolean", "null"}

const (
	maxDepth   = 32
	maxNodes   = 1024
	maxEnum    = 256
	maxPattern = 256     // characters
	maxLength  = 1 << 31 // the longest minLength or maxLength
)

// Compile checks raw against the subset and compiles it.
func Compile(raw json.RawMessage) (*Schema, error) {
	var v any
	if err := jsonutil.Decode(raw, &v); err != nil {
		return nil, errors.New("not JSON")
	}
	nodes := 0
	return compile(v, "", 0, &nodes)
}

func compile(v any, at string, depth int, nodes *int) (*Schema, error) {
	*nodes++
	if depth > maxDepth || *nodes > maxNodes {
		return nil, fmt.Errorf("%s: too deep or too large", at)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: a schema is an object", at)
	}
	s := &Schema{maxLength: -1}
	fail := func(word, why string) error { return fmt.Errorf("%s/%s: %s", at, word, why) }
	for _, word := range slices.Sorted(func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}) {
		val := m[word]
		switch word {
		case "type":
			switch t := val.(type) {
			case string:
				s.types = []string{t}
			case []any:
				for _, x := range t {
					name, ok := x.(string)
					if !ok || slices.Contains(s.types, name) {
						return nil, fail(word, "a list of distinct type names")
					}
					s.types = append(s.types, name)
				}
				if len(s.types) == 0 {
					return nil, fail(word, "at least one type")
				}
			default:
				return nil, fail(word, "a type name or a list of them")
			}
			for _, t := range s.types {
				if !slices.Contains(typeNames, t) {
					return nil, fail(word, "unknown type "+strconv.Quote(t))
				}
			}
		case "properties":
			props, ok := val.(map[string]any)
			if !ok {
				return nil, fail(word, "an object of schemas")
			}
			s.properties = map[string]*Schema{}
			for name, p := range props {
				c, err := compile(p, at+"/properties/"+name, depth+1, nodes)
				if err != nil {
					return nil, err
				}
				s.properties[name] = c
			}
		case "required":
			list, ok := val.([]any)
			if !ok {
				return nil, fail(word, "a list of names")
			}
			for _, x := range list {
				name, ok := x.(string)
				if !ok || slices.Contains(s.required, name) {
					return nil, fail(word, "a list of distinct names")
				}
				s.required = append(s.required, name)
			}
		case "additionalProperties":
			switch a := val.(type) {
			case bool:
				s.closed = !a
			default:
				c, err := compile(a, at+"/additionalProperties", depth+1, nodes)
				if err != nil {
					return nil, err
				}
				s.additional = c
			}
		case "items":
			c, err := compile(val, at+"/items", depth+1, nodes)
			if err != nil {
				return nil, err
			}
			s.items = c
		case "enum":
			list, ok := val.([]any)
			if !ok || len(list) == 0 || len(list) > maxEnum {
				return nil, fail(word, "a list of 1 to 256 values")
			}
			s.enum = list
		case "const":
			s.hasConst, s.constant = true, val
		case "minimum", "maximum":
			n, ok := val.(json.Number)
			f, valid := number(n)
			if !ok || !valid {
				return nil, fail(word, "a number")
			}
			if word == "minimum" {
				s.minimum = &f
			} else {
				s.maximum = &f
			}
		case "minLength", "maxLength":
			// As a page reads it: 3 and 3.0 are the same number.
			n, ok := val.(json.Number)
			f, valid := number(n)
			if !ok || !valid || f != math.Trunc(f) || f < 0 || f > maxLength {
				return nil, fail(word, "a whole number, 0 or more")
			}
			if word == "minLength" {
				s.minLength = int(f)
			} else {
				s.maxLength = int(f)
			}
		case "pattern":
			src, ok := val.(string)
			if !ok || utf8.RuneCountInString(src) > maxPattern {
				return nil, fail(word, "a pattern of at most 256 characters")
			}
			re, err := Pattern(src)
			if err != nil {
				return nil, fail(word, err.Error())
			}
			s.pattern = re
		default:
			return nil, fail(word, "not in the subset of JSON Schema operations use")
		}
	}
	return s, nil
}

// number is a JSON number as a page reads it: a double, which must be finite.
// Go and the page compare numbers the same way only so.
func number(n json.Number) (float64, bool) {
	f, err := strconv.ParseFloat(string(n), 64)
	return f, err == nil && !math.IsInf(f, 0)
}

// Check says why v, as jsonutil.Decode reads JSON, doesn't match s, or nil.
func (s *Schema) Check(v any) error { return s.check(v, "") }

func typeOf(v any) string {
	switch x := v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case json.Number:
		if f, ok := number(x); ok && f == math.Trunc(f) {
			return "integer"
		}
		return "number"
	case bool:
		return "boolean"
	case nil:
		return "null"
	}
	return ""
}

func (s *Schema) check(v any, at string) error {
	where := func(why string) error {
		if at == "" {
			return errors.New(why)
		}
		return fmt.Errorf("%s: %s", at, why)
	}
	t := typeOf(v)
	if t == "" {
		return where("not a JSON value")
	}
	if n, ok := v.(json.Number); ok {
		if _, valid := number(n); !valid {
			return where("a number out of range")
		}
	}
	if s.types != nil && !slices.Contains(s.types, t) && (t != "integer" || !slices.Contains(s.types, "number")) {
		return where("must be " + strings.Join(s.types, " or "))
	}
	if s.hasConst && !equal(v, s.constant) {
		return where("must be the one value allowed")
	}
	if s.enum != nil && !slices.ContainsFunc(s.enum, func(e any) bool { return equal(v, e) }) {
		return where("must be one of the values allowed")
	}
	switch x := v.(type) {
	case json.Number:
		f, _ := number(x)
		if s.minimum != nil && f < *s.minimum {
			return where("too small")
		}
		if s.maximum != nil && f > *s.maximum {
			return where("too large")
		}
	case string:
		n := utf8.RuneCountInString(x)
		if n < s.minLength {
			return where("too short")
		}
		if s.maxLength >= 0 && n > s.maxLength {
			return where("too long")
		}
		if s.pattern != nil && !s.pattern.MatchString(x) {
			return where("doesn't match its pattern")
		}
	case []any:
		if s.items != nil {
			for i, item := range x {
				if err := s.items.check(item, at+"/"+strconv.Itoa(i)); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		for _, name := range s.required {
			if _, ok := x[name]; !ok {
				return where("missing " + name)
			}
		}
		for _, name := range slices.Sorted(func(yield func(string) bool) {
			for k := range x {
				if !yield(k) {
					return
				}
			}
		}) {
			if p, ok := s.properties[name]; ok {
				if err := p.check(x[name], at+"/"+name); err != nil {
					return err
				}
			} else if s.closed {
				return where("unexpected " + name)
			} else if s.additional != nil {
				if err := s.additional.check(x[name], at+"/"+name); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// equal compares JSON values, numbers by their value.
func equal(a, b any) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		fa, okA := number(x)
		fb, okB := number(y)
		return okA && okB && fa == fb
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !equal(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		return ok && slices.EqualFunc(x, y, equal)
	default:
		return a == b
	}
}

// space is what \s matches in a page's pattern: ECMAScript's white space and
// line terminators.
const space = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// Pattern compiles a pattern as a page reads it, with the u flag, in Go's
// syntax: it accepts only what both read the same way.
func Pattern(src string) (*regexp.Regexp, error) {
	var b strings.Builder
	r := []rune(src)
	atom := false // whether a quantifier may follow
	bad := func(why string) (*regexp.Regexp, error) { return nil, errors.New(why) }
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch c {
		case '\\':
			if i+1 == len(r) {
				return bad("a pattern can't end in \\")
			}
			i++
			e, n, ok := escape(r, i, false)
			if !ok {
				return bad("unsupported escape \\" + string(r[i]))
			}
			b.WriteString(e)
			i += n
			atom = r[i-n] != 'b' && r[i-n] != 'B'
		case '.':
			b.WriteString(`[^\n\r\x{2028}\x{2029}]`)
			atom = true
		case '(':
			if i+1 < len(r) && r[i+1] == '?' {
				if i+2 < len(r) && r[i+2] == ':' {
					b.WriteString("(?:")
					i += 2
				} else {
					return bad("only (?: groups")
				}
			} else {
				b.WriteByte('(')
			}
			atom = false
		case ')':
			b.WriteByte(')')
			atom = true
		case '[':
			end, class, ok := charClass(r, i)
			if !ok {
				return bad("unsupported character class")
			}
			b.WriteString(class)
			i = end
			atom = true
		case '*', '+', '?':
			if !atom {
				return bad("nothing to repeat")
			}
			b.WriteRune(c)
			if i+1 < len(r) && r[i+1] == '?' {
				b.WriteByte('?')
				i++
			}
			atom = false
		case '{':
			end, ok := quantifier(r, i)
			if !atom || !ok {
				return bad("{ must be a repeat count after something")
			}
			b.WriteString(string(r[i : end+1]))
			i = end
			if i+1 < len(r) && r[i+1] == '?' {
				b.WriteByte('?')
				i++
			}
			atom = false
		case '}', ']':
			return bad("unmatched " + string(c))
		case '^', '$', '|':
			b.WriteRune(c)
			atom = false
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
			atom = true
		}
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return bad("invalid pattern")
	}
	return re, nil
}

// escape is a backslash escape at r[i], in Go's syntax, and how many more
// runes it took.
func escape(r []rune, i int, inClass bool) (string, int, bool) {
	c := r[i]
	switch c {
	case 'd', 'D', 'w', 'W':
		return `\` + string(c), 0, true
	case 'b', 'B':
		return `\` + string(c), 0, !inClass
	case 's':
		if inClass {
			return space, 0, true
		}
		return "[" + space + "]", 0, true
	case 'S':
		return "[^" + space + "]", 0, !inClass
	case 't', 'n', 'r', 'f', 'v':
		return `\` + string(c), 0, true
	case 'u':
		// A page joins two surrogate escapes into one character; Go can't.
		if i+4 < len(r) && hex(r[i+1:i+5]) {
			if n, _ := strconv.ParseUint(string(r[i+1:i+5]), 16, 32); n < 0xd800 || n > 0xdfff {
				return `\x{` + string(r[i+1:i+5]) + `}`, 4, true
			}
		}
		return "", 0, false
	case 'x':
		if i+2 < len(r) && hex(r[i+1:i+3]) {
			return `\x{` + string(r[i+1:i+3]) + `}`, 2, true
		}
		return "", 0, false
	case '-':
		return `\-`, 0, inClass
	}
	if strings.ContainsRune(`^$\.*+?()[]{}|/`, c) {
		return `\` + string(c), 0, true
	}
	return "", 0, false
}

func hex(r []rune) bool {
	for _, c := range r {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// charClass reads [...] starting at r[i]: where it ends and its Go form.
func charClass(r []rune, i int) (int, string, bool) {
	type item struct {
		text        string
		short, dash bool // \d, \w or \s; a plain -
	}
	var items []item
	j := i + 1
	negated := j < len(r) && r[j] == '^'
	if negated {
		j++
	}
	for ; j < len(r) && r[j] != ']'; j++ {
		switch c := r[j]; c {
		case '[':
			return 0, "", false // Go reads [:alpha:] in a class
		case '\\':
			if j+1 == len(r) {
				return 0, "", false
			}
			e, n, ok := escape(r, j+1, true)
			if !ok {
				return 0, "", false
			}
			items = append(items, item{text: e, short: strings.ContainsRune("dDwWs", r[j+1])})
			j += 1 + n
		case '-':
			items = append(items, item{text: "-", dash: true})
		default:
			items = append(items, item{text: regexp.QuoteMeta(string(c))})
		}
	}
	if j == len(r) || len(items) == 0 { // [] and [^] mean other things to a page
		return 0, "", false
	}
	var b strings.Builder
	b.WriteByte('[')
	if negated {
		b.WriteByte('^')
	}
	for k, it := range items {
		// A page refuses a range with \d, \w or \s at an end, and a range of a dash.
		if it.dash && k > 0 && k < len(items)-1 {
			if a, z := items[k-1], items[k+1]; a.short || z.short || a.dash || z.dash {
				return 0, "", false
			}
		}
		b.WriteString(it.text)
	}
	b.WriteByte(']')
	return j, b.String(), true
}

// quantifier reads {n}, {n,} or {n,m} starting at r[i], with counts up to
// 1000: where it ends.
func quantifier(r []rune, i int) (int, bool) {
	end := slices.Index(r[i:], '}')
	if end < 0 {
		return 0, false
	}
	body := string(r[i+1 : i+end])
	lo, hi, comma := strings.Cut(body, ",")
	count := func(s string) (int, bool) {
		n, err := strconv.Atoi(s)
		return n, err == nil && n >= 0 && n <= 1000 && s == strconv.Itoa(n)
	}
	a, ok := count(lo)
	if !ok {
		return 0, false
	}
	if comma && hi != "" {
		b, ok := count(hi)
		if !ok || b < a {
			return 0, false
		}
	}
	return i + end, true
}
