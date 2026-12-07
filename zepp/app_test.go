package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testSite writes a build of the page and the licenses the image keeps.
func testSite(t *testing.T) (site, licenses string) {
	t.Helper()
	site, licenses = t.TempDir(), t.TempDir()
	files := map[string]string{
		filepath.Join(site, "index.html"):                      `<!doctype html><html><head><script type="module" src="./assets/index-abcdefgh.js"></script></head><body><main id="app"></main></body></html>`,
		filepath.Join(site, "assets", "index-abcdefgh.js"):     "console.log(1)",
		filepath.Join(licenses, "ZeppBridge-LICENSE.txt"):      "MIT License, ZeppBridge contributors",
		filepath.Join(licenses, "ZeppBridge-NOTICE.txt"):       "zepp-fit-extractor, Apache-2.0",
		filepath.Join(licenses, "Apache-2.0.txt"):              "Apache License 2.0",
		filepath.Join(licenses, "THIRD_PARTY_NOTICES.md"):      "# Third-party notices",
		filepath.Join(licenses, "go-modules", "INDEX"):         "go go1.27.0 LICENSE\ngithub.com/mark3labs/mcp-go v1.6.0 LICENSE\n",
		filepath.Join(licenses, "go-modules", "go", "LICENSE"): "Go",
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return site, licenses
}

func appEnv(t *testing.T) map[string]string {
	t.Helper()
	env := testEnv(t)
	site, licenses := testSite(t)
	env["ZEPP_SITE_DIR"] = site
	env["ZEPP_LICENSES_DIR"] = licenses
	env["ZEPP_PUBLIC_URL"] = "https://zepp.example.com/"
	env["ZEPP_ALT_URLS"] = "http://127.0.0.1:8101"
	env["ZEPP_FRAME_ANCESTORS"] = "https://vault.example.com, http://127.0.0.1:8084/"
	return env
}

func TestApp(t *testing.T) {
	// Without a public address there is no app, and no page.
	p := testPlugin(t, testEnv(t))
	if _, raw := readManifest(t, p); strings.Contains(raw, `"apps"`) {
		t.Errorf("an app without ZEPP_PUBLIC_URL: %s", raw)
	}
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/app/", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("/app/ without the app: %d", w.Code)
	}

	p = testPlugin(t, appEnv(t))
	_, raw := readManifest(t, p)
	for _, want := range []string{`"apps":[{`, `"note_type":"zepp"`, `"bridge":"tools/1"`, `"url":"https://zepp.example.com/app/"`,
		`"alt_urls":["http://127.0.0.1:8101/app/"]`, `"title":"Orologio"`, `"engine":"ZeppBridge 3.2.1"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("manifest without %s: %s", want, raw)
		}
	}
	h := p.Handler()
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	w = get("/app/")
	csp := w.Header().Get("Content-Security-Policy")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="app"`) ||
		csp != PageCSP([]string{"https://vault.example.com", "http://127.0.0.1:8084"}) || !strings.Contains(csp, "connect-src 'none'") {
		t.Errorf("/app/: %d %q %s", w.Code, csp, w.Body)
	}
	if w.Header().Get("X-Frame-Options") != "" {
		t.Errorf("/app/: X-Frame-Options %q, the CSP says who frames it", w.Header().Get("X-Frame-Options"))
	}
	if w := get("/app/assets/index-abcdefgh.js"); w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("an asset: %d %v", w.Code, w.Header())
	}
	w = get("/app/about")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ZeppBridge</a> 3.2.1") || !strings.Contains(w.Body.String(), "mcp-go") ||
		!strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors https://vault.example.com http://127.0.0.1:8084") {
		t.Errorf("/app/about: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w := get("/app/.secret"); w.Code != http.StatusNotFound {
		t.Errorf("a dotfile: %d", w.Code)
	}
	if w := get("/health"); w.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("/health: X-Frame-Options %q", w.Header().Get("X-Frame-Options"))
	}

	// A build with inline script is refused at start.
	env := appEnv(t)
	_ = os.WriteFile(filepath.Join(env["ZEPP_SITE_DIR"], "index.html"), []byte(`<html><script>alert(1)</script></html>`), 0o644)
	bad := NewPlugin(load(t, env), p.log)
	t.Cleanup(bad.Close)
	if err := bad.Init(t.Context()); err == nil || !strings.Contains(err.Error(), "inline script") {
		t.Errorf("inline script: %v", err)
	}
}
