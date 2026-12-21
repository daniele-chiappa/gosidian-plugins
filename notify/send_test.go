package main

// The send node as gosidian sees it: the bearer, the manifest, the
// destinations only from the preset (an unknown name or an address
// refused, before anything goes), groups made into people, each one's
// channels, plain text and the cuts, a link and a note, the priorities, the
// require setting, the hourly caps.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
	"github.com/mark3labs/mcp-go/mcp"
)

func httpGet(t *testing.T, u string) (int, string) {
	t.Helper()
	res, err := http.Get(u)
	must(t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func hostOfURL(s string) string { u, _ := url.Parse(s); return u.Host }

func TestGosidiansView(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	res, err := http.Post(ta.mcpURL, "application/json", strings.NewReader("{}"))
	must(t, err)
	res.Body.Close()
	eq(t, res.StatusCode, 401)
	_, h := httpGet(t, strings.TrimSuffix(ta.mcpURL, "/mcp")+"/health")
	var health map[string]any
	must(t, json.Unmarshal([]byte(h), &health))
	health["version"] = "-"
	eq(t, health, map[string]any{"status": "ok", "plugin": "notify", "name": "notify-test", "version": "-", "channels": []string{"telegram", "ntfy", "email"}, "open_questions": 0, "held": 0})
	// The reply page's port: its own health, no MCP, nothing listed.
	_, ph := httpGet(t, ta.pageURL+"/health")
	eq(t, json.RawMessage(ph), map[string]any{"status": "ok"})
	for _, p := range []string{"/mcp", "/", "/r/"} {
		st, _ := httpGet(t, ta.pageURL+p)
		eq(t, st, 404, p)
	}
	c := ta.newClient()
	defer c.Close()
	tl, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	must(t, err)
	var names []string
	for _, x := range tl.Tools {
		names = append(names, x.Name)
	}
	eq(t, names, []string{"gosidian_manifest", "send", "ask", "cancel"})
	mr, err := c.CallTool(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "gosidian_manifest", Arguments: map[string]any{}}})
	must(t, err)
	man := structured(t, mr).raw
	eq(t, man["name"], "notify-test")
	eq(t, man["gosidian"], 1)
	eq(t, []any{S(man, "nodes", 0, "name"), S(man, "nodes", 1, "name"), S(man, "nodes", 2, "name")}, []string{"send", "ask", "cancel"})
	eq(t, man["permissions"], map[string]any{"files": true, "network": []string{hostOfURL(f.tg.URL), hostOfURL(f.ntfy.URL), "127.0.0.1:" + itoa(f.smtp.Port), hostOfURL(f.gs.URL)}})
	to := S(man, "nodes", 0, "input_schema", "properties", "to", "description")
	match(t, to, `alice, bob, carol, dave, @ops, #team, #team/agents, #team/releases, #team/<topic>, #alerts, #alerts/errors`)
	eq(t, J(man, "nodes", 0, "input_schema", "properties", "channels", "items", "enum"), []string{"telegram", "ntfy", "email"})
	eq(t, J(man, "nodes", 1, "input_schema", "required"), []string{"to", "choices", "resume_url"})
	// No address of a person in the manifest.
	b, _ := json.Marshal(man)
	noMatch(t, string(b), `example\.com|alice-topic|1001`)
}

func TestDestinationsOnlyFromThePreset(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	no := func(to any, why string) {
		t.Helper()
		match(t, refused(t, ta, "send", map[string]any{"to": to, "title": "x"}), why)
	}
	no("zed", `"zed" is not a person, a group \(@name\) or a room`)
	no("alice@example.com", `"alice@example.com" is not a person`)
	no("-1001234567890", `is not a person`)
	no("https://evil.example/hook", `is not a person`)
	no("@nobody", `"@nobody": no group nobody in the preset`)
	no("#nowhere", `no room nowhere in the preset`)
	no("#alerts/unknown", `the room alerts has no topic unknown`)
	no("#team/a/b", `a topic's name holds no / or #`)
	no([]any{"alice", "zed", "#x"}, `"zed" is not a person.*no room x`)
	no("zed", `A node names the preset's destinations, never an address`)
	match(t, refused(t, ta, "send", map[string]any{"to": "alice"}), `must match a schema in anyOf|must have required property`)
	match(t, refused(t, ta, "send", map[string]any{"to": "alice", "title": " \x00 "}), `a title or a text, and not empty once made plain`)
	match(t, refused(t, ta, "send", map[string]any{"to": "alice", "title": "x", "chat_id": -100}), `must NOT have additional properties`)
	match(t, refused(t, ta, "send", map[string]any{"to": "alice", "title": "x"}, ""), `names no project`)
	// Nothing reached a channel.
	eq(t, len(f.tg.Of("sendMessage")), 0)
	eq(t, len(f.ntfy.Messages()), 0)
	eq(t, len(f.smtp.Mails()), 0)
}

func entryKeys(entries []entry, fields ...string) []string {
	var out []string
	for _, e := range entries {
		var parts []string
		for _, f := range fields {
			switch f {
			case "to":
				parts = append(parts, e.To)
			case "channel":
				parts = append(parts, e.Channel)
			case "status":
				parts = append(parts, e.Status)
			case "image":
				parts = append(parts, e.Image)
			}
		}
		out = append(out, strings.Join(parts, "/"))
	}
	return out
}

func sorted(list []string) []string {
	out := append([]string(nil), list...)
	sort.Strings(out)
	return out
}

func TestSendGroupsChannelsOutput(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	o := ok(t, ta, "send", map[string]any{"to": []any{"@ops", "alice", "carol", "#team/agents"}, "title": "Build ok", "text": "main is green"})
	match(t, o.ID, `^[a-z2-7]{16}$`)
	eq(t, o.OK, true)
	eq(t, sorted(entryKeys(o.Sent, "to", "channel", "status")), []string{
		"#team/agents/ntfy/sent", "#team/agents/telegram/sent",
		"alice/email/sent", "alice/ntfy/sent", "alice/telegram/sent",
		"bob/email/sent", "bob/ntfy/sent", "bob/telegram/sent",
		"carol/telegram/sent",
	})
	eq(t, o.Counts, counts{Sent: 9})
	var chats []string
	for _, c := range f.tg.Of("sendMessage") {
		chats = append(chats, jsJSON([]any{c.Body["chat_id"], J(c.Body, "message_thread_id")}))
	}
	eq(t, sorted(chats), sorted([]string{"[-1009,15]", "[1001,null]", "[1002,null]", "[1003,null]"}))
	var topics []string
	for _, m := range f.ntfy.Messages() {
		topics = append(topics, S(m, "topic"))
	}
	eq(t, sorted(topics), []string{"alice-topic", "bob-topic", "team-topic"})
	// The room's topic on ntfy: the room's own, tagged.
	eq(t, ntfyBy(f, "team-topic")[0]["tags"], []string{"agents"})
	until(t, "two mails", func() bool { return len(f.smtp.Mails()) == 2 })
	var tos []string
	for _, m := range f.smtp.Mails() {
		tos = append(tos, m.To[0])
	}
	eq(t, sorted(tos), []string{"<alice@example.com>", "<bob@example.com>"})

	// channels narrows them; a person with none of them: failed, the rest go.
	n := ok(t, ta, "send", map[string]any{"to": []any{"alice", "dave"}, "title": "Solo Telegram", "channels": []any{"telegram"}})
	eq(t, n.Sent, []entry{{To: "alice", Channel: "telegram", Status: "sent"}, {To: "dave", Status: "failed", Error: "dave has no channel of telegram in the preset"}})
	eq(t, n.raw["sent"].([]any)[1].(map[string]any)["channel"], nil)
	eq(t, n.OK, false)
	// The default require (any): it fails only when nothing went.
	match(t, refused(t, ta, "send", map[string]any{"to": "dave", "title": "x", "channels": []any{"ntfy"}}), `^nothing went: dave: dave has no channel of ntfy in the preset`)
	match(t, refused(t, ta, "send", map[string]any{"to": []any{"alice", "dave"}, "title": "x", "channels": []any{"telegram"}, "require": "all"}), `not every channel went \(require: all\): dave`)
	// A room's topic, or the room itself: the group is always the preset's.
	ok(t, ta, "send", map[string]any{"to": "#team", "title": "Generale"})
	lastMsg := last(f.tg.Of("sendMessage")).Body
	eq(t, lastMsg["chat_id"], -1009)
	eq(t, J(lastMsg, "message_thread_id"), nil)
	ok(t, ta, "send", map[string]any{"to": "#alerts/errors", "title": "Errore"})
	eq(t, last(f.ntfy.Messages())["topic"], "alerts-errors")
}

func TestPlainTextCutsLinkNotePriorities(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, "limits: {title: 20, text: {telegram: 200, ntfy: 150, email: 300}}\n"), appOpts{})
	text := "<b>grassetto</b> *md* [x](https://example.com)\r\n‮riga due\n" + strings.Repeat("è", 400)
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Un titolo\nlungo, oltre il limite", "text": text, "link": "https://example.com/run/1", "priority": "low"})
	tg := f.tg.Of("sendMessage")[0].Body
	eq(t, J(tg, "parse_mode"), nil)
	eq(t, tg["disable_notification"], true)
	eq(t, tg["link_preview_options"], map[string]any{"is_disabled": true})
	ttext := S(tg, "text")
	check(t, units(ttext) <= 200, units(ttext))
	check(t, strings.HasPrefix(ttext, "Un titolo lungo, ol…\n\n<b>grassetto</b> *md* [x](https://example.com)\nriga due\nè"), ttext)
	check(t, strings.HasSuffix(ttext, "…\n\nhttps://example.com/run/1"), "the link stays whole")
	nt := f.ntfy.Messages()[0]
	eq(t, J(nt, "markdown"), nil)
	eq(t, nt["title"], "Un titolo lungo, ol…")
	eq(t, nt["priority"], 2)
	eq(t, nt["click"], "https://example.com/run/1")
	check(t, len(S(nt, "message")) <= 150, len(S(nt, "message")))
	check(t, strings.HasSuffix(S(nt, "message"), "https://example.com/run/1"))
	until(t, "the mail", func() bool { return len(f.smtp.Mails()) == 1 })
	h := headersOf(f.smtp.Mails()[0])
	match(t, h["content-type"], `^text/plain; charset=utf-8`)
	eq(t, h["auto-submitted"], "auto-generated")
	_, has := h["x-priority"]
	eq(t, has, false)
	body := textOf(f.smtp.Mails()[0])
	check(t, strings.HasPrefix(body, "<b>grassetto</b> *md*"), body)
	check(t, units(body) <= 310)
	check(t, strings.Contains(body, "https://example.com/run/1"))

	// High and urgent: ntfy's own priority, a label elsewhere.
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco pieno", "priority": "urgent"})
	eq(t, f.tg.Of("sendMessage")[1].Body["text"], "[URGENT] Disco pieno")
	eq(t, J(f.tg.Of("sendMessage")[1].Body, "disable_notification"), nil)
	eq(t, f.ntfy.Messages()[1]["priority"], 5)
	until(t, "the second mail", func() bool { return len(f.smtp.Mails()) == 2 })
	eq(t, headersOf(f.smtp.Mails()[1])["x-priority"], "1 (Highest)")
	eq(t, headersOf(f.smtp.Mails()[1])["subject"], "[URGENT] Disco pieno")

	// A note: its link in gosidian's web UI, relative to the project.
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Nota", "note": "tasks/r1 report", "channels": []any{"ntfy"}})
	eq(t, f.ntfy.Messages()[2]["click"], f.gs.URL+"/notes/demo/tasks/r1%20report.md")
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Nota", "note": "demo/tasks/x.md", "channels": []any{"ntfy"}})
	eq(t, f.ntfy.Messages()[3]["click"], f.gs.URL+"/notes/demo/tasks/x.md")
	no := func(args map[string]any, why string) {
		t.Helper()
		a := map[string]any{"to": "alice", "title": "x"}
		for k, v := range args {
			a[k] = v
		}
		match(t, refused(t, ta, "send", a), why)
	}
	no(map[string]any{"note": "../other/secret"}, `a plain path inside the project`)
	no(map[string]any{"link": "javascript:alert(1)"}, `with\.link: javascript: is not http\(s\)`)
	no(map[string]any{"link": "https://user:pw@example.com/"}, `a link holds no credentials`)
	no(map[string]any{"link": "https://example.com/", "note": "a"}, `link or note, not both`)
	no(map[string]any{"priority": "critical"}, `must be equal to one of the allowed values`)

	// Without gosidian_url, a note has nowhere to point.
	g := newFakes(t)
	u := startApp(t, parse(t, regexp.MustCompile(`gosidian_url: .*\n`).ReplaceAllString(presetText(t, g, ""), "")), appOpts{})
	match(t, refused(t, u, "send", map[string]any{"to": "alice", "title": "x", "note": "a"}), `the preset has no gosidian_url`)
}

func TestHourlyCaps(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, "limits: {per_hour: {person: 2, room: 1, channel: 4}}\n"), appOpts{})
	one := func(to string) (string, string) {
		t.Helper()
		r := ta.call("send", map[string]any{"to": to, "title": "x", "channels": []any{"ntfy"}})
		if r.IsError {
			return "", textOfResult(r)
		}
		return structured(t, r).Sent[0].Status, ""
	}
	st, _ := one("alice")
	eq(t, st, "sent")
	st, _ = one("alice")
	eq(t, st, "sent")
	_, e := one("alice")
	match(t, e, `over the cap of 2 messages an hour for alice \(limits\.per_hour\.person\)`)
	st, _ = one("#team")
	eq(t, st, "sent")
	_, e = one("#team/agents")
	match(t, e, `over the cap of 1 messages an hour for the room #team \(limits\.per_hour\.room\)`)
	// A send that fails is not counted.
	f.ntfy.Fail(fake.NtfyFail{Status: 400, Error: "bad"})
	_, e = one("bob")
	match(t, e, `ntfy answered 400: bad`)
	st, _ = one("bob")
	eq(t, st, "sent")
	_, e = one("bob")
	match(t, e, `over the cap of 4 messages an hour for ntfy \(limits\.per_hour\.channel\)`)
	// An hour later, room again.
	ta.addNow(3600_001)
	st, _ = one("alice")
	eq(t, st, "sent")
}

func TestAChannelThatFails(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	f.tg.Fail("sendMessage", fake.TgFail{Code: 403, Description: "Forbidden: bot was blocked by the user"})
	o := ok(t, ta, "send", map[string]any{"to": "alice", "title": "x"})
	var tg entry
	sent := 0
	for _, e := range o.Sent {
		if e.Channel == "telegram" {
			tg = e
		}
		if e.Status == "sent" {
			sent++
		}
	}
	eq(t, tg, entry{To: "alice", Channel: "telegram", Status: "failed", Error: "telegram sendMessage: 403 Forbidden: bot was blocked by the user"})
	eq(t, sent, 2)
	// 429 with a short retry_after, a 502: tried again, and sent.
	f.tg.Fail("sendMessage", fake.TgFail{Code: 429, Description: "Too Many Requests: retry after 1", RetryAfter: 1})
	f.ntfy.Fail(fake.NtfyFail{Status: 502, Error: "bad gateway"})
	r := ok(t, ta, "send", map[string]any{"to": "alice", "title": "y", "channels": []any{"telegram", "ntfy"}})
	eq(t, r.Counts, counts{Sent: 2})
}

// skip_unknown leaves out a person or a group the preset does not have,
// as the people a discussion mentions may be, and names them; a room, a
// topic or an address is refused all the same, and without it nothing
// changes.
func TestSendSkipUnknown(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	o := ok(t, ta, "send", map[string]any{"to": []any{"alice", "zed", "@nobody", "carol"}, "title": "Menzione", "skip_unknown": true, "channels": []any{"telegram"}})
	eq(t, o.OK, true)
	eq(t, sorted(entryKeys(o.Sent, "to", "channel", "status")), []string{"alice/telegram/sent", "carol/telegram/sent"})
	eq(t, o.raw["skipped"], []any{"zed", "@nobody"})
	before := len(f.tg.Of("sendMessage"))
	none := ok(t, ta, "send", map[string]any{"to": []any{"zed"}, "title": "Menzione", "skip_unknown": true})
	eq(t, none.OK, true)
	eq(t, len(none.Sent), 0)
	eq(t, none.Counts, counts{})
	eq(t, none.raw["skipped"], []any{"zed"})
	eq(t, len(f.tg.Of("sendMessage")), before, "nothing went")
	all := ok(t, ta, "send", map[string]any{"to": "alice", "title": "x", "skip_unknown": true, "channels": []any{"telegram"}})
	eq(t, all.raw["skipped"], []any{})
	plain := ok(t, ta, "send", map[string]any{"to": "alice", "title": "x", "channels": []any{"telegram"}})
	eq(t, plain.raw["skipped"], nil)
	for _, to := range []any{"#nowhere", "#alerts/unknown", "alice@example.com", "-1001234567890", "https://evil.example/hook"} {
		match(t, refused(t, ta, "send", map[string]any{"to": []any{"alice", to}, "title": "x", "skip_unknown": true}), `is not a person|no room|has no topic`)
	}
	match(t, refused(t, ta, "send", map[string]any{"to": "zed", "title": "x"}), `"zed" is not a person`)
}
