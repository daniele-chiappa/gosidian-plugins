package main

// The ask node and the answers: the reply page (GET shows, only POST
// decides; its headers), a token per person and question kept as a hash,
// single use, expired with the wait, another person's; Telegram's buttons,
// a press counted only from the people allowed; the POST to resume_url,
// tried again while the run does not wait; the second answer; cancel; who
// can answer, and the resume_url that is gosidian's only.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
)

func answerOf(f *fakes, id string) map[string]any {
	for _, c := range f.tg.Of("answerCallbackQuery") {
		if c.Body["callback_query_id"] == id {
			return c.Body
		}
	}
	return nil
}

func TestReplyPage(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	o := ok(t, ta, "ask", map[string]any{"to": []any{"alice", "bob"}, "title": "La PR è pronta", "text": "3 file, i test passano", "link": "https://example.com/pr/7", "choices": []any{"approva", "rifiuta"}, "resume_url": resumeURL(f.gs.URL)})
	match(t, o.ID, `^[a-z2-7]{16}$`)
	eq(t, o.Approvers, []string{"alice", "bob"})
	eq(t, o.CanAnswer, []string{"alice", "bob"})
	exp, _ := time.Parse(time.RFC3339, o.ExpiresAt)
	eq(t, exp.UnixMilli()-ta.now(), 86400_000)
	// ntfy: the action Answer; email: the line; the same token for a
	// person, another for each.
	na := ntfyBy(f, "alice-topic")[0]
	tA := tokenOf(S(na, "click"))
	check(t, tA != "")
	eq(t, na["actions"], []any{map[string]any{"action": "view", "label": "Answer", "url": ta.preset.PublicURL + "/r/" + tA, "clear": true}, map[string]any{"action": "view", "label": "Open the link", "url": "https://example.com/pr/7"}})
	until(t, "two mails", func() bool { return len(f.smtp.Mails()) == 2 })
	mailA := mailsTo(f, "alice@example.com")[0]
	eq(t, tokenOf(textOf(mailA)), tA)
	match(t, textOf(mailA), `approva / rifiuta`)
	tB := tokenOf(S(ntfyBy(f, "bob-topic")[0], "click"))
	check(t, tB != "" && tB != tA)
	// Telegram: the buttons, in each person's chat.
	tg := bodies(f.tg.Of("sendMessage"))
	var chats []string
	for _, m := range tg {
		chats = append(chats, jsNumber(N(m, "chat_id")))
	}
	eq(t, sorted(chats), []string{"1001", "1002"})
	eq(t, tg[0]["reply_markup"], map[string]any{"inline_keyboard": []any{[]any{map[string]any{"text": "approva", "callback_data": "a:" + o.ID + ":0"}, map[string]any{"text": "rifiuta", "callback_data": "a:" + o.ID + ":1"}}}})
	// The tokens are kept as their hashes only.
	state, err := os.ReadFile(filepath.Join(ta.preset.StoreDir, "state.json"))
	must(t, err)
	check(t, !strings.Contains(string(state), tA) && !strings.Contains(string(state), tB))
	check(t, strings.Contains(string(state), hashToken(tA)))

	// GET: the question, who answers, the buttons; nothing decided.
	g := get(t, ta.pageURL, "/r/"+tA)
	eq(t, g.status, 200)
	match(t, g.body, regexp.QuoteMeta(`<h1>La PR è pronta</h1><p class="text">3 file, i test passano</p><p><a href="https://example.com/pr/7" rel="noreferrer noopener" target="_blank">Open the link</a></p><p class="who">Answering as alice</p><form method="post"><button type="submit" name="choice" value="0" class="first">approva</button><button type="submit" name="choice" value="1">rifiuta</button></form>`))
	match(t, g.headers.Get("Content-Security-Policy"), `^default-src 'none'; style-src 'sha256-[A-Za-z0-9+/=]+'; img-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'$`)
	eq(t, g.headers.Get("Cache-Control"), "no-store")
	eq(t, g.headers.Get("Referrer-Policy"), "no-referrer")
	eq(t, g.headers.Get("X-Robots-Tag"), "noindex, nofollow, noarchive")
	eq(t, g.headers.Get("X-Frame-Options"), "DENY")
	match(t, g.body, `<meta name="robots" content="noindex, nofollow">`)
	noMatch(t, g.body, `<script`)
	eq(t, raw(t, ta.pageURL, "/r/"+tA, "HEAD", nil, nil).status, 200)
	eq(t, get(t, ta.pageURL, "/robots.txt").body, "User-agent: *\nDisallow: /\n")
	eq(t, len(f.gs.Resumes()), 0, "a GET decides nothing")
	eq(t, ta.question(o.ID).Status, "open")

	// A POST of no choice, of a choice that is not there: the page again.
	eq(t, post(t, ta.pageURL, "/r/"+tA, "choice=7").status, 400)
	eq(t, post(t, ta.pageURL, "/r/"+tA, "x=1").status, 400)
	eq(t, raw(t, ta.pageURL, "/r/"+tA, "POST", strp(`{"choice":0}`), map[string]string{"Content-Type": "application/json"}).status, 400)
	eq(t, raw(t, ta.pageURL, "/r/"+tA, "PUT", strp("choice=0"), nil).status, 405)
	// bob's token answers as bob.
	pb := post(t, ta.pageURL, "/r/"+tB, "choice=1")
	eq(t, pb.status, 200)
	match(t, pb.body, `<p class="status">Recorded: rifiuta\. Thank you\.</p>`)
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	r := f.gs.Resumes()[0]
	at := r.Body["at"]
	r.Body["at"] = "-"
	eq(t, []any{r.Run, r.Key, r.Step, r.Body}, []any{"r1", key, nil, map[string]any{"choice": "rifiuta", "choices": map[string]any{"approva": false, "rifiuta": true}, "by": "bob", "channel": "page", "at": "-"}})
	eq(t, at, isoTime(ta.now()))
	// alice's answer after: already decided, by bob; nothing more to
	// gosidian.
	pa := post(t, ta.pageURL, "/r/"+tA, "choice=0")
	eq(t, pa.status, 409)
	match(t, pa.body, `Already decided by bob: rifiuta\.`)
	noMatch(t, pa.body, `<form`)
	// bob's token again: single use.
	eq(t, post(t, ta.pageURL, "/r/"+tB, "choice=0").status, 409)
	match(t, get(t, ta.pageURL, "/r/"+tA).body, `Already decided by bob`)
	// The Telegram buttons became the outcome.
	until(t, "the buttons edited", func() bool { return len(f.tg.Of("editMessageReplyMarkup")) == 2 })
	eq(t, f.tg.Of("editMessageReplyMarkup")[0].Body["reply_markup"], map[string]any{"inline_keyboard": []any{[]any{map[string]any{"text": "rifiuta: bob", "callback_data": "d:" + o.ID}}}})
	time.Sleep(100 * time.Millisecond)
	eq(t, len(f.gs.Resumes()), 1)
	// A token that is not one: the same 404 as one forgotten.
	for _, p := range []string{"/r/AAAAAAAAAAAAAAAAAAAAAA", "/r/short", "/r/" + tA + "x", "/r/" + tA + "/x", "/r/..%2fstate.json"} {
		x := get(t, ta.pageURL, p)
		eq(t, x.status, 404, p)
		match(t, x.body, `This link is not valid, or it has expired\.`)
	}
}

func TestButtonsInARoom(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	o := ok(t, ta, "ask", map[string]any{"to": "#team/agents", "approvers": []any{"alice"}, "title": "Merge?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL)})
	eq(t, o.CanAnswer, []string{"alice"})
	eq(t, entryKeys(o.Sent, "channel", "status"), []string{"telegram/sent", "ntfy/sent"})
	m := f.tg.Of("sendMessage")[0]
	eq(t, m.Body["message_thread_id"], 15)
	// The room's ntfy topic: the question, no token of anyone's.
	n := f.ntfy.Messages()[0]
	eq(t, J(n, "click"), nil)
	eq(t, J(n, "actions"), nil)
	// bob is a person of the preset, not an approver; 999 is no one.
	answer := func(id string) map[string]any {
		t.Helper()
		until(t, "the answer to "+id, func() bool { return answerOf(f, id) != nil })
		return answerOf(f, id)
	}
	b := f.tg.Press(1002, -1009, 100, "a:"+o.ID+":0")
	eq(t, answer(b), map[string]any{"callback_query_id": b, "text": "You cannot answer this question.", "show_alert": true})
	x := f.tg.Press(999, -1009, 100, "a:"+o.ID+":1")
	eq(t, answer(x), map[string]any{"callback_query_id": x, "text": "You cannot answer this question.", "show_alert": true})
	// A button's data for a question not of this message, or made up: not
	// found.
	y := f.tg.Press(1001, -1009, 4242, "a:"+o.ID+":0")
	eq(t, answer(y)["text"], "This link is not valid, or it has expired.")
	eq(t, ta.question(o.ID).Status, "open")
	check(t, ta.logs.some(func(l string) bool {
		return strings.HasPrefix(l, "telegram: a press by someone the question does not allow") && strings.Contains(l, `"user_id":1002`)
	}))
	// alice's press decides.
	a := f.tg.Press(1001, -1009, 100, "a:"+o.ID+":0")
	eq(t, answer(a), map[string]any{"callback_query_id": a, "text": "Recorded: sì. Thank you.", "show_alert": false})
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	body := f.gs.Resumes()[0].Body
	body["at"] = "-"
	eq(t, body, map[string]any{"choice": "sì", "choices": map[string]any{"sì": true, "no": false}, "by": "alice", "channel": "telegram", "at": "-"})
	until(t, "the outcome", func() bool { return len(f.tg.Of("editMessageReplyMarkup")) == 1 })
	eq(t, f.tg.Of("editMessageReplyMarkup")[0].Body, map[string]any{"chat_id": -1009, "message_id": 100, "reply_markup": map[string]any{"inline_keyboard": []any{[]any{map[string]any{"text": "sì: alice", "callback_data": "d:" + o.ID}}}}})
	// A second press, of the old buttons or of the outcome: already
	// decided.
	a2 := f.tg.Press(1001, -1009, 100, "a:"+o.ID+":1")
	eq(t, answer(a2), map[string]any{"callback_query_id": a2, "text": "Already decided by alice: sì.", "show_alert": true})
	d := f.tg.Press(1002, -1009, 100, "d:"+o.ID)
	eq(t, answer(d)["text"], "Already decided by alice: sì.")
	eq(t, len(f.gs.Resumes()), 1)
}

func TestExpiry(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, "limits: {expires: 1h, max_expires: 1d}\n"), appOpts{})
	no := func(args map[string]any, why string) {
		t.Helper()
		a := map[string]any{"to": "alice", "title": "x", "choices": []any{"a", "b"}, "resume_url": resumeURL(f.gs.URL)}
		for k, v := range args {
			a[k] = v
		}
		match(t, refused(t, ta, "ask", a), why)
	}
	no(map[string]any{"expires": "2d"}, `with\.expires 2d: more than the preset's 1d`)
	no(map[string]any{"expires": "soon"}, `not a duration`)
	no(map[string]any{"choices": []any{"a"}}, `must NOT have fewer than 2 items`)
	no(map[string]any{"choices": []any{"a", "b", "c", "d", "e"}}, `must NOT have more than 4 items`)
	no(map[string]any{"choices": []any{"a", "a"}}, `must NOT have duplicate items`)
	no(map[string]any{"choices": []any{"a", " \x00 "}}, `with\.choices: each one plain, not empty`)
	o := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Rilascio?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "expires": "30m"})
	exp, _ := time.Parse(time.RFC3339, o.ExpiresAt)
	eq(t, exp.UnixMilli()-ta.now(), 1800_000)
	tok := tokenOf(S(f.ntfy.Messages()[0], "click"))
	ta.addNow(1800_000)
	g := get(t, ta.pageURL, "/r/"+tok)
	eq(t, g.status, 410)
	match(t, g.body, `This question has expired\.`)
	eq(t, post(t, ta.pageURL, "/r/"+tok, "choice=0").status, 410)
	until(t, "the buttons say so", func() bool { return len(f.tg.Of("editMessageReplyMarkup")) == 1 })
	eq(t, S(f.tg.Of("editMessageReplyMarkup")[0].Body, "reply_markup", "inline_keyboard", 0, 0, "text"), "Expired")
	p := f.tg.Press(1001, 1001, 100, "a:"+o.ID+":0")
	until(t, "the press answered", func() bool { return answerOf(f, p) != nil })
	eq(t, last(f.tg.Of("answerCallbackQuery")).Body["text"], "This question has expired.")
	eq(t, len(f.gs.Resumes()), 0)
	// A day after it closed, it is forgotten: its link is as any other.
	ta.addNow(86400_000)
	ta.tick()
	check(t, ta.question(o.ID) == nil)
	eq(t, get(t, ta.pageURL, "/r/"+tok).status, 404)
}

func TestCancel(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	o := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Deploy?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL)})
	tok := tokenOf(S(f.ntfy.Messages()[0], "click"))
	c := ok(t, ta, "cancel", map[string]any{"id": o.ID}, "other")
	eq(t, c.raw, map[string]any{"canceled": false, "status": "unknown"})
	eq(t, get(t, ta.pageURL, "/r/"+tok).status, 200)
	eq(t, ok(t, ta, "cancel", map[string]any{"id": o.ID}).raw, map[string]any{"canceled": true, "status": "canceled"})
	g := get(t, ta.pageURL, "/r/"+tok)
	eq(t, g.status, 410)
	match(t, g.body, `This question was withdrawn\.`)
	until(t, "the buttons say so", func() bool { return len(f.tg.Of("editMessageReplyMarkup")) == 1 })
	eq(t, S(f.tg.Of("editMessageReplyMarkup")[0].Body, "reply_markup", "inline_keyboard", 0, 0, "text"), "Withdrawn")
	eq(t, ok(t, ta, "cancel", map[string]any{"id": o.ID}).raw, map[string]any{"canceled": false, "status": "canceled"})
	eq(t, ok(t, ta, "cancel", map[string]any{"id": strings.Repeat("a", 16)}).raw, map[string]any{"canceled": false, "status": "unknown"})
	match(t, refused(t, ta, "cancel", map[string]any{"id": "../x"}), `must match pattern`)
	// Decided, then canceled: it stays decided.
	q := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Ancora?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL)})
	post(t, ta.pageURL, "/r/"+tokenOf(S(f.ntfy.Messages()[1], "click")), "choice=0")
	eq(t, ok(t, ta, "cancel", map[string]any{"id": q.ID}).raw, map[string]any{"canceled": false, "status": "decided"})
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	eq(t, len(f.gs.Resumes()), 1)
}

func TestResumeURL(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	no := func(u, why string, run ...string) {
		t.Helper()
		r := "r1"
		if len(run) > 0 {
			r = run[0]
		}
		match(t, refused(t, ta, "ask", map[string]any{"to": "alice", "title": "x", "choices": []any{"a", "b"}, "resume_url": u}, "demo", r), why)
	}
	no("https://evil.example/api/v1/runs/r1/resume?key=k", `not an address of gosidian's`)
	no(strings.Replace(f.gs.URL, "127.0.0.1", "localhost", 1)+"/api/v1/runs/r1/resume?key=k", `not an address of gosidian's`)
	no(f.gs.URL+"/api/v1/runs/r2/resume?key=k", `another run's`)
	no(f.gs.URL+"/api/v1/runs/r1/resume", `not the resume address of a run`)
	no(f.gs.URL+"/api/v1/runs/r1/cancel?key=k", `not the resume address of a run`)
	no(f.gs.URL+"/api/v1/runs/r1/resume?key=k&callback=https://evil.example", `not the resume address of a run`)
	// A path is gosidian's too; step is kept.
	f.gs.Answer(409, 503)
	o := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "x", "choices": []any{"a", "b"}, "resume_url": "/api/v1/runs/r1/resume?key=" + key + "&step=wait"})
	post(t, ta.pageURL, "/r/"+tokenOf(S(f.ntfy.Messages()[0], "click")), "choice=0")
	until(t, "the first try logged", func() bool {
		return ta.logs.some(func(l string) bool {
			return strings.HasPrefix(l, "the answer did not reach gosidian: again later") && strings.Contains(l, `"status":409`)
		})
	})
	eq(t, len(f.gs.Resumes()), 0)
	outbox := func() int { defer ta.lock()(); return len(ta.data().Outbox) }
	eq(t, outbox(), 1)
	// The resume's key is not in the log.
	check(t, !strings.Contains(ta.logs.joined(), key))
	ta.addNow(2_000)
	ta.tick()
	eq(t, len(f.gs.Resumes()), 0, "503: again later")
	ta.addNow(4_000)
	ta.tick()
	eq(t, len(f.gs.Resumes()), 1)
	r := f.gs.Resumes()[0]
	eq(t, []any{r.Run, *r.Step, r.Body["choice"]}, []any{"r1", "wait", "a"})
	eq(t, outbox(), 0)
	check(t, ta.logs.some(func(l string) bool { return strings.HasPrefix(l, "run resumed") && strings.Contains(l, o.ID) }))
	// A run that no longer waits (404): given up at once.
	f.gs.Answer(404)
	ok(t, ta, "ask", map[string]any{"to": "alice", "title": "y", "choices": []any{"a", "b"}, "resume_url": resumeURL(f.gs.URL)})
	post(t, ta.pageURL, "/r/"+tokenOf(S(f.ntfy.Messages()[1], "click")), "choice=1")
	until(t, "the 404 logged", func() bool {
		return ta.logs.some(func(l string) bool { return strings.HasPrefix(l, "the run no longer waits for this answer") })
	})
	eq(t, outbox(), 0)

	// Without gosidian_url, there is nowhere to hand an answer.
	g := newFakes(t)
	u := startApp(t, parse(t, regexp.MustCompile(`gosidian_url: .*\n`).ReplaceAllString(presetText(t, g, ""), "")), appOpts{})
	match(t, refused(t, u, "ask", map[string]any{"to": "alice", "title": "x", "choices": []any{"a", "b"}, "resume_url": "/api/v1/runs/r1/resume?key=k"}), `the preset names no gosidian_url \(nor gosidian_api\)`)
}

func TestWhoCanAnswer(t *testing.T) {
	f := newFakes(t)
	p := parse(t, strings.Replace(presetText(t, f, ""), "dave: {email: dave@example.com}", `dave: {email: dave@example.com, quiet: "22:00-07:00"}`, 1))
	ta := startApp(t, p, appOpts{now: at("23:00")})
	q := func(args map[string]any) map[string]any {
		a := map[string]any{"title": "x", "choices": []any{"a", "b"}, "resume_url": resumeURL(f.gs.URL)}
		for k, v := range args {
			a[k] = v
		}
		return a
	}
	match(t, refused(t, ta, "ask", q(map[string]any{"to": "#team"})), `a question to rooms names who may answer it`)
	match(t, refused(t, ta, "ask", q(map[string]any{"to": "#alerts", "approvers": []any{"alice"}})), `no one can answer: alice would need`)
	match(t, refused(t, ta, "ask", q(map[string]any{"to": "#team", "approvers": []any{"dave"}})), `no one can answer: dave`)
	match(t, refused(t, ta, "ask", q(map[string]any{"to": "#team", "approvers": []any{"zed"}})), `with\.approvers: "zed" is not a person or a group`)
	// A group as approvers.
	g := ok(t, ta, "ask", q(map[string]any{"to": "#team", "approvers": []any{"@ops", "dave"}}))
	eq(t, g.Approvers, []string{"alice", "bob", "dave"})
	eq(t, g.CanAnswer, []string{"alice", "bob"})
	// A person in to who is not an approver: the question, no buttons, no
	// link.
	ok(t, ta, "ask", q(map[string]any{"to": []any{"alice", "bob"}, "approvers": []any{"alice"}, "channels": []any{"telegram", "ntfy"}}))
	toBob := tgTo(f, "sendMessage", 1002)[0].Body
	eq(t, J(toBob, "reply_markup"), nil)
	eq(t, J(ntfyBy(f, "bob-topic")[0], "click"), nil)
	// dave is quiet: a normal question waits (high too), an urgent one
	// goes.
	h := ok(t, ta, "ask", q(map[string]any{"to": "dave", "priority": "high", "title": "Più tardi"}))
	eq(t, h.Sent, []entry{{To: "dave", Channel: "email", Status: "held"}})
	eq(t, h.CanAnswer, []string{"dave"})
	u := ok(t, ta, "ask", q(map[string]any{"to": "dave", "priority": "urgent", "title": "Subito"}))
	eq(t, u.Sent, []entry{{To: "dave", Channel: "email", Status: "sent"}})
	until(t, "the urgent mail", func() bool { return len(mailsTo(f, "dave@example.com")) > 0 })
	eq(t, len(mailsTo(f, "dave@example.com")), 1)
	// At the end of quiet hours: the held question, with dave's link.
	ta.setNow(at("07:00", "2026-10-21"))
	ta.tick()
	until(t, "the held question", func() bool { return len(mailsTo(f, "dave@example.com")) == 2 })
	mail := mailsTo(f, "dave@example.com")[1]
	eq(t, words(headersOf(mail)["subject"]), "[high] Più tardi")
	tok := tokenOf(textOf(mail))
	eq(t, post(t, ta.pageURL, "/r/"+tok, "choice=0").status, 200)
	until(t, "the resume", func() bool {
		for _, r := range f.gs.Resumes() {
			if r.Body["by"] == "dave" {
				return true
			}
		}
		return false
	})
}

var _ = fake.PNG

// TestAnswerWaitsForTheRun: an answer is tried until the question's wait is
// over, as long as the run does not wait for it yet (409), not a number of
// times.
func TestAnswerWaitsForTheRun(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	busy := make([]int, 60)
	for i := range busy {
		busy[i] = 409
	}
	f.gs.Answer(busy...)
	o := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Merge?", "choices": []any{"yes", "no"}, "resume_url": resumeURL(f.gs.URL)})
	eq(t, post(t, ta.pageURL, "/r/"+tokenOf(S(ntfyBy(f, "alice-topic")[0], "click")), "choice=0").status, 200)
	until(t, "the first try logged", func() bool {
		return ta.logs.some(func(l string) bool { return strings.HasPrefix(l, "the answer did not reach gosidian: again later") })
	})
	// Five hours of a run that does something else first.
	for i := 0; i < 60; i++ {
		ta.addNow(300_000)
		ta.tick()
	}
	eq(t, len(f.gs.Resumes()), 1)
	func() { defer ta.lock()(); eq(t, len(ta.data().Outbox), 0) }()
	eq(t, ta.question(o.ID).Status, "decided")
}
