package main

// The text a node hands the plugin, made plain: it comes from pipelines,
// often from agents, and goes to people. No HTML or markdown is
// interpreted on any channel (Telegram without parse_mode, ntfy without
// markdown, email text/plain); here the control characters and the
// characters that reorder text (bidi overrides, which can make a line read
// as another) go, and the lengths are cut. The lengths are JavaScript's
// (UTF-16 units), as Telegram counts.

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// isJSSpace is \s in JavaScript: its whitespace and line terminators.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// jsTrim is String.prototype.trim.
func jsTrim(s string) string { return strings.TrimFunc(s, isJSSpace) }

// jsTrimEnd is String.prototype.trimEnd.
func jsTrimEnd(s string) string { return strings.TrimRightFunc(s, isJSSpace) }

// isControl: the control characters but tab and line feed; C1 too.
func isControl(r rune) bool {
	return (r <= 0x08) || (r >= 0x0b && r <= 0x1f) || (r >= 0x7f && r <= 0x9f)
}

// isReorder: the bidi marks, embeddings, overrides and isolates; the line
// and paragraph separators, the BOM.
func isReorder(r rune) bool {
	return r == 0x200e || r == 0x200f || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x2028 || r == 0x2029 || r == 0xfeff
}

var (
	spacesBeforeNewline = regexp.MustCompile(`[ \t]+\n`)
	manyNewlines        = regexp.MustCompile(`\n{3,}`)
)

// clean makes text plain: one line (a title) or several.
func clean(s string, multiline bool) string {
	t := norm.NFC.String(strings.ToValidUTF8(s, "\uFFFD"))
	t = strings.ReplaceAll(t, "\r\n", "\n")
	t = strings.ReplaceAll(t, "\r", "\n")
	t = strings.Map(func(r rune) rune {
		if isReorder(r) || isControl(r) {
			return -1
		}
		return r
	}, t)
	if multiline {
		t = spacesBeforeNewline.ReplaceAllString(t, "\n")
		t = manyNewlines.ReplaceAllString(t, "\n\n")
	} else {
		var b strings.Builder
		space := false
		for _, r := range t {
			if isJSSpace(r) {
				if !space {
					b.WriteByte(' ')
				}
				space = true
				continue
			}
			space = false
			b.WriteRune(r)
		}
		t = b.String()
	}
	return jsTrim(t)
}

const ellipsis = "…"

// capUnits cuts s to at most n UTF-16 units (Telegram's and JavaScript's
// count), never inside a pair, with an ellipsis when cut.
func capUnits(s string, n int) string {
	if units(s) <= n {
		return s
	}
	end := n - 1
	if end < 0 {
		end = 0
	}
	return jsTrimEnd(sliceUnits(s, end)) + ellipsis
}

// capBytes cuts s to at most n bytes of UTF-8 (ntfy's count), on a
// character's boundary, with an ellipsis when cut.
func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	room := n - len(ellipsis)
	used := 0
	end := 0
	for i, r := range s {
		w := utf8.RuneLen(r)
		if w < 0 {
			w = 3
		}
		if used+w > room {
			break
		}
		used += w
		end = i + w
	}
	return jsTrimEnd(s[:end]) + ellipsis
}

// topicName is the name of a room's topic, as `#room/topic` names it and a
// Telegram topic is called: plain, on one line, 1 to 128 characters,
// without / or #. It gives the name, or why it is not one.
func topicName(s string) (string, string) {
	t := clean(s, false)
	if t == "" {
		return "", "an empty topic"
	}
	if strings.ContainsAny(t, "/#") {
		return "", "a topic's name holds no / or #"
	}
	if runeCount(t) > 128 {
		return "", "a topic's name is at most 128 characters"
	}
	return t, ""
}

var fillField = regexp.MustCompile(`\{([a-z_]+)\}`)

// fill puts the values in a text of the preset: {person}, {choice}…
func fill(template string, values map[string]string) string {
	return fillField.ReplaceAllStringFunc(template, func(m string) string {
		if v, ok := values[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// linkError says why a link a node gives is refused, or "": http(s) only,
// with no credentials in it, at most 2048 characters.
func linkError(v string) string {
	if units(v) > 2048 {
		return "a link is at most 2048 characters"
	}
	u, err := parseURL(v, nil)
	if err != nil {
		return jsString(sliceUnits(v, 100)) + " is not an address"
	}
	if u.scheme != "http" && u.scheme != "https" {
		return u.protocol() + " is not http(s)"
	}
	if u.username != "" || u.password != "" {
		return "a link holds no credentials"
	}
	for _, r := range v {
		if r <= 0x20 || r == 0x7f {
			return "a link holds no spaces or control characters"
		}
	}
	return ""
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

// escapeHTML for the reply page.
func escapeHTML(s string) string { return htmlEscaper.Replace(s) }
