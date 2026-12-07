package main

// The questions of the ask node: a choice of 2 to 4, put to people (or to
// a room, where its approvers answer), until it expires. Telegram's buttons
// count only a press of a person allowed, by the user id of the preset; on
// ntfy and email a person gets a link to the reply page with a token of
// their own (128 bits, one a person and question, kept as a hash). The
// first valid answer decides: the plugin POSTs it to the run's resume_url
// (gosidian's, at gosidian_api), trying again while gosidian is not there
// or the run does not wait yet; every other answer finds it decided.

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// keepClosed: what stays of a question once it is closed: its page
	// says how it ended.
	keepClosed    = int64(86400_000)
	resumeTimeout = 15 * time.Second
	maxAttempts   = 40
)

// isoTime is Date.prototype.toISOString.
func isoTime(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z")
}

// questionOutgoing is what a destination gets of a question: a person who
// may answer, a link with their own token when a channel of theirs needs
// it; Telegram's buttons in a room and for a person who may answer. Its
// image is the node's (image), or, for a question held, the one kept on
// the volume. Locked.
func (e *Env) questionOutgoing(q *Question, d Dest, only []string, image *Image) Outgoing {
	buttons := e.Telegram != nil && e.Telegram.Polling()
	may := d.Kind == "room" || contains(q.Allowed, d.Person.Name)
	answerURL := ""
	if d.Kind == "person" && may && e.Preset.PublicURL != "" {
		chans := e.channelsOf(d, only)
		if contains(chans, "ntfy") || contains(chans, "email") || (contains(chans, "telegram") && !buttons) {
			answerURL = e.Preset.PublicURL + "/r/" + e.Store.Token(q, d.Person.Name)
		}
	}
	img := image
	if img == nil && q.Image != nil {
		img = e.Store.Image(q.Image)
		if img == nil {
			e.Log("the image of a held question is not on the volume: it goes without", "question", q.ID, "to", d.Key)
		}
	}
	return Outgoing{Title: q.Title, Text: q.Text, Link: q.Link, Priority: q.Priority,
		Question: &OutQuestion{ID: q.ID, Choices: q.Choices, AnswerURL: answerURL, Buttons: buttons && may}, Image: img}
}

// answerers are the people of a question who have a way to answer it: a
// channel of their own that carries their link or the buttons, or a room's
// Telegram where their user id is known. Locked.
func (e *Env) answerers(q *Question, dests []Dest, only []string) []string {
	buttons := e.Telegram != nil && e.Telegram.Polling()
	roomTelegram := false
	for _, d := range dests {
		if d.Kind == "room" && contains(e.channelsOf(d, only), "telegram") {
			roomTelegram = true
		}
	}
	out := []string{}
	for _, name := range q.Allowed {
		p, _ := e.Preset.People.Get(name)
		var own *Dest
		for i := range dests {
			if dests[i].Kind == "person" && dests[i].Person.Name == name {
				own = &dests[i]
				break
			}
		}
		if own != nil {
			chans := e.channelsOf(*own, only)
			if contains(chans, "telegram") && (buttons || e.Preset.PublicURL != "") {
				out = append(out, name)
				continue
			}
			if (contains(chans, "ntfy") || contains(chans, "email")) && e.Preset.PublicURL != "" {
				out = append(out, name)
				continue
			}
		}
		if buttons && roomTelegram && p != nil && p.Telegram != nil {
			out = append(out, name)
		}
	}
	return out
}

func (e *Env) outcomeText(q *Question) string {
	switch q.Status {
	case "decided":
		return fill(e.Preset.S("outcome"), map[string]string{"choice": q.Decision.Choice, "person": q.Decision.By})
	case "expired":
		return e.Preset.S("outcome_expired")
	case "canceled":
		return e.Preset.S("outcome_withdrawn")
	}
	return ""
}

// statusText is what a person who answers a question no longer open reads.
func (e *Env) statusText(q *Question) string {
	switch q.Status {
	case "decided":
		return fill(e.Preset.S("decided"), map[string]string{"person": q.Decision.By, "choice": q.Decision.Choice})
	case "expired":
		return e.Preset.S("expired")
	case "canceled":
		return e.Preset.S("withdrawn")
	}
	return ""
}

// buttonsOutcome turns the Telegram buttons of a closed question into its
// outcome, in the background. Locked.
func (e *Env) buttonsOutcome(q *Question) {
	tg := e.Telegram
	if tg == nil || len(q.Telegram) == 0 {
		return
	}
	label := e.outcomeText(q)
	refs := append([]TelegramRef(nil), q.Telegram...)
	id := q.ID
	e.later(func() {
		var wg sync.WaitGroup
		for _, ref := range refs {
			wg.Add(1)
			go func(ref TelegramRef) {
				defer wg.Done()
				tg.Outcome(ref, id, label)
			}(ref)
		}
		wg.Wait()
	})
}

// closeQuestion ends a question that is open: expired or withdrawn.
// Locked.
func (e *Env) closeQuestion(q *Question, status string) {
	now := e.Now()
	q.Status = status
	q.Closed = &now
	e.Store.Data.Held = filterHeld(e.Store.Data.Held, func(h *Held) bool { return h.Question != q.ID })
	e.save()
	msg := "question withdrawn"
	if status == "expired" {
		msg = "question expired"
	}
	e.Log(msg, "question", q.ID, "project", q.Project)
	e.buttonsOutcome(q)
}

// outcome is what an answer found: decided with choice, or a question
// closed (its status, and what to tell the person).
type outcome struct {
	ok     bool
	choice string
	status string
	text   string
}

// decide records the first valid answer and hands it to gosidian; a
// question closed (decided, expired, withdrawn) says how. Locked.
func (e *Env) decide(q *Question, person string, index int, channel string) outcome {
	if q.Status == "open" && q.Expires <= e.Now() {
		e.closeQuestion(q, "expired")
	}
	if q.Status != "open" {
		return outcome{status: q.Status, text: e.statusText(q)}
	}
	if !contains(q.Allowed, person) || index < 0 || index >= len(q.Choices) {
		return outcome{status: q.Status, text: e.Preset.S("not_allowed")}
	}
	now := e.Now()
	choice := q.Choices[index]
	q.Status = "decided"
	q.Decision = &Decision{Choice: choice, Index: index, By: person, Channel: channel, At: now}
	q.Closed = &now
	e.Store.Data.Held = filterHeld(e.Store.Data.Held, func(h *Held) bool { return h.Question != q.ID })
	choices := NewObj()
	for i, c := range q.Choices {
		choices.Set(c, i == index)
	}
	body := jsJSON(NewObj("choice", choice, "choices", choices, "by", person, "channel", channel, "at", isoTime(now)))
	r := &Resume{Question: q.ID, Body: body, Attempts: 0, Next: now}
	e.Store.Data.Outbox = append(e.Store.Data.Outbox, r)
	e.save()
	e.Log("question decided", "question", q.ID, "project", q.Project, "run", q.Run, "choice", choice, "by", person, "channel", channel)
	e.buttonsOutcome(q)
	e.later(func() { e.resume(r) })
	return outcome{ok: true, choice: choice}
}

// resumeWhy says why a POST to gosidian failed, as fetch's cause.
func resumeWhy(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "TimeoutError"
	}
	if errors.Is(err, context.Canceled) {
		return "AbortError"
	}
	switch c := causeOf(err); c {
	case "timed out", "canceled", "the network failed", "unexpected redirect":
		return "TypeError"
	default:
		return c
	}
}

// resume POSTs an answer to gosidian. 2xx: done. 404: the run no longer
// waits (it ended, it was canceled), done. 409: no step waits yet, or more
// than one does: again later, as for a server that is not there; another
// 4xx: done, logged. It stops trying when the question's wait is over.
// Unlocked.
func (e *Env) resume(r *Resume) {
	e.mu.Lock()
	if e.sending[r] {
		e.mu.Unlock()
		return
	}
	e.sending[r] = true
	defer func() {
		delete(e.sending, r)
		e.mu.Unlock()
	}()
	drop := func(msg string, kv ...any) {
		e.Store.Data.Outbox = removeResume(e.Store.Data.Outbox, r)
		e.save()
		e.Log(msg, append([]any{"question", r.Question}, kv...)...)
	}
	q := e.Store.Data.Questions[r.Question]
	if q == nil {
		drop("an answer for a question no longer kept: dropped")
		return
	}
	target, body := q.Resume, r.Body
	e.mu.Unlock()
	status, why := postAnswer(e.HTTP, target, body)
	e.mu.Lock()
	switch {
	case status >= 200 && status < 300:
		drop("run resumed", "run", q.Run)
		return
	case status == 404:
		drop("the run no longer waits for this answer", "run", q.Run, "status", status)
		return
	case status != 0 && status != 409 && status != 429 && status < 500:
		drop("gosidian refused the answer", "run", q.Run, "status", status, "error", why)
		return
	}
	var st any
	if status != 0 {
		st = status
	}
	r.Attempts++
	now := e.Now()
	if r.Attempts >= maxAttempts || now > q.Expires {
		drop("the answer did not reach gosidian: given up", "run", q.Run, "status", st, "error", why, "attempts", r.Attempts)
		return
	}
	r.Next = now + int64(math.Min(math.Pow(2, float64(r.Attempts)), 300))*1000
	e.save()
	e.Log("the answer did not reach gosidian: again later", "question", q.ID, "run", q.Run, "status", st, "error", why, "attempts", r.Attempts)
}

func removeResume(list []*Resume, r *Resume) []*Resume {
	out := []*Resume{}
	for _, x := range list {
		if x != r {
			out = append(out, x)
		}
	}
	return out
}

// postAnswer POSTs an answer: the status (0: none came) and what gosidian
// said, or why nothing came.
func postAnswer(client *http.Client, target, body string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), resumeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		return 0, "TypeError"
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, resumeWhy(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, redact(sliceUnits(strings.ToValidUTF8(string(b), "\uFFFD"), 200))
}

// sweep expires the questions past their wait, forgets the closed ones a
// day after, and tries again the answers due. Locked.
func (e *Env) sweep() {
	now := e.Now()
	data := e.Store.Data
	ids := make([]string, 0, len(data.Questions))
	for id := range data.Questions {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := data.Questions[ids[i]], data.Questions[ids[j]]
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		q := data.Questions[id]
		if q == nil {
			continue
		}
		closed := q.Expires
		if q.Closed != nil {
			closed = *q.Closed
		}
		if q.Status == "open" && q.Expires <= now {
			e.closeQuestion(q, "expired")
		} else if q.Status != "open" && closed+keepClosed <= now && !inOutbox(data.Outbox, q.ID) {
			e.Store.Forget(q.ID)
			e.save()
		}
	}
	for _, r := range append([]*Resume(nil), data.Outbox...) {
		if r.Next <= now {
			e.mu.Unlock()
			e.resume(r)
			e.mu.Lock()
		}
	}
}

func inOutbox(list []*Resume, id string) bool {
	for _, r := range list {
		if r.Question == id {
			return true
		}
	}
	return false
}

// CallbackQuery is a press of a button on Telegram.
type CallbackQuery struct {
	ID   any
	From float64
	// Message: the message the button is on.
	Chat      float64
	MessageID float64
	HasMsg    bool
	Data      string
}

var callbackData = regexp.MustCompile(`^([ad]):([a-z2-7]{16})(?::([0-3]))?$`)

// onCallback takes a press of a question's button on Telegram. Only a
// person the question allows counts, known by the user id Telegram gives
// (no one can send another's); the others get an alert, "you cannot
// answer". A press on a question closed says how it ended. Unlocked.
func (e *Env) onCallback(cq CallbackQuery) {
	tg := e.Telegram
	e.mu.Lock()
	s := e.Preset
	m := callbackData.FindStringSubmatch(cq.Data)
	var q *Question
	if m != nil {
		q = e.Store.Data.Questions[m[2]]
	}
	fromMessage := false
	if q != nil && cq.HasMsg {
		for _, t := range q.Telegram {
			if float64(t.Chat) == cq.Chat && float64(t.MessageID) == cq.MessageID {
				fromMessage = true
			}
		}
	}
	answer := func(text string, alert bool) {
		e.mu.Unlock()
		tg.AnswerCallback(cq.ID, text, alert)
	}
	if m == nil || q == nil || !fromMessage {
		answer(s.S("not_found"), true)
		return
	}
	if q.Status == "open" && q.Expires <= e.Now() {
		e.closeQuestion(q, "expired")
	}
	if q.Status != "open" {
		answer(e.statusText(q), true)
		return
	}
	if m[1] != "a" || m[3] == "" {
		answer("", false)
		return
	}
	person := ""
	for _, n := range q.Allowed {
		if p, ok := s.People.Get(n); ok && p.Telegram != nil && float64(*p.Telegram) == cq.From {
			person = n
			break
		}
	}
	if person == "" {
		e.Log("telegram: a press by someone the question does not allow", "question", q.ID, "user_id", cq.From)
		answer(s.S("not_allowed"), true)
		return
	}
	idx, _ := strconv.Atoi(m[3])
	r := e.decide(q, person, idx, "telegram")
	if r.ok {
		answer(fill(s.S("recorded"), map[string]string{"choice": r.choice}), false)
	} else {
		answer(r.text, true)
	}
}

// cancelQuestion withdraws a question of the project: its tokens die, its
// buttons say so. Another project's is as one that is not there. Locked.
func (e *Env) cancelQuestion(id, project string) (bool, string) {
	q := e.Store.Data.Questions[id]
	if q == nil || q.Project != project {
		return false, "unknown"
	}
	if q.Status != "open" {
		return false, q.Status
	}
	e.closeQuestion(q, "canceled")
	return true, "canceled"
}
