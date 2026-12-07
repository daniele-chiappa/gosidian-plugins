package main

// The reply page, on a port of its own: GET /r/<token> shows the question,
// who answers (the token's person) and the choices; only POST /r/<token>
// decides, since mail scanners and link previews open the links they find.
// Every answer is no-store, noindex, no-referrer (the token is in the
// address), and has a strict CSP: no script at all, the one style by its
// hash, forms only to the page itself, no frames. The texts are the
// preset's. Nothing else is served: no index, no listing.

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const pageStyle = "body{font:17px/1.45 system-ui,sans-serif;margin:0;background:#f6f6f4;color:#1d1d1b}" +
	"main{max-width:34rem;margin:0 auto;padding:1.5rem 1rem}h1{font-size:1.3rem;margin:0 0 .75rem}" +
	".text{white-space:pre-wrap;overflow-wrap:anywhere}.who{color:#5c5c58;font-size:.95rem}" +
	"form{display:flex;flex-wrap:wrap;gap:.6rem;margin:1.25rem 0}" +
	"button{flex:1 1 9rem;font:inherit;padding:.8rem 1rem;border-radius:.5rem;border:1px solid #8a8a85;background:#fff;color:inherit}" +
	"button.first{background:#1f5f3f;border-color:#1f5f3f;color:#fff}.status{font-weight:600}" +
	"a{color:#1b4f8a;overflow-wrap:anywhere}" +
	"@media (prefers-color-scheme:dark){body{background:#1b1b1a;color:#ececea}.who{color:#a8a8a3}button{background:#2a2a28;border-color:#6f6f6a}a{color:#8ab8f0}}"

const pageMaxBody = 1024

var pageCSP = func() string {
	h := sha256.Sum256([]byte(pageStyle))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'; img-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"
}()

// pageHeaders are those of every answer of the page's port.
var pageHeaders = [][2]string{
	{"Content-Security-Policy", pageCSP},
	{"Cache-Control", "no-store"},
	{"Pragma", "no-cache"},
	{"Referrer-Policy", "no-referrer"},
	{"X-Content-Type-Options", "nosniff"},
	{"X-Frame-Options", "DENY"},
	{"X-Robots-Tag", "noindex, nofollow, noarchive"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
	{"Cross-Origin-Resource-Policy", "same-origin"},
}

type pageView struct {
	title   string
	q       *Question
	person  string
	status  string
	buttons bool
}

func (e *Env) page(v pageView) string {
	s := e.Preset
	q := v.q
	parts := []string{"<h1>" + escapeHTML(v.title) + "</h1>"}
	if q != nil && q.Text != "" {
		parts = append(parts, `<p class="text">`+escapeHTML(q.Text)+"</p>")
	}
	if q != nil && q.Link != "" {
		parts = append(parts, `<p><a href="`+escapeHTML(q.Link)+`" rel="noreferrer noopener" target="_blank">`+escapeHTML(s.S("open_link"))+"</a></p>")
	}
	if v.person != "" {
		parts = append(parts, `<p class="who">`+escapeHTML(fill(s.S("answering_as"), map[string]string{"person": v.person}))+"</p>")
	}
	if q != nil && v.buttons {
		var b strings.Builder
		b.WriteString(`<form method="post">`)
		for i, c := range q.Choices {
			first := ""
			if i == 0 {
				first = ` class="first"`
			}
			b.WriteString(`<button type="submit" name="choice" value="` + itoa(i) + `"` + first + ">" + escapeHTML(c) + "</button>")
		}
		b.WriteString("</form>")
		parts = append(parts, b.String())
	}
	if v.status != "" {
		parts = append(parts, `<p class="status">`+escapeHTML(v.status)+"</p>")
	}
	return `<!doctype html><html lang="` + escapeHTML(s.S("lang")) + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex, nofollow">` +
		`<meta name="referrer" content="no-referrer"><title>` + escapeHTML(v.title) + `</title><style>` + pageStyle + `</style></head>` +
		`<body><main>` + strings.Join(parts, "") + "</main></body></html>\n"
}

var (
	pagePath   = regexp.MustCompile(`^/r/([^/]+)$`)
	choiceForm = regexp.MustCompile(`^[0-3]$`)
)

// pageHandler is the reply page's port.
func (e *Env) pageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := e.Preset
		send := func(status int, body, typ string, extra ...[2]string) {
			h := w.Header()
			for _, kv := range pageHeaders {
				h.Set(kv[0], kv[1])
			}
			if typ == "" {
				typ = "text/html; charset=utf-8"
			}
			h.Set("Content-Type", typ)
			h.Set("Content-Length", strconv.Itoa(len(body)))
			for _, kv := range extra {
				h.Set(kv[0], kv[1])
			}
			w.WriteHeader(status)
			if r.Method != http.MethodHead {
				_, _ = io.WriteString(w, body)
			}
		}
		get := r.Method == http.MethodGet || r.Method == http.MethodHead
		p := r.RequestURI
		if i := strings.IndexAny(p, "?#"); i >= 0 {
			p = p[:i]
		}
		if p == "/health" && get {
			send(200, `{"status":"ok"}`, "application/json")
			return
		}
		if p == "/robots.txt" && get {
			send(200, "User-agent: *\nDisallow: /\n", "text/plain; charset=utf-8")
			return
		}
		m := pagePath.FindStringSubmatch(p)
		if m == nil {
			send(404, e.page(pageView{title: s.S("not_found")}), "")
			return
		}
		if !get && r.Method != http.MethodPost {
			send(405, e.page(pageView{title: s.S("not_found")}), "", [2]string{"Allow", "GET, HEAD, POST"})
			return
		}
		e.mu.Lock()
		q, person := e.Store.ByToken(m[1])
		if q == nil {
			e.mu.Unlock()
			send(404, e.page(pageView{title: s.S("not_found")}), "")
			return
		}
		if q.Status == "open" && q.Expires <= e.Now() {
			e.closeQuestion(q, "expired")
		}
		title := q.Title
		if title == "" {
			title = s.S("page_title")
		}
		closed := func(status int) {
			body := e.page(pageView{title: title, q: q, status: e.statusText(q)})
			e.mu.Unlock()
			send(status, body, "")
		}
		if q.Status != "open" {
			status := 410
			if q.Status == "decided" {
				status = 200
				if r.Method == http.MethodPost {
					status = 409
				}
			}
			closed(status)
			return
		}
		if r.Method != http.MethodPost {
			body := e.page(pageView{title: title, q: q, person: person, buttons: true})
			e.mu.Unlock()
			send(200, body, "")
			return
		}
		e.mu.Unlock()
		raw, tooBig := readPageBody(r)
		typ := strings.ToLower(jsTrim(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]))
		index := -1
		if !tooBig && typ == "application/x-www-form-urlencoded" {
			for _, kv := range parseFormQuery(raw) {
				if kv[0] == "choice" {
					if choiceForm.MatchString(kv[1]) {
						index, _ = strconv.Atoi(kv[1])
					}
					break
				}
			}
		}
		e.mu.Lock()
		if index < 0 || index >= len(q.Choices) {
			body := e.page(pageView{title: title, q: q, person: person, buttons: true})
			e.mu.Unlock()
			send(400, body, "")
			return
		}
		res := e.decide(q, person, index, "page")
		if !res.ok {
			status := 410
			switch res.status {
			case "decided":
				status = 409
			case "open":
				status = 403
			}
			closed(status)
			return
		}
		body := e.page(pageView{title: title, q: q, status: fill(s.S("recorded"), map[string]string{"choice": res.choice})})
		e.mu.Unlock()
		send(200, body, "")
	})
}

// readPageBody reads a POST's body, at most a kilobyte: past it, tooBig.
func readPageBody(r *http.Request) (string, bool) {
	b, err := io.ReadAll(io.LimitReader(r.Body, pageMaxBody+1))
	if err != nil || len(b) > pageMaxBody {
		return "", true
	}
	return strings.ToValidUTF8(string(b), "\uFFFD"), false
}
