package main

// Values as the plugin reads and writes them: a preset (YAML), a node's
// settings (JSON), the manifest and the outputs (JSON). They keep the order
// of their keys, so the manifest, the schemas and the outputs come out key
// by key as they were written, and they follow JSON's numbers (float64).
// A value is nil, bool, float64, string, []any or *Obj.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Obj is an object that keeps the order its keys came in. Its keys go out
// as a JavaScript object's do: those that are array indexes first, in
// their numeric order, then the others in the order they came.
type Obj struct {
	keys []string
	m    map[string]any
}

// NewObj makes an object of key, value pairs.
func NewObj(kv ...any) *Obj {
	o := &Obj{m: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Set puts a value; a key already there keeps its place.
func (o *Obj) Set(k string, v any) *Obj {
	if o.m == nil {
		o.m = map[string]any{}
	}
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
	return o
}

// Get gives a key's value, and whether it is there.
func (o *Obj) Get(k string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.m[k]
	return v, ok
}

// Has says whether a key is there.
func (o *Obj) Has(k string) bool {
	_, ok := o.Get(k)
	return ok
}

// Delete takes a key out.
func (o *Obj) Delete(k string) {
	if _, ok := o.m[k]; !ok {
		return
	}
	delete(o.m, k)
	for i, x := range o.keys {
		if x == k {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			break
		}
	}
}

// Len is the number of keys.
func (o *Obj) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys are the keys in the order JavaScript gives them.
func (o *Obj) Keys() []string {
	if o == nil {
		return nil
	}
	var idx, rest []string
	for _, k := range o.keys {
		if isArrayIndex(k) {
			idx = append(idx, k)
		} else {
			rest = append(rest, k)
		}
	}
	if len(idx) == 0 {
		return append([]string(nil), o.keys...)
	}
	sort.Slice(idx, func(i, j int) bool {
		a, _ := strconv.ParseUint(idx[i], 10, 64)
		b, _ := strconv.ParseUint(idx[j], 10, 64)
		return a < b
	})
	return append(idx, rest...)
}

// Clone copies an object, deeply.
func (o *Obj) Clone() *Obj {
	return cloneValue(o).(*Obj)
}

// MarshalJSON writes the object as JSON.stringify would.
func (o *Obj) MarshalJSON() ([]byte, error) {
	return []byte(jsJSON(o)), nil
}

func isArrayIndex(k string) bool {
	if k == "" || len(k) > 10 || (len(k) > 1 && k[0] == '0') {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 4294967295
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case *Obj:
		if x == nil {
			return x
		}
		c := &Obj{keys: append([]string(nil), x.keys...), m: make(map[string]any, len(x.m))}
		for k, e := range x.m {
			c.m[k] = cloneValue(e)
		}
		return c
	case []any:
		c := make([]any, len(x))
		for i, e := range x {
			c[i] = cloneValue(e)
		}
		return c
	default:
		return v
	}
}

// --- numbers and strings as JavaScript writes them ---

// jsNumber is String(n) in JavaScript.
func jsNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	a := math.Abs(f)
	if a >= 1e-6 && a < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	// Go writes e-07 and e+21; JavaScript e-7 and e+21.
	i := strings.IndexByte(s, 'e')
	mant, exp := s[:i], s[i+1:]
	sign := exp[0]
	exp = strings.TrimLeft(exp[1:], "0")
	return mant + "e" + string(sign) + exp
}

// jsString is JSON.stringify of a string: quotes, backslashes and control
// characters escaped, everything else as it is.
func jsString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// jsJSON is JSON.stringify of a value. It takes the plugin's values, and
// Go's scalars, slices of strings and json.Marshaler besides.
func jsJSON(v any) string {
	var b strings.Builder
	writeJS(&b, v)
	return b.String()
}

func writeJS(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(jsNumber(x))
		}
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case string:
		b.WriteString(jsString(x))
	case *string:
		if x == nil {
			b.WriteString("null")
		} else {
			b.WriteString(jsString(*x))
		}
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJS(b, e)
		}
		b.WriteByte(']')
	case []string:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(jsString(e))
		}
		b.WriteByte(']')
	case *Obj:
		if x == nil {
			b.WriteString("null")
			return
		}
		b.WriteByte('{')
		for i, k := range x.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(jsString(k))
			b.WriteByte(':')
			writeJS(b, x.m[k])
		}
		b.WriteByte('}')
	case interface{ toJS() any }:
		writeJS(b, x.toJS())
	case json.RawMessage:
		b.Write(x)
	default:
		raw, err := json.Marshal(x)
		if err != nil {
			b.WriteString("null")
			return
		}
		val, err := parseJSON(raw)
		if err != nil {
			b.Write(raw)
			return
		}
		writeJS(b, val)
	}
}

// --- reading JSON and YAML into values ---

// parseJSON reads JSON into values, the keys in their order, a key twice
// its last value at its first place (as JSON.parse).
func parseJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := readJSON(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("unexpected data after the JSON value")
		}
		return nil, err
	}
	return v, nil
}

func readJSON(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch x := t.(type) {
	case json.Delim:
		switch x {
		case '{':
			o := NewObj()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				v, err := readJSON(dec)
				if err != nil {
					return nil, err
				}
				o.Set(k, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			a := []any{}
			for dec.More() {
				v, err := readJSON(dec)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return a, nil
		}
		return nil, fmt.Errorf("unexpected %v", x)
	case json.Number:
		f, err := strconv.ParseFloat(string(x), 64)
		if err != nil && !math.IsInf(f, 0) {
			return nil, err
		}
		return f, nil
	default:
		return x, nil
	}
}

// fromGo turns what encoding/json decoded (maps, float64) into values.
// A map's keys come sorted: their order is lost already.
func fromGo(v any) any {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := NewObj()
		for _, k := range keys {
			o.Set(k, fromGo(x[k]))
		}
		return o
	case []any:
		a := make([]any, len(x))
		for i, e := range x {
			a[i] = fromGo(e)
		}
		return a
	case json.Number:
		f, _ := strconv.ParseFloat(string(x), 64)
		return f
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return v
	}
}

var (
	yamlNull  = regexp.MustCompile(`^(?:~|[Nn]ull|NULL)?$`)
	yamlTrue  = regexp.MustCompile(`^(?:[Tt]rue|TRUE)$`)
	yamlFalse = regexp.MustCompile(`^(?:[Ff]alse|FALSE)$`)
	yamlOct   = regexp.MustCompile(`^0o[0-7]+$`)
	yamlInt   = regexp.MustCompile(`^[-+]?[0-9]+$`)
	yamlHex   = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	yamlFloat = regexp.MustCompile(`^[-+]?(?:\.[0-9]+|[0-9]+(?:\.[0-9]*)?)(?:[eE][-+]?[0-9]+)?$`)
	yamlInf   = regexp.MustCompile(`^[-+]?\.(?:inf|Inf|INF)$`)
	yamlNaN   = regexp.MustCompile(`^\.(?:nan|NaN|NAN)$`)
)

// parseYAML reads YAML as the yaml package of JavaScript does by default:
// YAML 1.2, its core schema (no yes/no, no octal 0755, no timestamps, no
// merge keys), every key a string.
func parseYAML(text string) (any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, nil
	}
	if k := yamlDuplicate(doc.Content[0], 0); k != nil {
		return nil, errors.New(yamlError(text, "Map keys must be unique", k.Line, k.Column))
	}
	return yamlValue(doc.Content[0], 0)
}

// yamlDuplicate is the first key that repeats one before it in its map,
// in the order the YAML is read: the yaml package of JavaScript refuses
// it (its uniqueKeys), where Go's would take the last one. Keys are the
// same when their values are (1 and 1.0, ~ and null; not 1 and '1'); an
// alias is never the same as another key.
func yamlDuplicate(n *yaml.Node, depth int) *yaml.Node {
	if depth > 200 {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind == yaml.ScalarNode {
				v := yamlScalar(k)
				for j := 0; j < i; j += 2 {
					if p := n.Content[j]; p.Kind == yaml.ScalarNode && sameKey(yamlScalar(p), v) {
						return k
					}
				}
			}
			if d := yamlDuplicate(n.Content[i+1], depth+1); d != nil {
				return d
			}
		}
	case yaml.SequenceNode, yaml.DocumentNode:
		for _, c := range n.Content {
			if d := yamlDuplicate(c, depth+1); d != nil {
				return d
			}
		}
	}
	return nil
}

// sameKey is JavaScript's === of two scalars' values.
func sameKey(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	}
	return false
}

// yamlError is an error of the yaml package of JavaScript, as it words
// one: where, then the line (the one before too when the place is at its
// start, past its spaces) and a caret under the place, lines cut at 80.
func yamlError(src, msg string, line, col int) string {
	var starts []int
	starts = append(starts, 0)
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	lineOf := func(l int) string {
		if l-1 >= len(starts) {
			return ""
		}
		end := len(src)
		if l < len(starts) {
			end = starts[l]
		}
		return src[starts[l-1]:end]
	}
	text := lineOf(line)
	// The column, as JavaScript counts: UTF-16 units.
	runes := []rune(text)
	if col-1 > len(runes) {
		col = len(runes) + 1
	}
	ci := units(string(runes[:col-1]))
	col = ci + 1
	msg += " at line " + itoa(line) + ", column " + itoa(col)
	str := strings.TrimRight(text, "\r\n")
	if ci >= 60 && units(str) > 80 {
		trim := min(ci-39, units(str)-79)
		str = "\u2026" + dropUnits(str, trim)
		ci -= trim - 1
	}
	if units(str) > 80 {
		str = sliceUnits(str, 79) + "\u2026"
	}
	if line > 1 && regexp.MustCompile(`^ *$`).MatchString(sliceUnits(str, ci)) {
		prev := lineOf(line - 1)
		if units(prev) > 80 {
			prev = sliceUnits(prev, 79) + "\u2026\n"
		}
		str = prev + str
	}
	if strings.Trim(str, " ") != "" {
		msg += ":\n\n" + str + "\n" + strings.Repeat(" ", ci) + "^\n"
	}
	return msg
}

func yamlValue(n *yaml.Node, depth int) (any, error) {
	if depth > 200 {
		return nil, fmt.Errorf("the YAML is nested too deep")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return yamlValue(n.Content[0], depth+1)
	case yaml.AliasNode:
		return yamlValue(n.Alias, depth+1)
	case yaml.MappingNode:
		o := NewObj()
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, err := yamlValue(n.Content[i], depth+1)
			if err != nil {
				return nil, err
			}
			v, err := yamlValue(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			o.Set(jsKey(k), v)
		}
		return o, nil
	case yaml.SequenceNode:
		a := []any{}
		for _, c := range n.Content {
			v, err := yamlValue(c, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		return a, nil
	case yaml.ScalarNode:
		return yamlScalar(n), nil
	}
	return nil, nil
}

func yamlScalar(n *yaml.Node) any {
	s := n.Value
	explicit := n.Style&yaml.TaggedStyle != 0
	if explicit {
		switch n.Tag {
		case "!!str", "tag:yaml.org,2002:str":
			return s
		case "!!binary", "tag:yaml.org,2002:binary":
			return s
		}
	} else if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return s
	}
	switch {
	case yamlNull.MatchString(s):
		return nil
	case yamlTrue.MatchString(s):
		return true
	case yamlFalse.MatchString(s):
		return false
	case yamlOct.MatchString(s):
		v, _ := strconv.ParseUint(s[2:], 8, 64)
		return float64(v)
	case yamlInt.MatchString(s):
		f, _ := strconv.ParseFloat(s, 64)
		return f
	case yamlHex.MatchString(s):
		v, err := strconv.ParseUint(s[2:], 16, 64)
		if err != nil {
			f, _ := strconv.ParseFloat("0x"+s[2:]+"p0", 64)
			return f
		}
		return float64(v)
	case yamlFloat.MatchString(s):
		f, _ := strconv.ParseFloat(s, 64)
		return f
	case yamlInf.MatchString(s):
		if strings.HasPrefix(s, "-") {
			return math.Inf(-1)
		}
		return math.Inf(1)
	case yamlNaN.MatchString(s):
		return math.NaN()
	}
	return s
}

// jsKey is a map's key as a JavaScript object has it: a string.
func jsKey(k any) string {
	switch x := k.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return jsNumber(x)
	default:
		return jsJSON(x)
	}
}

// --- lengths and cuts in UTF-16 units, as JavaScript counts ---

// units is a string's length in UTF-16 units.
func units(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// sliceUnits is s.slice(0, n) in JavaScript, never inside a pair.
// dropUnits is s without its first n UTF-16 units.
func dropUnits(s string, n int) string {
	return s[len(sliceUnits(s, n)):]
}

func sliceUnits(s string, n int) string {
	if n <= 0 {
		return ""
	}
	used := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if used+w > n {
			return s[:i]
		}
		used += w
	}
	return s
}

// runeCount counts code points ([...s].length).
func runeCount(s string) int {
	return utf8.RuneCountInString(s)
}
