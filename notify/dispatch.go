package main

// How a message reaches its destinations: the names of a node made into
// people and rooms of the preset (an unknown one refused), each one's
// channels, its quiet hours (low and normal held, then one digest; high and
// urgent pass), the grouping of a key (the same key within group_window
// counted, not sent, and one message at the window's end with the count),
// the hourly caps of a person, a room and a channel. Each send gives an
// entry per destination and channel: sent, held, grouped or failed; with an
// image, whether it went (or will) with the message.
//
// The state is guarded by Env.mu. A function that says "locked" runs with
// it held, and lets it go only while it waits on the network, as the
// plugin did when it was one thread of JavaScript: what it decides before
// a send (the caps, a grouping window, a token) is decided before any
// other call goes on.

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Env is what the nodes, the reply page and the ticker share.
type Env struct {
	mu       sync.Mutex
	Preset   *Preset
	Store    *Store
	Channels map[string]Channel
	Telegram *Telegram
	logf     func(msg string, kv ...any)
	Now      func() int64
	// HTTP fetches from gosidian: no redirect.
	HTTP *http.Client
	// bg holds the work a node or a press left running (an answer to
	// gosidian, buttons to change): close waits for it.
	bg      sync.WaitGroup
	sending map[*Resume]bool
}

// Log writes a line of the plugin's log; kv are its fields, in order.
func (e *Env) Log(msg string, kv ...any) { e.logf(msg, kv...) }

// later runs work in the background, kept until it ends.
func (e *Env) later(fn func()) {
	e.bg.Add(1)
	go func() {
		defer e.bg.Done()
		fn()
	}()
}

// save writes the state; a failure is logged (JavaScript threw, and the
// call failed: here the call goes on, the state in memory is right).
func (e *Env) save() {
	if err := e.Store.Save(); err != nil {
		e.Log("the state was not written", "error", err.Error())
	}
}

// Entry is what became of a message for a destination on a channel.
type Entry struct {
	To      string
	Channel string // "": none (null)
	Status  string // sent, held, grouped, failed
	Error   string
	// Image, for a node with one: sent with the message; dropped (the
	// message went, or will, without it: Note says why); held, kept for
	// when the held question goes.
	Image string
	Note  string
	// again: the send failed, and a later one may work.
	again bool
}

func (en Entry) toJS() any {
	o := NewObj("to", en.To)
	if en.Channel == "" {
		o.Set("channel", nil)
	} else {
		o.Set("channel", en.Channel)
	}
	o.Set("status", en.Status)
	if en.Error != "" {
		o.Set("error", en.Error)
	}
	if en.Image != "" {
		o.Set("image", en.Image)
	}
	if en.Note != "" {
		o.Set("note", en.Note)
	}
	return o
}

func entriesJS(entries []Entry) []any {
	out := make([]any, len(entries))
	for i, en := range entries {
		out[i] = en.toJS()
	}
	return out
}

const hour = int64(3600_000)

var rank = map[string]int{"low": 0, "normal": 1, "high": 2, "urgent": 3}

// --- the destinations ---

// destOf finds a destination of the preset by the name a node gives: a
// person (alice), a room (#team) or a room's topic (#team/releases). A
// group (@ops) is its people, see resolve. Locked: the topics the bot made
// are in the state.
func (e *Env) destOf(name string) (Dest, string) {
	p := e.Preset
	if strings.HasPrefix(name, "#") {
		slash := strings.IndexByte(name, '/')
		room := name[1:]
		if slash >= 0 {
			room = name[1:slash]
		}
		r, ok := p.Rooms.Get(room)
		if !ok {
			return Dest{}, jsString(name) + ": no room " + room + " in the preset"
		}
		if slash < 0 {
			return Dest{Kind: "room", Key: "#" + room, Room: r}, ""
		}
		t, why := topicName(name[slash+1:])
		if why != "" {
			return Dest{}, jsString(name) + ": " + why
		}
		k := strings.ToLower(t)
		made := e.Store.Data.Topics[room][k]
		known := (r.Telegram != nil && (r.Telegram.Topics.Has(k) || r.Telegram.AutoTopics || made != nil)) ||
			(r.Ntfy != nil && r.Ntfy.Topics.Has(k))
		if !known {
			return Dest{}, jsString(name) + ": the room " + room + " has no topic " + t + " (its topics, or auto_topics, are the preset's)"
		}
		shown := t
		if r.Telegram != nil {
			if n, ok := r.Telegram.Names[k]; ok {
				shown = n
			} else if made != nil {
				shown = made.Name
			}
		} else if made != nil {
			shown = made.Name
		}
		return Dest{Kind: "room", Key: "#" + room + "/" + shown, Room: r, Topic: shown}, ""
	}
	if person, ok := p.People.Get(name); ok {
		return Dest{Kind: "person", Key: name, Person: person}, ""
	}
	return Dest{}, jsString(name) + " is not a person, a group (@name) or a room (#name, #name/topic) of the preset"
}

// resolve makes the names of a node's to into destinations, each once; a
// name the preset does not have refuses the call, before anything is sent.
// Locked.
func (e *Env) resolve(to []string, what string) ([]Dest, error) {
	dests, _, err := e.resolveSkipping(to, what, false)
	return dests, err
}

// resolveSkipping is resolve; with skip, a person or a group the preset
// does not have is left out, and named in skipped, instead of refusing
// the call. A room, a topic or an address is refused all the same: a
// pipeline names those itself. Locked.
func (e *Env) resolveSkipping(to []string, what string, skip bool) ([]Dest, []string, error) {
	var skipped []string
	var keys []string
	out := map[string]Dest{}
	put := func(d Dest) {
		if _, ok := out[d.Key]; !ok {
			keys = append(keys, d.Key)
		}
		out[d.Key] = d
	}
	var bad []string
	for _, raw := range to {
		name := jsTrim(raw)
		if strings.HasPrefix(name, "@") {
			g := name[1:]
			members, ok := e.Preset.Groups.Get(g)
			if !ok {
				if skip && validName(g) {
					skipped = append(skipped, name)
					continue
				}
				bad = append(bad, jsString(name)+": no group "+g+" in the preset")
				continue
			}
			for _, m := range members {
				person, _ := e.Preset.People.Get(m)
				put(Dest{Kind: "person", Key: m, Person: person})
			}
			continue
		}
		d, why := e.destOf(name)
		if why != "" {
			if skip && validName(name) && !e.Preset.People.Has(name) {
				skipped = append(skipped, name)
				continue
			}
			bad = append(bad, why)
			continue
		}
		put(d)
	}
	if len(bad) > 0 {
		return nil, nil, nodeErrorf("%s: %s. A node names the preset's destinations, never an address", what, strings.Join(bad, "; "))
	}
	dests := make([]Dest, len(keys))
	for i, k := range keys {
		dests[i] = out[k]
	}
	return dests, skipped, nil
}

// validName says whether a name of to could be a person's of a preset
// (an account's name), not an address, a chat's id or a room: the only
// names skip_unknown leaves out.
func validName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case (r >= '0' && r <= '9') || r == '-' || r == '.':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// people are the names of a node's approvers, groups made into people.
func (e *Env) people(names []string, what string) ([]string, error) {
	var out []string
	add := func(n string) {
		if !contains(out, n) {
			out = append(out, n)
		}
	}
	for _, raw := range names {
		name := jsTrim(raw)
		if strings.HasPrefix(name, "@") {
			if members, ok := e.Preset.Groups.Get(name[1:]); ok {
				for _, m := range members {
					add(m)
				}
				continue
			}
		}
		if e.Preset.People.Has(name) {
			add(name)
			continue
		}
		return nil, nodeErrorf("%s: %s is not a person or a group (@name) of the preset", what, jsString(name))
	}
	return out, nil
}

// channelsOf are the channels a destination is reached on: its own, among
// the preset's, within the node's channels when it names some (only nil:
// all).
func (e *Env) channelsOf(d Dest, only []string) []string {
	var out []string
	for _, c := range channelNames {
		ch, ok := e.Channels[c]
		if ok && ch.Reaches(d) && (only == nil || contains(only, c)) {
			out = append(out, c)
		}
	}
	return out
}

// --- quiet hours ---

// minuteOf is the minute of the day at t in a time zone.
func minuteOf(t int64, loc *time.Location) int {
	x := time.UnixMilli(t).In(loc)
	return x.Hour()*60 + x.Minute()
}

func inQuiet(q *Quiet, t int64, loc *time.Location) bool {
	if q == nil {
		return false
	}
	m := minuteOf(t, loc)
	if q.From < q.To {
		return m >= q.From && m < q.To
	}
	return m >= q.From || m < q.To
}

func quietOf(d Dest) *Quiet {
	if d.Kind == "person" {
		return d.Person.Quiet
	}
	return d.Room.Quiet
}

// clock says a time as hours and minutes in the preset's time zone.
func clock(t int64, loc *time.Location) string {
	m := minuteOf(t, loc)
	return pad2(m/60) + ":" + pad2(m%60)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// --- the hourly caps ---

func scopeOf(d Dest) (string, string) {
	if d.Kind == "person" {
		return "person:" + d.Person.Name, "person"
	}
	return "room:" + d.Room.Name, "room"
}

// reserve counts a message against the caps of its destination and its
// channel, or says which cap it is over; unreserve gives the count back
// when the send fails. Locked.
func (e *Env) reserve(d Dest, c string, system bool) string {
	now := e.Now()
	rates := e.Store.Data.Rates
	key, capName := scopeOf(d)
	perHour := e.Preset.Limits.PerHour
	cap1 := perHour.Person
	if capName == "room" {
		cap1 = perHour.Room
	}
	who := d.Key
	if d.Kind == "room" {
		who = "the room #" + d.Room.Name
	}
	scopes := []struct {
		key  string
		cap  int
		what string
	}{
		{key, cap1, who + " (limits.per_hour." + capName + ")"},
		{"channel:" + c, perHour.Channel, c + " (limits.per_hour.channel)"},
	}
	for _, s := range scopes {
		kept := []int64{}
		for _, t := range rates[s.key] {
			if t > now-hour {
				kept = append(kept, t)
			}
		}
		rates[s.key] = kept
	}
	if !system {
		for _, s := range scopes {
			if len(rates[s.key]) >= s.cap {
				return "over the cap of " + itoa(s.cap) + " messages an hour for " + s.what
			}
		}
	}
	for _, s := range scopes {
		rates[s.key] = append(rates[s.key], now)
	}
	return ""
}

func (e *Env) unreserve(d Dest, c string) {
	key, _ := scopeOf(d)
	for _, k := range []string{key, "channel:" + c} {
		if r := e.Store.Data.Rates[k]; len(r) > 0 {
			e.Store.Data.Rates[k] = r[:len(r)-1]
		}
	}
}

// --- sending ---

// slot is the send of a message to a destination on one channel.
type slot struct {
	c     string
	entry *Entry // decided before the send: over a cap
	sent  Sent
	err   error
}

// prepare counts the sends of a message against the caps. Locked.
func (e *Env) prepare(d Dest, chans []string, system bool) []*slot {
	slots := make([]*slot, len(chans))
	for i, c := range chans {
		s := &slot{c: c}
		if over := e.reserve(d, c, system); over != "" {
			s.entry = &Entry{To: d.Key, Channel: c, Status: "failed", Error: over}
		}
		slots[i] = s
	}
	return slots
}

// start sends a destination's slots, each in its own goroutine. Unlocked.
func (e *Env) start(ctx context.Context, d Dest, out Outgoing, slots []*slot, wg *sync.WaitGroup) {
	for _, s := range slots {
		if s.entry != nil {
			continue
		}
		wg.Add(1)
		go func(s *slot) {
			defer wg.Done()
			o := out
			o.Dest = d
			s.sent, s.err = e.Channels[s.c].Send(ctx, o)
		}(s)
	}
}

// finish makes the entries of a destination's slots, once they are sent.
// Locked.
func (e *Env) finish(d Dest, out Outgoing, slots []*slot, q *Question) []Entry {
	entries := make([]Entry, 0, len(slots))
	for _, s := range slots {
		if s.entry != nil {
			entries = append(entries, *s.entry)
			continue
		}
		if s.err != nil {
			e.unreserve(d, s.c)
			msg := redact(s.err.Error())
			e.Log("a send failed", "to", d.Key, "channel", s.c, "error", msg)
			var r retryable
			later := false
			if errors.As(s.err, &r) {
				later, _ = r.retryAfter()
			}
			entries = append(entries, Entry{To: d.Key, Channel: s.c, Status: "failed", Error: msg, again: later})
			continue
		}
		if s.sent.Telegram != nil && q != nil {
			q.Telegram = append(q.Telegram, *s.sent.Telegram)
		}
		en := Entry{To: d.Key, Channel: s.c, Status: "sent"}
		if out.Image != nil {
			en.Image = s.sent.Image
			if en.Image == "" {
				en.Image = "sent"
			}
			en.Note = s.sent.Note
		}
		if s.sent.Image == "dropped" {
			var note any
			if s.sent.Note != "" {
				note = s.sent.Note
			}
			e.Log("an image not sent, the message without it", "to", d.Key, "channel", s.c, "note", note)
		}
		entries = append(entries, en)
	}
	e.save()
	return entries
}

// deliver sends one message to a destination on its channels, at once.
// Locked.
func (e *Env) deliver(ctx context.Context, d Dest, chans []string, out Outgoing, system bool, q *Question) []Entry {
	slots := e.prepare(d, chans, system)
	e.mu.Unlock()
	var wg sync.WaitGroup
	e.start(ctx, d, out, slots, &wg)
	wg.Wait()
	e.mu.Lock()
	return e.finish(d, out, slots, q)
}

// Notice is what dispatch sends.
type Notice struct {
	Msg *Msg
	// Only: the node's channels (nil: all).
	Only []string
	// Question: what goes to each destination is its own (a person's
	// token), see questions.go.
	Question *Question
	Outgoing func(d Dest) Outgoing
	// Passes: the priority that goes through quiet hours.
	Passes func(p string) bool
	// System: a digest or a count; past the caps, and not grouped.
	System bool
	// Image: the node's image, with its bytes.
	Image *Image
}

func plainOutgoing(m *Msg, image *Image) Outgoing {
	return Outgoing{Title: m.Title, Text: m.Text, Link: m.Link, Priority: m.Priority, Image: image}
}

func groupKey(m *Msg, d Dest) string {
	return jsJSON([]any{m.Project, m.Key, d.Key})
}

func union(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, x := range b {
		if !contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// dispatch sends a notice to its destinations: grouped, held or sent.
// Locked.
func (e *Env) dispatch(ctx context.Context, n Notice, dests []Dest) []Entry {
	data := e.Store.Data
	now := e.Now()
	type job struct {
		d       Dest
		entries []Entry
		slots   []*slot
		out     Outgoing
		key     string
		win     *Group
	}
	jobs := make([]*job, len(dests))
	var wg sync.WaitGroup
	for i, d := range dests {
		j := &job{d: d}
		jobs[i] = j
		chans := e.channelsOf(d, n.Only)
		if len(chans) == 0 {
			of := ""
			if n.Only != nil {
				of = " of " + strings.Join(n.Only, ", ")
			}
			j.entries = []Entry{{To: d.Key, Status: "failed", Error: d.Key + " has no channel" + of + " in the preset"}}
			continue
		}
		key := ""
		if n.Msg.Key != "" && !n.System {
			key = groupKey(n.Msg, d)
		}
		if key != "" {
			if g := data.Groups[key]; g != nil && g.Until > now {
				g.Count++
				g.Last = n.Msg
				g.Channels = union(g.Channels, chans)
				e.save()
				for _, c := range chans {
					j.entries = append(j.entries, Entry{To: d.Key, Channel: c, Status: "grouped"})
				}
				continue
			}
		}
		if inQuiet(quietOf(d), now, e.Preset.Location) && !n.Passes(n.Msg.Priority) {
			kept := e.hold(d, chans, n)
			for _, c := range chans {
				en := Entry{To: d.Key, Channel: c, Status: "held"}
				if n.Image != nil {
					switch {
					case n.Question == nil:
						en.Image, en.Note = "dropped", "held for the digest of the quiet hours, which carries no image"
					case kept:
						en.Image = "held"
					default:
						en.Image, en.Note = "dropped", "the image could not be kept on the volume: the question will go without it"
					}
				}
				j.entries = append(j.entries, en)
			}
			continue
		}
		// The key's window opens before the send, so a send of the same
		// key at the same time is grouped; nothing sent, it closes again,
		// unless another came in it meanwhile.
		if key != "" {
			j.key = key
			j.win = &Group{Dest: d.Key, Project: n.Msg.Project, Key: n.Msg.Key, Until: now + int64(e.Preset.Limits.GroupWindow*1000), Count: 0, Channels: chans}
			data.Groups[key] = j.win
		}
		if n.Outgoing != nil {
			j.out = n.Outgoing(d)
		} else {
			j.out = plainOutgoing(n.Msg, n.Image)
		}
		j.slots = e.prepare(d, chans, n.System)
	}
	e.mu.Unlock()
	for _, j := range jobs {
		if j.slots != nil {
			e.start(ctx, j.d, j.out, j.slots, &wg)
		}
	}
	wg.Wait()
	e.mu.Lock()
	var all []Entry
	for _, j := range jobs {
		if j.slots == nil {
			all = append(all, j.entries...)
			continue
		}
		entries := e.finish(j.d, j.out, j.slots, n.Question)
		if j.win != nil && data.Groups[j.key] == j.win && j.win.Count == 0 && !anySent(entries) {
			delete(data.Groups, j.key)
			e.save()
		}
		all = append(all, entries...)
	}
	return all
}

func anySent(entries []Entry) bool {
	for _, en := range entries {
		if en.Status == "sent" {
			return true
		}
	}
	return false
}

// hold keeps a notice for the end of a destination's quiet hours: the same
// key held again counts on the one held, and past limits.held the oldest
// goes. A question's image is kept on the volume, for when it goes: the
// ticket gosidian gave for it does not last the night. It says whether the
// image was kept. Locked.
func (e *Env) hold(d Dest, chans []string, n Notice) bool {
	data := e.Store.Data
	kept := false
	if n.Question != nil && n.Image != nil {
		if err := e.Store.PutImage(n.Image); err != nil {
			e.Log("the image of a held question not kept: it will go without", "to", d.Key, "question", n.Question.ID, "error", redact(err.Error()))
		} else {
			kept = true
		}
	}
	var mine []*Held
	for _, h := range data.Held {
		if h.Dest == d.Key {
			mine = append(mine, h)
		}
	}
	var same *Held
	if n.Msg.Key != "" && n.Question == nil {
		for _, h := range mine {
			if h.Msg != nil && h.Msg.Key == n.Msg.Key && h.Msg.Project == n.Msg.Project {
				same = h
				break
			}
		}
	}
	if same != nil {
		if same.Count == 0 {
			same.Count = 1
		}
		same.Count++
		same.Msg = n.Msg
		same.Channels = union(same.Channels, chans)
	} else {
		h := &Held{Dest: d.Key, Channels: chans, At: e.Now()}
		if n.Question != nil {
			h.Question = n.Question.ID
		} else {
			h.Msg = n.Msg
		}
		data.Held = append(data.Held, h)
		if len(mine)+1 > e.Preset.Limits.Held {
			oldest := mine[0]
			for _, x := range mine {
				if x.Question == "" {
					oldest = x
					break
				}
			}
			for i, x := range data.Held {
				if x == oldest {
					data.Held = append(data.Held[:i:i], data.Held[i+1:]...)
					break
				}
			}
			if data.Dropped == nil {
				data.Dropped = map[string]int{}
			}
			data.Dropped[d.Key]++
			e.Log("held: past limits.held, the oldest dropped", "to", d.Key)
		}
	}
	e.save()
	return kept
}

// --- what the ticker does: the digests and the counts ---

// digest is the one message of what a destination's quiet hours held, on
// a channel: each notice's time, title and first lines, as many as fit.
func (e *Env) digest(items []*Held, dropped int, c string) Outgoing {
	p := e.Preset
	limit := int(float64(p.Limits.Text.Of(c)) * 0.9)
	var parts []string
	used, shown := 0, 0
	priority := "low"
	for _, h := range items {
		m := h.Msg
		if rank[m.Priority] > rank[priority] {
			priority = m.Priority
		}
		first := m.Title
		if first == "" {
			first = strings.SplitN(m.Text, "\n", 2)[0]
		}
		head := clock(h.At, p.Location) + " " + first
		if h.Count > 1 {
			head += " (+" + itoa(h.Count-1) + ")"
		}
		if m.Image != nil && p.S("image") != "" {
			head += " " + p.S("image")
		}
		body := ""
		if m.Title != "" && m.Text != "" {
			ls := strings.Split(m.Text, "\n")
			if len(ls) > 3 {
				ls = ls[:3]
			}
			body = sliceUnits(strings.Join(ls, "\n"), 300)
		}
		part := strings.Join(nonEmpty(head, body, m.Link), "\n")
		size := units(part) + 2
		if c == "ntfy" {
			size = len(part) + 2
		}
		if used+size > limit && shown > 0 {
			break
		}
		parts = append(parts, part)
		used += size
		shown++
	}
	more := len(items) - shown + dropped
	if more > 0 {
		parts = append(parts, fill(p.S("more"), map[string]string{"count": itoa(more)}))
	}
	pr := "normal"
	if priority == "low" {
		pr = "low"
	}
	return Outgoing{Title: fill(p.S("digest"), map[string]string{"count": itoa(len(items) + dropped)}), Text: strings.Join(parts, "\n\n"), Link: "", Priority: pr}
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// knownDest is a destination of the state, if the preset still has it.
// Locked.
func (e *Env) knownDest(key string) (Dest, bool) {
	if strings.HasPrefix(key, "#") || e.Preset.People.Has(key) {
		d, why := e.destOf(key)
		return d, why == ""
	}
	return Dest{}, false
}

// heldTries is how many times what the quiet hours held is sent again when
// its channel is not there: 1, 2, 4… minutes after, an hour apart at most,
// so for some hours.
const heldTries = 10

// holdAgain keeps what did not go on a channel, for a later try. Locked.
func (e *Env) holdAgain(h *Held, c string) bool {
	if h.Tries >= heldTries {
		e.Log("held: not sent after many tries, dropped", "to", h.Dest, "channel", c, "tries", h.Tries)
		return false
	}
	x := *h
	x.Channels = []string{c}
	x.Next = e.Now() + min(int64(60_000)<<h.Tries, hour)
	x.Tries++
	e.Store.Data.Held = append(e.Store.Data.Held, &x)
	e.save()
	return true
}

// release sends what the quiet hours held, to each destination whose quiet
// hours are over: one digest a channel, then each question still open. What
// does not go because its channel is not there stays held, for a later try.
// Locked.
func (e *Env) release(ctx context.Context, question func(q *Question, d Dest) Outgoing) {
	data := e.Store.Data
	now := e.Now()
	var keys []string
	for _, h := range data.Held {
		if h.Next <= now && !contains(keys, h.Dest) {
			keys = append(keys, h.Dest)
		}
	}
	for _, key := range keys {
		d, ok := e.knownDest(key)
		if !ok {
			data.Held = filterHeld(data.Held, func(h *Held) bool { return h.Dest != key })
			e.Log("held for a destination the preset no longer has: dropped", "to", key)
			e.save()
			continue
		}
		if inQuiet(quietOf(d), now, e.Preset.Location) {
			continue
		}
		var items []*Held
		for _, h := range data.Held {
			if h.Dest == key && h.Next <= now {
				items = append(items, h)
			}
		}
		data.Held = filterHeld(data.Held, func(h *Held) bool { return h.Dest != key || h.Next > now })
		dropped := data.Dropped[key]
		delete(data.Dropped, key)
		e.save()
		var plain []*Held
		for _, h := range items {
			if h.Msg != nil {
				plain = append(plain, h)
			}
		}
		avail := e.channelsOf(d, nil)
		said, again := false, false
		for _, c := range channelNames {
			var its []*Held
			for _, h := range plain {
				if contains(h.Channels, c) {
					its = append(its, h)
				}
			}
			if !contains(avail, c) || len(its) == 0 {
				continue
			}
			entries := e.deliver(ctx, d, []string{c}, e.digest(its, dropped, c), true, nil)
			kv := []any{"to", key, "channel", c, "notices", len(its), "status", entries[0].Status}
			if entries[0].Error != "" {
				kv = append(kv, "error", entries[0].Error)
			}
			e.Log("digest sent", kv...)
			if !entries[0].again {
				said = true
				continue
			}
			for _, h := range its {
				again = e.holdAgain(h, c) || again
			}
		}
		// The count of those lost goes with the first digest that goes.
		if again && !said && dropped > 0 {
			if data.Dropped == nil {
				data.Dropped = map[string]int{}
			}
			data.Dropped[key] += dropped
			e.save()
		}
		for _, h := range items {
			if h.Question == "" {
				continue
			}
			q := data.Questions[h.Question]
			if q == nil || q.Status != "open" || q.Expires <= now {
				continue
			}
			var chans []string
			for _, c := range h.Channels {
				if contains(avail, c) {
					chans = append(chans, c)
				}
			}
			entries := e.deliver(ctx, d, chans, question(q, d), true, q)
			sent := []string{}
			for _, en := range entries {
				if en.Status == "sent" {
					sent = append(sent, en.Channel)
				}
				if en.again && q.Status == "open" {
					e.holdAgain(h, en.Channel)
				}
			}
			e.Log("held question sent", "to", key, "question", q.ID, "sent", sent)
		}
	}
}

func filterHeld(list []*Held, keep func(*Held) bool) []*Held {
	out := []*Held{}
	for _, h := range list {
		if keep(h) {
			out = append(out, h)
		}
	}
	return out
}

// closeGroups ends the grouping windows that are over: a key that came
// again in its window goes once more, with how many times it came. Locked.
func (e *Env) closeGroups(ctx context.Context) {
	data := e.Store.Data
	now := e.Now()
	var over []string
	for k, g := range data.Groups {
		if g.Until <= now {
			over = append(over, k)
		}
	}
	if len(over) == 0 {
		return
	}
	sort.Slice(over, func(i, j int) bool {
		a, b := data.Groups[over[i]], data.Groups[over[j]]
		if a.Until != b.Until {
			return a.Until < b.Until
		}
		return over[i] < over[j]
	})
	groups := make([]*Group, len(over))
	for i, k := range over {
		groups[i] = data.Groups[k]
		delete(data.Groups, k)
	}
	e.save()
	for _, g := range groups {
		if g.Count == 0 || g.Last == nil {
			continue
		}
		d, ok := e.knownDest(g.Dest)
		if !ok {
			continue
		}
		// The count goes without the image: the ticket of the last one is
		// gone.
		first := g.Last.Title
		if first == "" {
			first = strings.SplitN(g.Last.Text, "\n", 2)[0]
		}
		m := *g.Last
		m.Title = fill(e.Preset.S("grouped"), map[string]string{"title": first, "count": itoa(g.Count)})
		m.Key = ""
		m.Image = nil
		e.dispatch(ctx, Notice{Msg: &m, Only: g.Channels, Passes: passesHigh, System: true}, []Dest{d})
		e.Log("grouped key: its count sent", "to", g.Dest, "key", g.Key, "count", g.Count)
	}
}

func passesHigh(p string) bool { return p == "high" || p == "urgent" }

func passesUrgent(p string) bool { return p == "urgent" }

// summary counts the entries of each status.
func summary(entries []Entry) map[string]int {
	out := map[string]int{"sent": 0, "held": 0, "grouped": 0, "failed": 0}
	for _, en := range entries {
		out[en.Status]++
	}
	return out
}

func countsJS(c map[string]int) *Obj {
	return NewObj("sent", c["sent"], "held", c["held"], "grouped", c["grouped"], "failed", c["failed"])
}
