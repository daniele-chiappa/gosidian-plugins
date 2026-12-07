package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// postMCP sends one JSON-RPC body to the handler's /mcp, as gosidian does.
func postMCP(t *testing.T, h http.Handler, session string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestHandler_ABodyPastFourMiBReachesTheTool: mcp-go reads 4 MiB of a
// request by default since 1.5, less than an upsert of chunks with their
// vectors. /mcp reads up to what the limits allow, and refuses past it.
func TestHandler_ABodyPastFourMiBReachesTheTool(t *testing.T) {
	p := &Plugin{cfg: &Config{Store: StoreConfig{Kind: "postgres", URL: "postgres://u@db:5432/x"}, Endpoint: Endpoint{BaseURL: "http://ollama:11434/v1"},
		Models: []Model{{Name: "m", Dims: 1024}},
		Limits: Limits{MaxItems: 40, MaxText: 32 << 10, MaxMeta: 16 << 10, MaxRerank: 20, MaxQueries: 4}},
		env: Env{Name: "vec-pg", Query: QueryRead}, query: &pgQuerier{}}
	bound := p.requestBound()
	if bound <= 6<<20 {
		t.Fatalf("bound %d: the test wants it past 6 MiB", bound)
	}
	h := p.Handler()

	rec := postMCP(t, h, "", []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
	session := rec.Header().Get("Mcp-Session-Id")
	if rec.Code != http.StatusOK || session == "" {
		t.Fatalf("initialize: %d %q", rec.Code, rec.Body.String())
	}
	postMCP(t, h, session, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))

	call := func(id int, pad int) []byte {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
			"params": map[string]any{"name": "gosidian_manifest", "arguments": map[string]any{"pad": strings.Repeat("a", pad)}}})
		return b
	}
	body := call(2, 6<<20)
	rec = postMCP(t, h, session, body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"result"`) {
		t.Fatalf("a body of %d bytes: %d %.200q", len(body), rec.Code, rec.Body.String())
	}

	body = call(3, int(bound))
	rec = postMCP(t, h, session, body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a body of %d bytes, past the bound %d: %d, want 413", len(body), bound, rec.Code)
	}
}

// TestRequestBound_TheDefaults: the preset's defaults with a model of
// 4096 dimensions bound an upsert of 500 chunks, and no bound is below
// mcp-go's own.
func TestRequestBound_TheDefaults(t *testing.T) {
	l := Limits{MaxItems: 500, MaxText: 32 << 10, MaxMeta: 16 << 10, MaxRerank: 200, MaxQueries: 32}
	p := &Plugin{cfg: &Config{Models: []Model{{Name: "small", Dims: 384}, {Name: "big", Dims: 4096}}, Limits: l}}
	want := int64(500)*(6*32<<10+16<<10+24*4096+4<<10) + 1<<20
	if got := p.requestBound(); got != want {
		t.Errorf("bound %d, want %d", got, want)
	}
	if got := (&Plugin{cfg: &Config{}}).requestBound(); got != 4<<20 {
		t.Errorf("no limits: bound %d, want 4 MiB", got)
	}
}
