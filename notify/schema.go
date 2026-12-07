package main

// A JSON Schema validator for the keywords the plugin's schemas use (the
// preset's and the nodes' settings), which says what is wrong in the words
// and the order Ajv 8 does (allErrors, its keywords' order, its messages,
// errorsText): the errors a preset and a node get are those of the plugin
// before it was Go. Keywords: type, enum, anyOf, minimum, maximum,
// minLength, maxLength, pattern, minItems, maxItems, uniqueItems, items,
// required, propertyNames, additionalProperties, properties, default.

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

type schemaError struct {
	path string
	msg  string
}

// validator checks values against a schema; defaults: a property's
// default fills it when it is missing, as Ajv's useDefaults.
type validator struct {
	defaults bool
	errs     []schemaError
}

// validateSchema checks v against s; the errors as errorsText says them,
// dataVar before each path, or "".
func validateSchema(s *Obj, v any, dataVar string, defaults bool) string {
	c := &validator{defaults: defaults}
	if c.check(s, v, "", false) {
		return ""
	}
	parts := make([]string, len(c.errs))
	for i, e := range c.errs {
		parts[i] = dataVar + e.path + " " + e.msg
	}
	return strings.Join(parts, ", ")
}

func (c *validator) fail(path, msg string) {
	c.errs = append(c.errs, schemaError{path, msg})
}

// typeList is a schema's type, as a list.
func typeList(s *Obj) []string {
	t, ok := s.Get("type")
	if !ok {
		return nil
	}
	switch x := t.(type) {
	case string:
		return []string{x}
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// isType is Ajv's check of a JSON type.
func isType(v any, t string) bool {
	switch t {
	case "null":
		return v == nil
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		f, ok := v.(float64)
		return ok && !math.IsInf(f, 0) && !math.IsNaN(f)
	case "integer":
		f, ok := v.(float64)
		return ok && !math.IsInf(f, 0) && !math.IsNaN(f) && f == math.Trunc(f)
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		o, ok := v.(*Obj)
		return ok && o != nil
	}
	return false
}

// The keywords of each group, in the order Ajv applies them: those of any
// type first, then the number's, the string's, the array's, the object's.
var (
	groupAny    = []string{"enum", "anyOf"}
	groupNumber = []string{"maximum", "minimum"}
	groupString = []string{"maxLength", "minLength", "pattern"}
	groupArray  = []string{"maxItems", "minItems", "uniqueItems", "items"}
	groupObject = []string{"required", "propertyNames", "additionalProperties", "properties"}
)

func usesGroup(s *Obj, kws []string) bool {
	for _, k := range kws {
		if s.Has(k) {
			return true
		}
	}
	return false
}

func groupOf(t string) []string {
	switch t {
	case "number":
		return groupNumber
	case "string":
		return groupString
	case "array":
		return groupArray
	case "object":
		return groupObject
	}
	return nil
}

func (c *validator) check(s *Obj, v any, path string, composite bool) bool {
	before := len(c.errs)
	types := typeList(s)
	// The type is checked at once unless the schema has one type and rules
	// of that type: then it is said where those rules go.
	upfront := len(types) > 0 && !(len(types) == 1 && usesGroup(s, groupOf(types[0])))
	if upfront {
		ok := false
		for _, t := range types {
			if isType(v, t) {
				ok = true
				break
			}
		}
		if !ok {
			c.fail(path, "must be "+strings.Join(types, ","))
		}
	}
	if usesGroup(s, groupAny) {
		c.anyKeywords(s, v, path)
	}
	for _, g := range []struct {
		t   string
		kws []string
	}{{"number", groupNumber}, {"string", groupString}, {"array", groupArray}, {"object", groupObject}} {
		if !usesGroup(s, g.kws) {
			continue
		}
		if !isType(v, g.t) {
			if len(types) == 1 && types[0] == g.t && !upfront {
				c.fail(path, "must be "+g.t)
			}
			continue
		}
		switch g.t {
		case "number":
			c.numberKeywords(s, v.(float64), path)
		case "string":
			c.stringKeywords(s, v.(string), path)
		case "array":
			c.arrayKeywords(s, v.([]any), path, composite)
		case "object":
			c.objectKeywords(s, v.(*Obj), path, composite)
		}
	}
	return len(c.errs) == before
}

func (c *validator) anyKeywords(s *Obj, v any, path string) {
	if e, ok := s.Get("enum"); ok {
		found := false
		for _, x := range listOf(e) {
			if deepEqual(x, v) {
				found = true
				break
			}
		}
		if !found {
			c.fail(path, "must be equal to one of the allowed values")
		}
	}
	if a, ok := s.Get("anyOf"); ok {
		before := len(c.errs)
		valid := false
		for _, b := range listOf(a) {
			bs, ok := b.(*Obj)
			if !ok {
				continue
			}
			if c.check(bs, v, path, true) {
				valid = true
				break
			}
		}
		if valid {
			c.errs = c.errs[:before]
		} else {
			c.fail(path, "must match a schema in anyOf")
		}
	}
}

func listOf(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	}
	return nil
}

func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	}
	return 0, false
}

func (c *validator) numberKeywords(s *Obj, f float64, path string) {
	if m, ok := s.Get("maximum"); ok {
		if lim, ok := numberOf(m); ok && !(f <= lim) {
			c.fail(path, "must be <= "+jsNumber(lim))
		}
	}
	if m, ok := s.Get("minimum"); ok {
		if lim, ok := numberOf(m); ok && !(f >= lim) {
			c.fail(path, "must be >= "+jsNumber(lim))
		}
	}
}

func (c *validator) stringKeywords(s *Obj, str string, path string) {
	n := runeCount(str)
	if m, ok := s.Get("maxLength"); ok {
		if lim, ok := numberOf(m); ok && float64(n) > lim {
			c.fail(path, "must NOT have more than "+jsNumber(lim)+" characters")
		}
	}
	if m, ok := s.Get("minLength"); ok {
		if lim, ok := numberOf(m); ok && float64(n) < lim {
			c.fail(path, "must NOT have fewer than "+jsNumber(lim)+" characters")
		}
	}
	if p, ok := s.Get("pattern"); ok {
		src, _ := p.(string)
		if !matchPattern(src, str) {
			c.fail(path, `must match pattern "`+src+`"`)
		}
	}
}

func (c *validator) arrayKeywords(s *Obj, a []any, path string, composite bool) {
	if m, ok := s.Get("maxItems"); ok {
		if lim, ok := numberOf(m); ok && float64(len(a)) > lim {
			c.fail(path, "must NOT have more than "+jsNumber(lim)+" items")
		}
	}
	if m, ok := s.Get("minItems"); ok {
		if lim, ok := numberOf(m); ok && float64(len(a)) < lim {
			c.fail(path, "must NOT have fewer than "+jsNumber(lim)+" items")
		}
	}
	if u, ok := s.Get("uniqueItems"); ok && u == true && len(a) > 1 {
		if i, j, dup := duplicates(s, a); dup {
			c.fail(path, "must NOT have duplicate items (items ## "+strconv.Itoa(j)+" and "+strconv.Itoa(i)+" are identical)")
		}
	}
	if it, ok := s.Get("items"); ok {
		if is, ok := it.(*Obj); ok {
			for i, e := range a {
				c.check(is, e, path+"/"+strconv.Itoa(i), composite)
			}
		}
	}
}

// duplicates finds two equal items as Ajv does: from the end, with the
// items' types known and scalar by a table of the values seen, else each
// against those before it.
func duplicates(s *Obj, a []any) (i, j int, dup bool) {
	var itemTypes []string
	if it, ok := s.Get("items"); ok {
		if is, ok := it.(*Obj); ok {
			itemTypes = typeList(is)
		}
	}
	scalar := len(itemTypes) > 0
	for _, t := range itemTypes {
		if t == "object" || t == "array" {
			scalar = false
		}
	}
	if scalar {
		seen := map[string]int{}
		for i := len(a) - 1; i >= 0; i-- {
			item := a[i]
			ok := false
			for _, t := range itemTypes {
				if isType(item, t) {
					ok = true
				}
			}
			if !ok {
				continue
			}
			key := jsKey(item)
			if _, isStr := item.(string); isStr && len(itemTypes) > 1 {
				key += "_"
			}
			if j, ok := seen[key]; ok {
				return i, j, true
			}
			seen[key] = i
		}
		return 0, 0, false
	}
	for i := len(a) - 1; i > 0; i-- {
		for j := i - 1; j >= 0; j-- {
			if deepEqual(a[i], a[j]) {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

func (c *validator) objectKeywords(s *Obj, o *Obj, path string, composite bool) {
	props, _ := s.Get("properties")
	propsObj, _ := props.(*Obj)
	if c.defaults && !composite && propsObj != nil {
		for _, k := range propsObj.Keys() {
			ps, _ := propsObj.m[k].(*Obj)
			if ps == nil {
				continue
			}
			if d, ok := ps.Get("default"); ok && !o.Has(k) {
				o.Set(k, cloneValue(d))
			}
		}
	}
	if r, ok := s.Get("required"); ok {
		for _, x := range listOf(r) {
			k, _ := x.(string)
			if !o.Has(k) {
				c.fail(path, "must have required property '"+k+"'")
			}
		}
	}
	if pn, ok := s.Get("propertyNames"); ok {
		if ps, ok := pn.(*Obj); ok {
			for _, k := range o.Keys() {
				if !c.check(ps, k, path, true) {
					c.fail(path, "property name must be valid")
				}
			}
		}
	}
	if ap, ok := s.Get("additionalProperties"); ok {
		for _, k := range o.Keys() {
			if propsObj != nil && propsObj.Has(k) {
				continue
			}
			switch x := ap.(type) {
			case bool:
				if !x {
					c.fail(path, "must NOT have additional properties")
				}
			case *Obj:
				c.check(x, o.m[k], path+"/"+pointerEscape(k), composite)
			}
		}
	}
	if propsObj != nil {
		for _, k := range propsObj.Keys() {
			v, ok := o.Get(k)
			if !ok {
				continue
			}
			if ps, ok := propsObj.m[k].(*Obj); ok {
				c.check(ps, v, path+"/"+pointerEscape(k), composite)
			}
		}
	}
}

func pointerEscape(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}

// deepEqual is the equality of two values, as fast-deep-equal's.
func deepEqual(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || (math.IsNaN(x) && math.IsNaN(y)))
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !deepEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case *Obj:
		y, ok := b.(*Obj)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for _, k := range x.keys {
			w, ok := y.Get(k)
			if !ok || !deepEqual(x.m[k], w) {
				return false
			}
		}
		return true
	}
	return false
}

// --- patterns ---

// jsSpace is what \s matches in JavaScript.
const jsSpace = `\t\n\x{0b}\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// goPatterns are the schemas' patterns, as JavaScript reads them (the u
// flag), in Go's syntax: \s is Unicode's spaces, and a repetition past
// Go's 1000 is checked by hand.
var goPatterns = map[string]func(string) bool{
	`^/[^\x00-\x1f]{0,1023}$`: func(s string) bool {
		if !strings.HasPrefix(s, "/") || runeCount(s) > 1024 {
			return false
		}
		for _, r := range s {
			if r < 0x20 {
				return false
			}
		}
		return true
	},
}

var (
	patternMu    sync.Mutex
	patternCache = map[string]*regexp.Regexp{}
)

// matchPattern is RegExp(src, "u").test(s).
func matchPattern(src, s string) bool {
	if f, ok := goPatterns[src]; ok {
		return f(s)
	}
	patternMu.Lock()
	re, ok := patternCache[src]
	if !ok {
		re = regexp.MustCompile(jsToGoPattern(src))
		patternCache[src] = re
	}
	patternMu.Unlock()
	return re.MatchString(s)
}

// jsToGoPattern rewrites \s, in a class or out of it, as JavaScript's
// spaces; the rest of the plugin's patterns read alike in both.
func jsToGoPattern(src string) string {
	var b strings.Builder
	inClass := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if ch == '\\' && i+1 < len(src) {
			next := src[i+1]
			if next == 's' {
				if inClass {
					b.WriteString(jsSpace)
				} else {
					b.WriteString("[" + jsSpace + "]")
				}
				i++
				continue
			}
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			continue
		}
		if ch == '[' && !inClass {
			inClass = true
		} else if ch == ']' && inClass {
			inClass = false
		}
		b.WriteByte(ch)
	}
	return b.String()
}
