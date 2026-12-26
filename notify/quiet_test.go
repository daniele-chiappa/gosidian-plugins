package main

// Quiet hours and the digest, the grouping of a key: in the preset's time
// zone, low and normal held and sent as one digest a channel when the quiet
// hours end, high and urgent through; the held messages survive a restart;
// the same key within group_window counted, and its count sent at the
// window's end.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
)

// quietPreset is the tests' preset, alice quiet from 22 to 7; tz "": no
// time_zone.
func quietPreset(t *testing.T, f *fakes, extra, tz string) *Preset {
	text := strings.Replace(presetText(t, f, extra), "alice: {telegram: 1001, ntfy: alice-topic, email: alice@example.com}", `alice: {telegram: 1001, ntfy: alice-topic, email: alice@example.com, quiet: "22:00-07:00"}`, 1)
	repl := ""
	if tz != "" {
		repl = "time_zone: " + tz
	}
	return parse(t, strings.Replace(text, "time_zone: Europe/Rome", repl, 1))
}

func TestQuietHoursDigest(t *testing.T) {
	f := newFakes(t)
	p := quietPreset(t, f, "", "Europe/Rome")
	ta := startApp(t, p, appOpts{now: at("23:00")})
	n := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Run fallita", "text": "pipelines/import: step 3", "link": "https://example.com/r/1"})
	eq(t, entryKeys(n.Sent, "channel", "status"), []string{"telegram/held", "ntfy/held", "email/held"})
	eq(t, n.Counts, counts{Held: 3})
	ta.setNow(at("23:10"))
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Backup ok", "priority": "low", "channels": []any{"telegram"}})
	ta.setNow(at("23:20"))
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco al 90%", "key": "disk"})
	ta.setNow(at("23:25"))
	again := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco al 91%", "key": "disk"})
	eq(t, again.Sent[0].Status, "held")
	// Others are not quiet; high and urgent go through hers.
	eq(t, ok(t, ta, "send", map[string]any{"to": "bob", "title": "per bob"}).Counts.Sent, 3)
	eq(t, ok(t, ta, "send", map[string]any{"to": "alice", "title": "Produzione giù", "priority": "urgent"}).Counts.Sent, 3)
	eq(t, ok(t, ta, "send", map[string]any{"to": "alice", "title": "Certificato in scadenza", "priority": "high", "channels": []any{"ntfy"}}).Counts.Sent, 1)
	eq(t, len(tgTo(f, "sendMessage", 1001)), 1, "only the urgent one")
	func() { defer ta.lock()(); eq(t, len(ta.data().Held), 3) }()

	// Still quiet: nothing released. The held survive a restart.
	ta.setNow(at("06:59", "2026-10-21"))
	ta.tick()
	ta.stop()
	b, err := os.ReadFile(filepath.Join(p.StoreDir, "state.json"))
	must(t, err)
	var state map[string]any
	must(t, json.Unmarshal(b, &state))
	eq(t, len(state["held"].([]any)), 3)
	st, _ := os.Stat(filepath.Join(p.StoreDir, "state.json"))
	eq(t, st.Mode().Perm(), os.FileMode(0o600))
	ta = startApp(t, p, appOpts{now: at("07:00", "2026-10-21")})
	ta.tick()
	func() { defer ta.lock()(); eq(t, len(ta.data().Held), 0) }()
	digests := tgTo(f, "sendMessage", 1001)[1:]
	eq(t, len(digests), 1, "one digest on Telegram")
	d := S(digests[0].Body, "text")
	check(t, strings.HasPrefix(d, "3 notifications while quiet\n\n23:00 Run fallita\npipelines/import: step 3\nhttps://example.com/r/1\n\n23:10 Backup ok\n\n23:20 Disco al 91% (+1)"), d)
	eq(t, J(digests[0].Body, "disable_notification"), nil, "a digest with a normal one is not silent")
	// ntfy and email had two of the three (the low one was Telegram's
	// only).
	nd := last(ntfyBy(f, "alice-topic"))
	eq(t, nd["title"], "2 notifications while quiet")
	match(t, S(nd, "message"), `(?s)^23:00 Run fallita\n.*\n\n23:20 Disco al 91% \(\+1\)$`)
	until(t, "the digest mail", func() bool {
		for _, m := range f.smtp.Mails() {
			if strings.Contains(m.Data, "2 notifications while quiet") {
				return true
			}
		}
		return false
	})
	// Once only.
	ta.tick()
	eq(t, len(tgTo(f, "sendMessage", 1001)), 2)
}

func TestQuietRoomHeldDefaultUTC(t *testing.T) {
	f := newFakes(t)
	p := parse(t, strings.Replace(presetText(t, f, "limits: {held: 2}\n"), "    ntfy: team-topic\n", "    ntfy: team-topic\n    quiet: \"12:00-14:00\"\n", 1))
	ta := startApp(t, p, appOpts{now: at("13:00")})
	for _, n := range []string{"1", "2", "3"} {
		ok(t, ta, "send", map[string]any{"to": "#team/agents", "title": "n" + n, "channels": []any{"telegram"}})
	}
	func() { defer ta.lock()(); eq(t, len(ta.data().Held), 2) }()
	ta.setNow(at("14:00"))
	ta.tick()
	d := last(f.tg.Of("sendMessage")).Body
	eq(t, d["chat_id"], -1009)
	eq(t, d["message_thread_id"], 15, "the digest goes to the topic")
	eq(t, d["text"], "3 notifications while quiet\n\n13:00 n2\n\n13:00 n3\n\n… and 1 more")

	// No time_zone: UTC. 23:30 in Rome is 21:30 UTC, not quiet.
	g := newFakes(t)
	u := startApp(t, quietPreset(t, g, "", ""), appOpts{now: at("23:30")})
	eq(t, u.preset.TimeZone, "UTC")
	eq(t, ok(t, u, "send", map[string]any{"to": "alice", "title": "x", "channels": []any{"ntfy"}}).Sent[0].Status, "sent")
	x, _ := time.Parse(time.RFC3339, "2026-10-20T22:30:00Z")
	u.setNow(x.UnixMilli())
	eq(t, ok(t, u, "send", map[string]any{"to": "alice", "title": "y", "channels": []any{"ntfy"}}).Sent[0].Status, "held")
}

func TestGrouping(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, "limits: {group_window: 5m}\n"), appOpts{now: at("10:00")})
	first := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco pieno", "text": "92%", "key": "disk", "channels": []any{"telegram", "ntfy"}})
	eq(t, first.Counts.Sent, 2)
	for _, x := range []struct{ at, pct string }{{"10:01", "93"}, {"10:02", "94"}, {"10:03", "95"}} {
		ta.setNow(at(x.at))
		g := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco pieno", "text": x.pct + "%", "key": "disk", "channels": []any{"telegram", "ntfy"}})
		eq(t, entryKeys(g.Sent, "status"), []string{"grouped", "grouped"})
	}
	// Another destination, another project: not the same group.
	eq(t, ok(t, ta, "send", map[string]any{"to": "bob", "title": "Disco pieno", "key": "disk", "channels": []any{"ntfy"}}).Counts.Sent, 1)
	eq(t, ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco pieno", "key": "disk", "channels": []any{"ntfy"}}, "other").Counts.Sent, 1)
	sentToAlice := func() []*fake.TgCall { return tgTo(f, "sendMessage", 1001) }
	eq(t, len(sentToAlice()), 1)
	ta.setNow(at("10:04"))
	ta.tick()
	eq(t, len(sentToAlice()), 1, "the window is still open")
	ta.setNow(at("10:05"))
	ta.tick()
	eq(t, len(sentToAlice()), 2)
	eq(t, sentToAlice()[1].Body["text"], "Disco pieno (+3)\n\n95%")
	eq(t, last(ntfyBy(f, "alice-topic"))["title"], "Disco pieno (+3)")
	// A window with no repeat ends with nothing; after it, the key goes
	// again.
	ta.setNow(at("10:06"))
	eq(t, ok(t, ta, "send", map[string]any{"to": "alice", "title": "Disco pieno", "key": "disk", "channels": []any{"telegram"}}).Counts.Sent, 1)
	ta.setNow(at("10:12"))
	ta.tick()
	eq(t, len(sentToAlice()), 3)
	func() { defer ta.lock()(); eq(t, len(ta.data().Groups), 0) }()
}

func TestGroupingAtTheSameTime(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{now: at("10:00")})
	results := make(chan string, 4)
	for i := 1; i <= 4; i++ {
		go func(i int) {
			r := ta.call("send", map[string]any{"to": "carol", "title": "Disco " + itoa(i), "key": "disk"})
			results <- structured(t, r).Sent[0].Status
		}(i)
	}
	var all []string
	for i := 0; i < 4; i++ {
		all = append(all, <-results)
	}
	eq(t, sorted(all), []string{"grouped", "grouped", "grouped", "sent"})
	eq(t, len(f.tg.Of("sendMessage")), 1)
	f.tg.Fail("sendMessage", fake.TgFail{Code: 400, Description: "Bad Request: chat not found"})
	match(t, refused(t, ta, "send", map[string]any{"to": "carol", "title": "Altro", "key": "other"}), `chat not found`)
	func() {
		defer ta.lock()()
		var gs []string
		for _, g := range ta.data().Groups {
			gs = append(gs, g.Key+"/"+g.Dest)
		}
		eq(t, gs, []string{"disk/carol"})
	}()
	eq(t, ok(t, ta, "send", map[string]any{"to": "carol", "title": "Altro", "key": "other"}).Sent[0].Status, "sent")
}

var _ = regexp.MustCompile

// TestQuietHoursChannelDown: a channel that is not there when the quiet
// hours end does not lose what they held: the digest and the question go
// once it is back, on that channel only; a refusal for good drops them.
func TestQuietHoursChannelDown(t *testing.T) {
	f := newFakes(t)
	p := quietPreset(t, f, "", "Europe/Rome")
	ta := startApp(t, p, appOpts{now: at("23:00")})
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Run fallita", "channels": []any{"telegram", "ntfy"}})
	q := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Merge?", "choices": []any{"yes", "no"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"telegram"}})
	eq(t, q.Counts.Held, 1)
	// Telegram answers 500 to each send, tried twice: the digest, the
	// question.
	down := fake.TgFail{Code: 500, Description: "Internal Server Error"}
	f.tg.Fail("sendMessage", down, down, down, down)
	ta.setNow(at("07:00", "2026-10-21"))
	ta.tick()
	eq(t, last(ntfyBy(f, "alice-topic"))["title"], "1 notifications while quiet")
	func() { defer ta.lock()(); eq(t, len(ta.data().Held), 2) }()
	calls := len(tgTo(f, "sendMessage", 1001))
	// Not at the next tick: a minute after, and across a restart.
	ta.tick()
	eq(t, len(tgTo(f, "sendMessage", 1001)), calls)
	ta.stop()
	ta = startApp(t, p, appOpts{now: at("07:01", "2026-10-21")})
	ta.tick()
	got := tgTo(f, "sendMessage", 1001)[calls:]
	eq(t, len(got), 2)
	eq(t, got[0].Body["text"], "1 notifications while quiet\n\n23:00 Run fallita")
	eq(t, S(got[1].Body, "text"), "Merge?")
	check(t, J(got[1].Body, "reply_markup") != nil, "the question has its buttons")
	eq(t, len(ntfyBy(f, "alice-topic")), 1, "ntfy had its digest")
	func() { defer ta.lock()(); eq(t, len(ta.data().Held), 0) }()

	// A chat that is not there is not tried again.
	ta.setNow(at("23:00", "2026-10-21"))
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "x", "channels": []any{"telegram"}})
	f.tg.Fail("sendMessage", fake.TgFail{Code: 400, Description: "Bad Request: chat not found"})
	ta.setNow(at("07:00", "2026-10-22"))
	ta.tick()
	func() { defer ta.lock()(); eq(t, len(ta.data().Held), 0) }()
}
