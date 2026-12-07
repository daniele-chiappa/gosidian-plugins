package main

// Telegram against a fake Bot API: a person's chat, a room's topics, the
// topics the bot makes (auto_topics: once, a clean name, kept on the
// volume, past max_auto_topics to General, made again when deleted), the
// group always the preset's; getUpdates, its offset kept, the ids of who
// writes to the bot logged and nothing of their text, a second consumer
// said in the log.

import (
	"strings"
	"sync"
	"testing"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
)

func TestChatsTopicsTheGroup(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	ok(t, ta, "send", map[string]any{"to": []any{"carol", "#team/Releases", "#team"}, "title": "v1.2.0"})
	var calls []string
	for _, c := range f.tg.Of("sendMessage") {
		calls = append(calls, jsJSON([]any{c.Body["chat_id"], J(c.Body, "message_thread_id"), c.Body["text"]}))
	}
	eq(t, sorted(calls), sorted([]string{`[-1009,null,"v1.2.0"]`, `[-1009,12,"v1.2.0"]`, `[1003,null,"v1.2.0"]`}))
	// A topic name is matched without case; the output says it as the
	// preset does.
	o := ok(t, ta, "send", map[string]any{"to": "#team/AGENTS", "title": "x", "channels": []any{"telegram"}})
	eq(t, o.Sent[0].To, "#team/agents")
	eq(t, last(f.tg.Of("sendMessage")).Body["message_thread_id"], 15)
	// A topic of the room's ntfy only: Telegram's General, named in the
	// text.
	text := strings.Replace(presetText(t, f, ""), "    ntfy: team-topic\n", "    ntfy: {topic: team-topic, topics: {builds: team-builds}}\n", 1)
	q := startApp(t, parse(t, strings.Replace(text, "auto_topics: true", "auto_topics: false", 1)), appOpts{})
	ok(t, q, "send", map[string]any{"to": "#team/builds", "title": "build"})
	lb := last(f.tg.Of("sendMessage")).Body
	eq(t, []any{J(lb, "message_thread_id"), lb["text"]}, []any{nil, "[builds] build"})
	eq(t, last(f.ntfy.Messages())["topic"], "team-builds")
	match(t, refused(t, q, "send", map[string]any{"to": "#team/errors", "title": "x"}), `the room team has no topic errors`)
	eq(t, len(f.tg.Of("createForumTopic")), 0)
}

func TestAutoTopics(t *testing.T) {
	f := newFakes(t)
	p := presetOf(t, f, "")
	ta := startApp(t, p, appOpts{})
	// Two sends at once to a new topic: one createForumTopic.
	name := "  Errori   " + strings.Repeat("x", 140) + "  "
	var wg sync.WaitGroup
	outs := make([]*output, 2)
	for i, to := range []string{"#team/errori", "#team/Errori"} {
		wg.Add(1)
		go func(i int, to string) {
			defer wg.Done()
			r := ta.call("send", map[string]any{"to": to, "title": "e" + itoa(i+1), "channels": []any{"telegram"}})
			outs[i] = structured(t, r)
		}(i, to)
	}
	wg.Wait()
	eq(t, outs[0].Counts.Sent+outs[1].Counts.Sent, 2)
	// Whichever came first names it.
	var made []string
	for _, c := range f.tg.Of("createForumTopic") {
		made = append(made, jsJSON([]any{c.Body["chat_id"], strings.ToLower(S(c.Body, "name"))}))
	}
	eq(t, made, []string{`[-1009,"errori"]`})
	eq(t, last(f.tg.Of("sendMessage")).Body["message_thread_id"], 500)
	// A name too long, with spaces around: refused, not cut; one with
	// spaces inside is made clean.
	match(t, refused(t, ta, "send", map[string]any{"to": "#team/" + name, "title": "x"}), `at most 128 characters`)
	ok(t, ta, "send", map[string]any{"to": "#team/  release   notes ", "title": "r", "channels": []any{"telegram"}})
	eq(t, last(f.tg.Of("createForumTopic")).Body["name"], "release notes")
	// Kept on the volume: a restart makes none again.
	ta.stop()
	ta = startApp(t, p, appOpts{})
	ok(t, ta, "send", map[string]any{"to": "#team/errori", "title": "e3", "channels": []any{"telegram"}})
	eq(t, len(f.tg.Of("createForumTopic")), 2)
	eq(t, last(f.tg.Of("sendMessage")).Body["message_thread_id"], 500)
	// max_auto_topics (3): the fourth goes to General, named.
	ok(t, ta, "send", map[string]any{"to": "#team/terzo", "title": "t", "channels": []any{"telegram"}})
	ok(t, ta, "send", map[string]any{"to": "#team/quarto", "title": "q", "channels": []any{"telegram"}})
	eq(t, len(f.tg.Of("createForumTopic")), 3)
	lb := last(f.tg.Of("sendMessage")).Body
	eq(t, []any{J(lb, "message_thread_id"), lb["text"]}, []any{nil, "[quarto] q"})
	check(t, ta.logs.some(func(l string) bool {
		return strings.HasPrefix(l, "telegram: the room has as many topics made by the bot as max_auto_topics")
	}))
	// A topic deleted in the group: made again, once.
	f.tg.Fail("sendMessage", fake.TgFail{Code: 400, Description: "Bad Request: message thread not found"})
	again := ok(t, ta, "send", map[string]any{"to": "#team/errori", "title": "e4", "channels": []any{"telegram"}})
	eq(t, again.Counts.Sent, 1)
	eq(t, strings.ToLower(S(last(f.tg.Of("createForumTopic")).Body, "name")), "errori")
	eq(t, last(f.tg.Of("sendMessage")).Body["message_thread_id"], 503)
	// The preset's own topics are never made again.
	f.tg.Fail("sendMessage", fake.TgFail{Code: 400, Description: "Bad Request: message thread not found"})
	fixed := ok(t, ta, "send", map[string]any{"to": []any{"#team/agents", "carol"}, "title": "a", "channels": []any{"telegram"}})
	eq(t, fixed.Counts.Failed, 1)
	eq(t, len(f.tg.Of("createForumTopic")), 4)
}

func TestGetUpdates(t *testing.T) {
	f := newFakes(t)
	p := presetOf(t, f, "")
	ta := startApp(t, p, appOpts{})
	until(t, "the first getUpdates", func() bool { return len(f.tg.Of("getUpdates")) >= 1 })
	first := f.tg.Of("getUpdates")[0].Body
	eq(t, J(first, "offset"), nil)
	eq(t, first["timeout"], 1)
	eq(t, first["allowed_updates"], []string{"callback_query", "message", "my_chat_member"})
	f.tg.Push(map[string]any{"message": map[string]any{"message_id": 1, "from": map[string]any{"id": 777, "is_bot": false, "first_name": "Eve", "username": "eve"}, "chat": map[string]any{"id": 777, "type": "private"}, "text": "my private words"}})
	f.tg.Push(map[string]any{"my_chat_member": map[string]any{"chat": map[string]any{"id": -1009, "type": "supergroup", "title": "Team"}, "from": map[string]any{"id": 1001}, "new_chat_member": map[string]any{"status": "administrator"}}})
	tgLines := func() []string {
		var out []string
		for _, l := range ta.logs.all() {
			if strings.HasPrefix(l, "telegram: ") {
				out = append(out, l)
			}
		}
		return out
	}
	until(t, "both logged", func() bool { return len(tgLines()) >= 2 })
	lines := tgLines()
	match(t, lines[0], `^telegram: a message to the bot \{"user_id":777,"username":"eve","chat_id":777,"chat_type":"private","chat_title":null,"thread_id":null\}$`)
	match(t, lines[1], `"chat_id":-1009,"chat_type":"supergroup","chat_title":"Team".*"status":"administrator"`)
	check(t, !strings.Contains(ta.logs.joined(), "my private words"))
	until(t, "the offset", func() bool { defer ta.lock()(); return ta.data().TelegramOffset == 3 })
	until(t, "a getUpdates from 3", func() bool {
		for _, c := range f.tg.Of("getUpdates") {
			if N(c.Body, "offset") == 3 {
				return true
			}
		}
		return false
	})
	// A restart goes on from the offset kept.
	ta.stop()
	n := len(f.tg.Of("getUpdates"))
	ta = startApp(t, p, appOpts{})
	until(t, "a getUpdates after the restart", func() bool { return len(f.tg.Of("getUpdates")) > n })
	eq(t, f.tg.Of("getUpdates")[n].Body["offset"], 3)
	// Another consumer of the same bot: Telegram answers 409, the log says
	// so.
	ta.stop()
	f.tg.Fail("getUpdates", fake.TgFail{Code: 409, Description: "Conflict: terminated by other getUpdates request; make sure that only one bot instance is running"})
	ta = startApp(t, p, appOpts{})
	until(t, "the conflict logged", func() bool {
		return ta.logs.some(func(l string) bool {
			return strings.HasPrefix(l, "telegram: another consumer takes this bot's updates")
		})
	})
}

func TestNoPolling(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, parse(t, strings.Replace(presetText(t, f, ""), "poll_timeout: 1", "poll: false", 1)), appOpts{})
	o := ok(t, ta, "ask", map[string]any{"to": "carol", "title": "Approvi?", "choices": []any{"sì", "no"}, "resume_url": f.gs.URL + "/api/v1/runs/r1/resume?key=k"})
	eq(t, o.CanAnswer, []string{"carol"})
	m := f.tg.Of("sendMessage")[0].Body
	eq(t, J(m, "reply_markup"), nil)
	match(t, S(m, "text"), `^Approvi\?\n\nAnswer: http://127\.0\.0\.1:\d+/r/[A-Za-z0-9_-]{22}$`)
	eq(t, len(f.tg.Of("getUpdates")), 0)
}
