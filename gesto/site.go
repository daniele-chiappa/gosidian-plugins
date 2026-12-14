package main

import (
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
)

// Site serves gesto's web package (the image's /usr/share/gesto/web):
// app/ (the viewer, and app/about its references, which gosidian's window
// shows), loader.js, pkg/ (the wasm), assets/ (bodies, muscle map),
// examples/, licenses/ (the texts of the crates in the wasm, as plain
// text). Each file in the precompressed copy the browser accepts (.br,
// then .gz), all with the page's CSP.
type Site struct {
	root *os.Root
	csp  string
}

// PageCSP is the viewer's policy: its own files only, WebAssembly allowed
// to compile, and the frames around it gosidian's origins, or none.
func PageCSP(ancestors []string) string {
	fa := "'none'"
	if len(ancestors) > 0 {
		fa = strings.Join(ancestors, " ")
	}
	return "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data: blob:" +
		"; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors " + fa
}

// OpenSite opens the package at dir.
func OpenSite(dir string, ancestors []string) (*Site, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("the web package: %w", err)
	}
	if _, err := root.Stat("app/index.html"); err != nil {
		root.Close()
		return nil, fmt.Errorf("the web package has no app/index.html: %w", err)
	}
	return &Site{root: root, csp: PageCSP(ancestors)}, nil
}

// ServeHTTP serves a file of the package; / goes to the viewer, a folder
// to its index.html.
func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/" || r.URL.Path == "/app" {
		http.Redirect(w, r, "/app/", http.StatusFound)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if strings.HasSuffix(r.URL.Path, "/") {
		name = path.Join(name, "index.html")
	} else if name == "app/about" {
		name = "app/about.html"
	}
	if !servable(name) {
		http.NotFound(w, r)
		return
	}
	info, err := s.root.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", s.csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Type", contentType(name))
	h.Set("Vary", "Accept-Encoding")
	h.Set("Cache-Control", "no-cache")
	served := name
	for _, enc := range []struct{ name, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
		if !accepts(r.Header.Get("Accept-Encoding"), enc.name) {
			continue
		}
		if i, err := s.root.Stat(name + enc.ext); err == nil && i.Mode().IsRegular() {
			served, info = name+enc.ext, i
			h.Set("Content-Encoding", enc.name)
			break
		}
	}
	f, err := s.root.Open(served)
	if err != nil {
		http.Error(w, "the file does not open", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// servable says whether a path may be asked for: no dotfile, and no
// precompressed copy, which goes by Accept-Encoding only.
func servable(name string) bool {
	if !fs.ValidPath(name) || strings.HasSuffix(name, ".br") || strings.HasSuffix(name, ".gz") {
		return false
	}
	for _, seg := range strings.Split(name, "/") {
		if strings.HasPrefix(seg, ".") {
			return false
		}
	}
	return true
}

func contentType(name string) string {
	if strings.HasPrefix(name, "licenses/") {
		return "text/plain; charset=utf-8"
	}
	switch path.Ext(name) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json"
	case ".wasm":
		return "application/wasm"
	case ".glb":
		return "model/gltf-binary"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".png":
		return "image/png"
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// accepts says whether an Accept-Encoding takes enc: named, or by *,
// with a q above 0.
func accepts(header, enc string) bool {
	star := false
	for _, part := range strings.Split(header, ",") {
		token, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		token = strings.ToLower(strings.TrimSpace(token))
		ok := !zeroQ(params)
		switch token {
		case enc:
			return ok
		case "*":
			star = ok
		}
	}
	return star
}

func zeroQ(params string) bool {
	for _, p := range strings.Split(params, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		if strings.EqualFold(strings.TrimSpace(k), "q") {
			q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			return err == nil && q == 0
		}
	}
	return false
}
