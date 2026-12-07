package main

// The image of a node (with.image): one file of the project, which gosidian
// hands by reference, {name, mime, size, sha256, url}, the url a ticket of
// gosidian's (/api/v1/run-files/<ticket>), valid while the step may run.
// The plugin fetches it from gosidian only: the ticket's path at the
// preset's gosidian_api, whatever origin of gosidian's the url names, never
// another host; within limits.image; and checks the size and the SHA-256
// gosidian gave. It takes the file only when its first bytes say PNG,
// JPEG, WebP or GIF: the name and the MIME type gosidian gives say nothing
// of what a file is.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// ImageMeta is what the plugin keeps of an image: on the volume, for a
// held question, its bytes too (store.go).
type ImageMeta struct {
	Name   string `json:"name"`
	MIME   string `json:"mime"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Image is an image with its bytes.
type Image struct {
	ImageMeta
	Data []byte
}

const imageTimeout = 60 * time.Second

var (
	ticketPath = regexp.MustCompile(`/api/v1/run-files/([A-Za-z0-9_-]{1,200})$`)
	imageExt   = map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp", "image/gif": "gif"}
)

// sniff says what an image is by its first bytes, or "".
func sniff(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	case bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	}
	return ""
}

var (
	nameDir   = regexp.MustCompile(`^[^\n\r\x{2028}\x{2029}]*[\\/]`)
	nameExt   = regexp.MustCompile(`\.[A-Za-z0-9]{1,5}$`)
	nameOther = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	nameEnds  = regexp.MustCompile(`^[.-]+|[.-]+$`)
)

// safeName is the name an image goes with (a file on Telegram, an
// attachment on ntfy and email): the name gosidian gave, plain ASCII, its
// extension the one its bytes say.
func safeName(name, mime string) string {
	base := nameDir.ReplaceAllString(name, "")
	base = nameExt.ReplaceAllString(base, "")
	base = norm.NFKD.String(base)
	base = nameOther.ReplaceAllString(base, "-")
	base = nameEnds.ReplaceAllString(base, "")
	if len(base) > 80 {
		base = base[:80]
	}
	if base == "" {
		base = "image"
	}
	return base + "." + imageExt[mime]
}

// jsToString is String(v).
func jsToString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return jsNumber(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = jsToString(e)
			}
		}
		return strings.Join(parts, ",")
	case *Obj:
		return "[object Object]"
	}
	return ""
}

// refOf reads the image setting: one reference, or a list of one.
func refOf(v any) (*Obj, error) {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	if len(list) != 1 {
		return nil, nodeErrorf("with.image: one image, not %d files", len(list))
	}
	f, ok := list[0].(*Obj)
	if !ok || f == nil {
		return nil, nodeErrorf("with.image is not a file gosidian handed by reference (a plugin with file_refs gets {name, size, sha256, url})")
	}
	if _, ok := getStr(f, "url"); !ok {
		return nil, nodeErrorf("with.image is not a file gosidian handed by reference (a plugin with file_refs gets {name, size, sha256, url})")
	}
	return f, nil
}

// gosidianOrigins are the origins of the preset's gosidian_url and
// gosidian_api.
func gosidianOrigins(p *Preset) []string {
	var out []string
	for _, x := range []string{p.GosidianURL, p.GosidianAPI} {
		if x == "" {
			continue
		}
		if u, err := parseURL(x, nil); err == nil {
			out = append(out, u.origin())
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ticketURL is where the plugin fetches a file gosidian handed: its
// ticket, at gosidian_api. The url must be an address of gosidian's (the
// preset's gosidian_url or gosidian_api) and a ticket's: the plugin fetches
// nothing else.
func ticketURL(p *Preset, v string) (string, error) {
	if p.GosidianAPI == "" {
		return "", nodeErrorf("with.image: the preset names no gosidian_url (nor gosidian_api): the plugin fetches files from gosidian only")
	}
	u, err := parseURL(v, nil)
	if err != nil {
		return "", nodeErrorf("with.image: its url is not an address")
	}
	if !contains(gosidianOrigins(p), u.origin()) || u.username != "" || u.password != "" {
		return "", nodeErrorf("with.image: its url is not an address of gosidian's (the preset's gosidian_url or gosidian_api): the plugin fetches files from gosidian only. Set the plugin's files_url in gosidian to gosidian_api")
	}
	m := ticketPath.FindStringSubmatch(u.pathname())
	if m == nil || u.search() != "" || u.hash() != "" {
		return "", nodeErrorf("with.image: its url is not a file gosidian handed (/api/v1/run-files/<ticket>)")
	}
	return p.GosidianAPI + "/api/v1/run-files/" + m[1], nil
}

// fetchImage fetches a node's image from gosidian, at most limits.image
// bytes, and checks it: the size and the SHA-256 gosidian gave, a PNG,
// JPEG, WebP or GIF by its first bytes.
func fetchImage(ctx context.Context, client *http.Client, p *Preset, v any) (*Image, error) {
	f, err := refOf(v)
	if err != nil {
		return nil, err
	}
	raw, _ := getStr(f, "url")
	addr, err := ticketURL(p, raw)
	if err != nil {
		return nil, err
	}
	nameV, ok := f.Get("name")
	if !ok || nameV == nil {
		nameV = "image"
	}
	shown := jsString(sliceUnits(jsToString(nameV), 100))
	max := p.Limits.Image
	over := "more than " + formatBytes(max) + " (limits.image)"
	size, hasSize := getNum(f, "size")
	if hasSize && size > max {
		return nil, nodeErrorf("with.image %s: %s, %s", shown, formatBytes(size), over)
	}
	ctx, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, nodeErrorf("with.image %s: fetching it from gosidian failed: %s", shown, causeOf(err))
	}
	r, err := client.Do(req)
	if err != nil {
		return nil, nodeErrorf("with.image %s: fetching it from gosidian failed: %s", shown, causeOf(err))
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		note := ""
		if r.StatusCode == http.StatusNotFound {
			note = " (a ticket lasts while the step may run)"
		}
		return nil, nodeErrorf("with.image %s: fetching it from gosidian answered %d%s", shown, r.StatusCode, note)
	}
	limit := int64(math.Min(max, math.MaxInt64-1))
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, nodeErrorf("with.image %s: %s", shown, over)
	}
	if err != nil {
		return nil, nodeErrorf("with.image %s: fetching it from gosidian failed: %s", shown, causeOf(err))
	}
	got := int64(len(data))
	if hasSize && float64(got) != size {
		return nil, nodeErrorf("with.image %s: %d bytes came, gosidian said %s", shown, got, jsNumber(size))
	}
	h := sha256.Sum256(data)
	sum := hex.EncodeToString(h[:])
	if want, ok := getStr(f, "sha256"); ok && want != "" && sum != strings.ToLower(want) {
		return nil, nodeErrorf("with.image %s: what came is not the file gosidian named (its SHA-256 differs)", shown)
	}
	mime := sniff(data)
	if mime == "" {
		return nil, nodeErrorf("with.image %s: not a PNG, JPEG, WebP or GIF image (by its first bytes, whatever its name says)", shown)
	}
	name := ""
	if n, ok := f.Get("name"); ok && n != nil {
		name = jsToString(n)
	}
	return &Image{ImageMeta: ImageMeta{Name: safeName(name, mime), MIME: mime, Size: got, SHA256: sum}, Data: data}, nil
}

// NodeError is an error of a node's call that the call says as it is (a
// setting refused, nothing went); another error is an internal one.
type NodeError struct{ msg string }

func (e *NodeError) Error() string { return e.msg }

func nodeErrorf(format string, a ...any) error {
	if len(a) == 0 {
		return &NodeError{msg: format}
	}
	return &NodeError{msg: sprintf(format, a...)}
}

func isNodeError(err error) bool {
	var ne *NodeError
	return errors.As(err, &ne)
}

func sprintf(format string, a ...any) string {
	var b strings.Builder
	ai := 0
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' || i+1 >= len(format) {
			b.WriteByte(c)
			continue
		}
		i++
		switch format[i] {
		case '%':
			b.WriteByte('%')
		case 's', 'd', 'v':
			if ai < len(a) {
				switch x := a[ai].(type) {
				case string:
					b.WriteString(x)
				case int:
					b.WriteString(strconv.Itoa(x))
				case int64:
					b.WriteString(strconv.FormatInt(x, 10))
				case float64:
					b.WriteString(jsNumber(x))
				case error:
					b.WriteString(x.Error())
				default:
					b.WriteString(jsToString(x))
				}
				ai++
			}
		default:
			b.WriteByte('%')
			b.WriteByte(format[i])
		}
	}
	return b.String()
}
