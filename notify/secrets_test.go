package main

// The secrets never leave the plugin: the channels' credentials, the
// resume key, the tokens of the reply page are in no node's output (its
// structured content, its text, its _meta), no error, no log line, no
// health answer, no manifest; the state on the volume holds the tokens as
// hashes and no credential. The channels here fail on purpose, with errors
// that would carry them.

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestNoSecretAnywhere(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	var results []string
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		r := ta.call(name, args)
		b, _ := json.Marshal(r)
		results = append(results, string(b))
		return r
	}
	// Errors that carry the credentials back: ntfy's and Telegram's.
	f.ntfy.Fail(fake.NtfyFail{Status: 401, Error: "the token " + testSecrets.NtfyToken + " is not valid"})
	f.tg.Fail("sendMessage", fake.TgFail{Code: 401, Description: "Unauthorized: " + testSecrets.TelegramToken + " at /bot" + testSecrets.TelegramToken + "/sendMessage"})
	r := call("send", map[string]any{"to": "alice", "title": "x"})
	out := last(results)
	_ = r
	match(t, out, `ntfy answered 401: the token \[secret\] is not valid`)
	match(t, out, `telegram sendMessage: 401 Unauthorized: \[secret\] at /bot\[secret\]/sendMessage`)
	// A question, answered: the resume key and the page's tokens.
	q := call("ask", map[string]any{"to": []any{"alice", "bob"}, "title": "ok?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL)})
	check(t, !q.IsError, last(results))
	var pageTokens []string
	for _, m := range f.ntfy.Messages() {
		if tok := tokenOf(S(m, "click")); tok != "" {
			pageTokens = append(pageTokens, tok)
		}
	}
	eq(t, len(pageTokens), 2)
	post(t, ta.pageURL, "/r/"+pageTokens[0], "choice=0")
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	// A refused one that names a key, and gosidian that refuses the answer.
	call("ask", map[string]any{"to": "alice", "title": "x", "choices": []any{"a", "b"}, "resume_url": "https://evil.example/api/v1/runs/r1/resume?key=" + key})
	f.gs.Answer(400)
	call("ask", map[string]any{"to": "alice", "title": "y", "choices": []any{"a", "b"}, "resume_url": resumeURL(f.gs.URL)})
	tok := tokenOf(S(last(f.ntfy.Messages()), "click"))
	pageTokens = append(pageTokens, tok)
	post(t, ta.pageURL, "/r/"+tok, "choice=1")
	until(t, "the refusal logged", func() bool {
		return ta.logs.some(func(l string) bool { return strings.HasPrefix(l, "gosidian refused the answer") })
	})
	call("cancel", map[string]any{"id": strings.Repeat("a", 16)})
	c := ta.newClient()
	mr, err := c.CallTool(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "gosidian_manifest", Arguments: map[string]any{}}})
	must(t, err)
	_ = c.Close()
	b, _ := json.Marshal(mr)
	results = append(results, string(b))
	_, h := httpGet(t, strings.TrimSuffix(ta.mcpURL, "/mcp")+"/health")
	results = append(results, h)
	results = append(results, get(t, ta.pageURL, "/health").body)
	ta.stop()

	state, err := os.ReadFile(filepath.Join(ta.preset.StoreDir, "state.json"))
	must(t, err)
	everything := strings.Join(append(results, ta.logs.all()...), "\n")
	type secret struct{ what, v string }
	list := []secret{
		{"the bot's token", testSecrets.TelegramToken},
		{"the bot token's secret part", strings.SplitN(testSecrets.TelegramToken, ":", 2)[1]},
		{"ntfy's token", testSecrets.NtfyToken},
		{"the SMTP password", testSecrets.SMTPPassword},
		{"the resume key", key},
	}
	for i, p := range pageTokens {
		list = append(list, secret{"page token " + itoa(i), p})
	}
	for _, s := range list {
		if strings.Contains(everything, s.v) {
			for _, l := range strings.Split(everything, "\n") {
				if strings.Contains(l, s.v) {
					t.Fatalf("%s leaked: %s", s.what, l)
				}
			}
		}
		if s.what != "the resume key" {
			check(t, !strings.Contains(string(state), s.v), s.what+" in the state")
		}
	}
	// The resume key is in the state only where it must be: the address the
	// answer goes to.
	var st map[string]any
	must(t, json.Unmarshal(state, &st))
	var qs []any
	for _, x := range st["questions"].(map[string]any) {
		m := x.(map[string]any)
		delete(m, "resume")
		qs = append(qs, m)
	}
	st["questions"] = map[string]any{}
	w1, _ := json.Marshal(qs)
	w2, _ := json.Marshal(st)
	check(t, !strings.Contains(string(w1)+string(w2), key))
	fi, _ := os.Stat(filepath.Join(ta.preset.StoreDir, "state.json"))
	eq(t, fi.Mode().Perm(), os.FileMode(0o600))
}

func TestAChannelThatCannotBeReached(t *testing.T) {
	f := newFakes(t)
	// A port nothing listens on any more.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	text := presetText(t, f, "")
	text = strings.Replace(text, `api_url: "`+f.tg.URL+`"`, `api_url: "http://127.0.0.1:`+itoa(port)+`"`, 1)
	text = strings.Replace(text, `server: "`+f.ntfy.URL+`"`, `server: "http://127.0.0.1:`+itoa(port)+`"`, 1)
	ta := startApp(t, parse(t, text), appOpts{})
	r := ta.call("send", map[string]any{"to": "alice", "title": "x", "channels": []any{"telegram", "ntfy"}})
	eq(t, r.IsError, true)
	eq(t, textOfResult(r), "nothing went: alice/telegram: telegram sendMessage: ECONNREFUSED; alice/ntfy: ntfy: ECONNREFUSED")
	logs := ta.logs.joined()
	check(t, !strings.Contains(logs, testSecrets.TelegramToken))
	check(t, !strings.Contains(logs, "/bot"))
}
