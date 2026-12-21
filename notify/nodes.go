package main

// The plugin's nodes: send, ask, cancel. Each reads the call's project from
// its _meta (gosidian/project): a question belongs to the project that asked
// it, and only that project's calls withdraw it. Their settings name the
// preset's destinations only; the text is made plain and cut; an image is
// a file of the project, which gosidian hands by reference (image.go).

import (
	"context"
	"math"
	"strings"
)

const (
	metaProject = "gosidian/project"
	metaRun     = "gosidian/run"
)

// Result is what a node gives back: its output, and a line of text.
type Result struct {
	Output *Obj
	Text   string
}

// projectOf is the call's project; a call without one is refused.
func projectOf(meta map[string]any) (string, error) {
	p, ok := meta[metaProject].(string)
	if !ok || p == "" || units(p) > 200 {
		return "", nodeErrorf("the call names no project (_meta gosidian/project): gosidian sends it with every node's call")
	}
	return p, nil
}

func runOf(meta map[string]any) *string {
	if r, ok := meta[metaRun].(string); ok && r != "" {
		return &r
	}
	return nil
}

// destinations are the names a node may give in to, for the schemas.
func destinations(p *Preset) []string {
	out := []string{}
	out = append(out, p.People.Keys()...)
	for _, g := range p.Groups.Keys() {
		out = append(out, "@"+g)
	}
	for _, name := range p.Rooms.Keys() {
		r, _ := p.Rooms.Get(name)
		out = append(out, "#"+r.Name)
		if r.Telegram != nil {
			for _, k := range r.Telegram.Topics.Keys() {
				out = append(out, "#"+r.Name+"/"+r.Telegram.Names[k])
			}
		}
		if r.Ntfy != nil {
			for _, k := range r.Ntfy.Topics.Keys() {
				if r.Telegram == nil || !telegramTopicTruthy(r.Telegram, k) {
					out = append(out, "#"+r.Name+"/"+k)
				}
			}
		}
		if r.Telegram != nil && r.Telegram.AutoTopics {
			out = append(out, "#"+r.Name+"/<topic>")
		}
	}
	return out
}

// telegramTopicTruthy is r.telegram.topics[k] in JavaScript: a thread id,
// never 0.
func telegramTopicTruthy(t *RoomTelegram, k string) bool {
	id, ok := t.Topics.Get(k)
	return ok && id != 0
}

// configured are the preset's channels.
func configured(p *Preset) []string {
	out := []string{}
	for _, c := range channelNames {
		if p.Channels.Has(c) {
			out = append(out, c)
		}
	}
	return out
}

// --- the schemas, as a pipeline writes the settings ---

func namesSchema(what string) *Obj {
	return NewObj(
		"description", what,
		"anyOf", []any{
			NewObj("type", "string", "minLength", 1.0, "maxLength", 200.0),
			NewObj("type", "array", "minItems", 1.0, "maxItems", 50.0, "items", NewObj("type", "string", "minLength", 1.0, "maxLength", 200.0)),
		},
	)
}

func toAny(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

func commonSchema(p *Preset) []any {
	list := destinations(p)
	toDesc := "People, groups (@name) or rooms (#room, #room/topic) of the preset"
	if len(list) > 0 {
		toDesc += ": " + strings.Join(list, ", ")
	}
	toDesc += ". Never an address"
	note := " (the preset's gosidian_url)"
	if p.GosidianURL != "" {
		note = " (" + p.GosidianURL + ")"
	}
	return []any{
		"to", namesSchema(toDesc),
		"title", NewObj("type", "string", "maxLength", 4000.0, "description", "Plain text on one line, cut at "+itoa(p.Limits.Title)+" characters"),
		"text", NewObj("type", "string", "maxLength", 65536.0, "description", "Plain text: no HTML or markdown is interpreted. Cut at each channel's length (Telegram "+itoa(p.Limits.Text.Telegram)+", ntfy "+itoa(p.Limits.Text.Ntfy)+" bytes, email "+itoa(p.Limits.Text.Email)+")"),
		"link", NewObj("type", "string", "maxLength", 2048.0, "description", "An http(s) address, shown with the message"),
		"note", NewObj("type", "string", "maxLength", 1024.0, "description", "A note of the project, relative to it: its link in gosidian's web UI"+note),
		"priority", NewObj("enum", toAny(priorities), "default", "normal", "description", "low (silent on Telegram), normal, high, urgent; in quiet hours low and normal wait for the digest"),
		"channels", NewObj("type", "array", "minItems", 1.0, "uniqueItems", true, "items", NewObj("enum", toAny(configured(p))), "description", "Only these of each destination's channels; default all of them"),
		// As a pipeline writes it: gosidian hands the tool a reference
		// instead.
		"image", NewObj(
			"description", "One image of the project, a vault path (an attachment, as preview.check's screenshot comes back): PNG, JPEG, WebP or GIF by its first bytes, at most "+formatBytes(p.Limits.Image)+". A photo on Telegram (the text its caption when it fits), an attachment on ntfy and email. The plugin fetches it from gosidian, by reference",
			"anyOf", []any{NewObj("type", "string", "minLength", 1.0), NewObj("type", "object", "required", []any{"path"}), NewObj("type", "array", "minItems", 1.0, "maxItems", 1.0)},
		),
		"require", NewObj("enum", []any{"any", "all"}, "default", "any", "description", "any: the node fails only when nothing went (every channel failed); all: when a channel failed"),
	}
}

func textRequired() []any {
	return []any{NewObj("required", []any{"title"}), NewObj("required", []any{"text"})}
}

// inputSchemas are the nodes' settings, as a pipeline writes them.
func inputSchemas(p *Preset) *Obj {
	sendProps := NewObj(commonSchema(p)...)
	sendProps.Set("key", NewObj("type", "string", "minLength", 1.0, "maxLength", 200.0, "description", "The same key to the same destination within "+formatDuration(p.Limits.GroupWindow)+" does not go again: it is counted, and the count goes at the window's end"))
	sendProps.Set("skip_unknown", NewObj("type", "boolean", "default", false, "description", "A person or a group of to that the preset does not have is left out, and named in skipped, instead of refusing the call: for a to the pipeline does not choose, as the people a discussion mentions. A room or an address is refused all the same"))
	askProps := NewObj(commonSchema(p)...)
	askProps.Set("choices", NewObj("type", "array", "minItems", 2.0, "maxItems", 4.0, "uniqueItems", true, "items", NewObj("type", "string", "minLength", 1.0, "maxLength", 40.0), "description", "2 to 4 choices, the first the positive one"))
	askProps.Set("resume_url", NewObj("type", "string", "minLength", 1.0, "maxLength", 2048.0, "description", "{{ run.resume_url }}: the first answer is POSTed there, {choice, choices: {<choice>: true|false}, by, channel, at}; a wait.call node waits for it"))
	askProps.Set("approvers", namesSchema("Who may answer, people or groups of the preset; default the people of to. Needed for a question to rooms only"))
	askProps.Set("expires", NewObj("type", []any{"string", "integer"}, "default", formatDuration(p.Limits.Expires), "description", "How long the question waits: seconds, or 12h, 3d; at most "+formatDuration(p.Limits.MaxExpires)+". Give the wait.call's timeout"))
	return NewObj(
		"send", NewObj("type", "object", "additionalProperties", false, "required", []any{"to"}, "anyOf", textRequired(), "properties", sendProps),
		"ask", NewObj("type", "object", "additionalProperties", false, "required", []any{"to", "choices", "resume_url"}, "anyOf", textRequired(), "properties", askProps),
		"cancel", NewObj("type", "object", "additionalProperties", false, "required", []any{"id"},
			"properties", NewObj("id", NewObj("type", "string", "pattern", idSource, "description", "The id of a question of the project, as ask gave it"))),
	)
}

func entrySchema() *Obj {
	return NewObj(
		"type", "object",
		"properties", NewObj(
			"to", NewObj("type", "string"),
			"channel", NewObj("type", []any{"string", "null"}),
			"status", NewObj("enum", []any{"sent", "held", "grouped", "failed"}),
			"error", NewObj("type", "string"),
			"image", NewObj("enum", []any{"sent", "dropped", "held"}, "description", "With an image: sent with the message; dropped, the message went (or will go) without it, note says why; held, kept for when the held question goes"),
			"note", NewObj("type", "string"),
		),
	)
}

func sentSchema() []any {
	return []any{
		"id", NewObj("type", "string"),
		"ok", NewObj("type", "boolean", "description", "Nothing failed"),
		"sent", NewObj("type", "array", "items", entrySchema(), "description", "Per destination and channel: sent, held (quiet hours), grouped (its key's window) or failed, with the error"),
		"counts", NewObj("type", "object", "properties", NewObj("sent", NewObj("type", "integer"), "held", NewObj("type", "integer"), "grouped", NewObj("type", "integer"), "failed", NewObj("type", "integer"))),
	}
}

// outputSchemas are the nodes' outputs.
func outputSchemas() *Obj {
	askProps := NewObj(sentSchema()...)
	askProps.Set("id", NewObj("type", "string", "description", "The question's id, for cancel"))
	askProps.Set("expires_at", NewObj("type", "string"))
	askProps.Set("approvers", NewObj("type", "array", "items", NewObj("type", "string")))
	askProps.Set("can_answer", NewObj("type", "array", "items", NewObj("type", "string"), "description", "The approvers with a way to answer: a link of their own, or Telegram's buttons"))
	sendProps := NewObj(sentSchema()...)
	sendProps.Set("skipped", NewObj("type", "array", "items", NewObj("type", "string"), "description", "With skip_unknown: the names of to the preset does not have, left out"))
	return NewObj(
		"send", NewObj("type", "object", "properties", sendProps),
		"ask", NewObj("type", "object", "properties", askProps),
		"cancel", NewObj("type", "object", "properties", NewObj("canceled", NewObj("type", "boolean"), "status", NewObj("enum", []any{"canceled", "decided", "expired", "unknown"}))),
	)
}

// toolSchemas are the schemas of the tools gosidian calls: an image is a
// reference by then ({name, mime, size, sha256, url}), which image.go
// reads.
func toolSchemas(p *Preset) *Obj {
	s := inputSchemas(p)
	for _, n := range []string{"send", "ask"} {
		node, _ := s.Get(n)
		props := getObj(node.(*Obj), "properties")
		img := getObj(props, "image")
		desc, _ := img.Get("description")
		props.Set("image", NewObj("description", desc))
	}
	return s
}

// settings checks a node's settings against its tool's schema, the
// defaults filled in.
func settings(schemas *Obj, node string, args any) (*Obj, error) {
	a := cloneValue(args)
	if a == nil {
		a = NewObj()
	}
	schema := getObj(schemas, node)
	if msg := validateSchema(schema, a, "with", true); msg != "" {
		return nil, nodeErrorf("%s", msg)
	}
	return a.(*Obj), nil
}

func list(v any, ok bool) []string {
	if !ok {
		return nil
	}
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, _ := e.(string)
			out = append(out, s)
		}
		return out
	}
	return nil
}

func strList(o *Obj, k string) []string {
	v, ok := o.Get(k)
	return list(v, ok)
}

var (
	dotSegment = func(path string) bool {
		for _, seg := range strings.Split(path, "/") {
			if seg == "." || seg == ".." {
				return true
			}
		}
		return false
	}
)

// noteLink is a note's address in gosidian's web UI: a path of the project
// (one that does not start with it is relative to it), .md added.
func noteLink(p *Preset, project, note string) (string, error) {
	if p.GosidianURL == "" {
		return "", nodeErrorf("with.note: the preset has no gosidian_url, the address of gosidian's web UI")
	}
	path := strings.TrimLeft(jsTrim(note), "/")
	if !strings.HasPrefix(path, project+"/") {
		path = project + "/" + path
	}
	bad := dotSegment(path) || strings.Contains(path, "//") || strings.HasSuffix(path, "/") ||
		strings.ContainsFunc(path, func(r rune) bool { return r <= 0x1f || r == 0x7f || r == '\\' })
	if bad {
		return "", nodeErrorf("with.note %s: a plain path inside the project", jsString(note))
	}
	if !strings.HasSuffix(strings.ToLower(path), ".md") {
		path += ".md"
	}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = encodeURIComponent(s)
	}
	return p.GosidianURL + "/notes/" + strings.Join(segs, "/"), nil
}

var (
	resumePath = regexpMust(`/api/v1/runs/([A-Za-z0-9_-]{1,100})/resume$`)
	hasScheme  = regexpMust(`(?i)^[a-z][a-z0-9+.-]*:`)
)

// resumeTarget checks a question's resume_url: gosidian's resume address
// ({{ run.resume_url }}) of the call's run, at gosidian_url or gosidian_api
// (or a path); the answer goes to the same address at gosidian_api.
func resumeTarget(p *Preset, v string, run *string) (string, error) {
	if p.GosidianAPI == "" {
		return "", nodeErrorf("with.resume_url: the preset names no gosidian_url (nor gosidian_api): the plugin hands an answer to gosidian only")
	}
	bad := func(why string) error { return nodeErrorf("with.resume_url: %s", why) }
	base, err := parseURL(p.GosidianAPI+"/", nil)
	if err != nil {
		return "", bad("not an address")
	}
	u, err := parseURL(v, base)
	if err != nil {
		return "", bad("not an address")
	}
	if hasScheme.MatchString(v) {
		if !contains(gosidianOrigins(p), u.origin()) || u.username != "" || u.password != "" {
			return "", bad("not an address of gosidian's (the preset's gosidian_url or gosidian_api): an answer goes to gosidian only")
		}
	}
	m := resumePath.FindStringSubmatch(u.pathname())
	params := u.searchParams()
	get := func(name string) (string, bool) {
		for _, kv := range params {
			if kv[0] == name {
				return kv[1], true
			}
		}
		return "", false
	}
	key, _ := get("key")
	onlyKnown := true
	for _, kv := range params {
		if kv[0] != "key" && kv[0] != "step" {
			onlyKnown = false
		}
	}
	if m == nil || key == "" || !onlyKnown {
		return "", bad("not the resume address of a run ({{ run.resume_url }})")
	}
	if run != nil && m[1] != *run {
		return "", bad("another run's: a question resumes the run that asks it")
	}
	out := p.GosidianAPI + "/api/v1/runs/" + m[1] + "/resume?key=" + encodeURIComponent(key)
	if step, _ := get("step"); step != "" {
		out += "&step=" + encodeURIComponent(step)
	}
	return out, nil
}

// message is what a node's settings say, made plain: the title on one line,
// cut; the text, kept up to the longest a channel takes; the link.
func message(p *Preset, s *Obj, project string) (*Msg, error) {
	t, _ := getStr(s, "title")
	x, _ := getStr(s, "text")
	title := capUnits(clean(t, false), p.Limits.Title)
	longest := max(p.Limits.Text.Telegram, p.Limits.Text.Ntfy, p.Limits.Text.Email)
	text := capUnits(clean(x, true), longest)
	if title == "" && text == "" {
		return nil, nodeErrorf("with: a title or a text, and not empty once made plain")
	}
	linkV, hasLink := getStr(s, "link")
	noteV, hasNote := getStr(s, "note")
	if hasLink && hasNote {
		return nil, nodeErrorf("with: link or note, not both")
	}
	link := ""
	if hasLink {
		if why := linkError(linkV); why != "" {
			return nil, nodeErrorf("with.link: %s", why)
		}
		u, _ := parseURL(linkV, nil)
		link = u.href()
	} else if hasNote {
		l, err := noteLink(p, project, noteV)
		if err != nil {
			return nil, err
		}
		link = l
	}
	pr, ok := getStr(s, "priority")
	if !ok {
		pr = "normal"
	}
	key, _ := getStr(s, "key")
	return &Msg{Project: project, Title: title, Text: text, Link: link, Priority: pr, Key: key}, nil
}

// verdict applies require: the error that fails the node, or "".
func verdict(entries []Entry, require string) string {
	var failed []string
	for _, en := range entries {
		if en.Status != "failed" {
			continue
		}
		ch := ""
		if en.Channel != "" {
			ch = "/" + en.Channel
		}
		failed = append(failed, en.To+ch+": "+en.Error)
	}
	what := strings.Join(failed, "; ")
	if len(failed) > 0 && len(failed) == len(entries) {
		return "nothing went: " + what
	}
	if require == "all" && len(failed) > 0 {
		return "not every channel went (require: all): " + what
	}
	return ""
}

func said(entries []Entry) string {
	c := summary(entries)
	var parts []string
	for _, k := range []string{"sent", "held", "grouped", "failed"} {
		if c[k] > 0 {
			parts = append(parts, itoa(c[k])+" "+k)
		}
	}
	out := strings.Join(parts, ", ")
	if out == "" {
		out = "nothing"
	}
	dropped := 0
	for _, en := range entries {
		if en.Image == "dropped" {
			dropped++
		}
	}
	if dropped > 0 {
		return out + "; " + itoa(dropped) + " without the image"
	}
	return out
}

func destKeys(dests []Dest) []string {
	out := make([]string, len(dests))
	for i, d := range dests {
		out[i] = d.Key
	}
	return out
}

func imageLog(img *Image) []any {
	if img == nil {
		return nil
	}
	return []any{"image", NewObj("mime", img.MIME, "size", img.Size)}
}

func countsLog(c map[string]int) []any {
	return []any{"sent", c["sent"], "held", c["held"], "grouped", c["grouped"], "failed", c["failed"]}
}

// --- the nodes ---

// nodeImage fetches a node's image, when it has one. Unlocked.
func (e *Env) nodeImage(ctx context.Context, s *Obj) (*Image, error) {
	v, ok := s.Get("image")
	if !ok || v == nil {
		return nil, nil
	}
	return fetchImage(ctx, e.HTTP, e.Preset, v)
}

func onlyOf(s *Obj) []string {
	v, ok := s.Get("channels")
	if !ok {
		return nil
	}
	return list(v, true)
}

// send is the node send.
func (e *Env) send(ctx context.Context, schemas *Obj, args any, meta map[string]any) (*Result, error) {
	project, err := projectOf(meta)
	if err != nil {
		return nil, err
	}
	s, err := settings(schemas, "send", args)
	if err != nil {
		return nil, err
	}
	skip, _ := s.Get("skip_unknown")
	e.mu.Lock()
	dests, skipped, err := e.resolveSkipping(strList(s, "to"), "with.to", skip == true)
	e.mu.Unlock()
	if err != nil {
		return nil, err
	}
	msg, err := message(e.Preset, s, project)
	if err != nil {
		return nil, err
	}
	img, err := e.nodeImage(ctx, s)
	if err != nil {
		return nil, err
	}
	if img != nil {
		meta := img.ImageMeta
		msg.Image = &meta
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	entries := e.dispatch(ctx, Notice{Msg: msg, Only: onlyOf(s), Passes: passesHigh, Image: img}, dests)
	id := newID()
	counts := summary(entries)
	kv := []any{"id", id, "project", project, "run", runOf(meta), "to", destKeys(dests), "priority", msg.Priority}
	if len(skipped) > 0 {
		kv = append(kv, "skipped", skipped)
	}
	kv = append(kv, imageLog(img)...)
	e.Log("notice", append(kv, countsLog(counts)...)...)
	require, _ := getStr(s, "require")
	if why := verdict(entries, require); why != "" {
		return nil, nodeErrorf("%s", why)
	}
	out := NewObj("id", id, "ok", counts["failed"] == 0, "sent", entriesJS(entries), "counts", countsJS(counts))
	text := said(entries) + ": " + strings.Join(destKeys(dests), ", ")
	if skip == true {
		out.Set("skipped", toAny(nonNilStrings(skipped)))
		if len(skipped) > 0 {
			text += "; not in the preset: " + strings.Join(skipped, ", ")
		}
	}
	return &Result{Output: out, Text: text}, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ask is the node ask.
func (e *Env) ask(ctx context.Context, schemas *Obj, args any, meta map[string]any) (*Result, error) {
	p := e.Preset
	project, err := projectOf(meta)
	if err != nil {
		return nil, err
	}
	s, err := settings(schemas, "ask", args)
	if err != nil {
		return nil, err
	}
	only := onlyOf(s)
	e.mu.Lock()
	dests, err := e.resolve(strList(s, "to"), "with.to")
	if err != nil {
		e.mu.Unlock()
		return nil, err
	}
	msg, err := message(p, s, project)
	if err != nil {
		e.mu.Unlock()
		return nil, err
	}
	var allowed []string
	if s.Has("approvers") {
		if allowed, err = e.people(strList(s, "approvers"), "with.approvers"); err != nil {
			e.mu.Unlock()
			return nil, err
		}
	} else {
		for _, d := range dests {
			if d.Kind == "person" {
				allowed = append(allowed, d.Key)
			}
		}
	}
	q, can, err := e.newQuestion(s, msg, project, runOf(meta), allowed, dests, only)
	e.mu.Unlock()
	if err != nil {
		return nil, err
	}
	img, err := e.nodeImage(ctx, s)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if img != nil {
		meta := img.ImageMeta
		q.Image = &meta
	}
	e.Store.Data.Questions[q.ID] = q
	e.save()
	entries := e.dispatch(ctx, Notice{Msg: msg, Only: only, Question: q, Passes: passesUrgent, Image: img,
		Outgoing: func(d Dest) Outgoing { return e.questionOutgoing(q, d, only, img) }}, dests)
	counts := summary(entries)
	kv := []any{"id", q.ID, "project", project, "run", q.Run, "to", destKeys(dests), "approvers", allowed, "expires", isoTime(q.Expires)}
	kv = append(kv, imageLog(img)...)
	e.Log("question", append(kv, countsLog(counts)...)...)
	require, _ := getStr(s, "require")
	if why := verdict(entries, require); why != "" {
		e.closeQuestion(q, "canceled")
		return nil, nodeErrorf("%s", why)
	}
	out := NewObj("id", q.ID, "ok", counts["failed"] == 0, "sent", entriesJS(entries), "counts", countsJS(counts),
		"expires_at", isoTime(q.Expires), "approvers", allowed, "can_answer", can)
	text := "asked " + strings.Join(destKeys(dests), ", ") + " (" + said(entries) + "); " + strings.Join(can, ", ") + " can answer, until " + isoTime(q.Expires)
	return &Result{Output: out, Text: text}, nil
}

// newQuestion makes the question of an ask's settings, not kept yet.
// Locked.
func (e *Env) newQuestion(s *Obj, msg *Msg, project string, run *string, allowed []string, dests []Dest, only []string) (*Question, []string, error) {
	p := e.Preset
	if len(allowed) == 0 {
		return nil, nil, nodeErrorf("with.approvers: a question to rooms names who may answer it")
	}
	expires, _ := s.Get("expires")
	wait, err := seconds(expires, "with.expires")
	if err != nil {
		return nil, nil, nodeErrorf("%s", err.Error())
	}
	if wait > p.Limits.MaxExpires {
		return nil, nil, nodeErrorf("with.expires %s: more than the preset's %s (limits.max_expires)", jsToString(expires), formatDuration(p.Limits.MaxExpires))
	}
	var choices []string
	seen := map[string]bool{}
	ok := true
	for _, c := range strList(s, "choices") {
		x := clean(c, false)
		if x == "" || seen[x] {
			ok = false
		}
		seen[x] = true
		choices = append(choices, x)
	}
	if !ok {
		return nil, nil, nodeErrorf("with.choices: each one plain, not empty, and different from the others")
	}
	rv, _ := getStr(s, "resume_url")
	target, err := resumeTarget(p, rv, run)
	if err != nil {
		return nil, nil, err
	}
	now := e.Now()
	q := &Question{ID: newID(), Project: project, Run: run, Title: msg.Title, Text: msg.Text, Link: msg.Link, Priority: msg.Priority,
		Choices: choices, Allowed: allowed, Tokens: map[string]string{}, Resume: target, Created: now,
		Expires: now + int64(math.Min(wait*1000, math.MaxInt64/4)), Status: "open", Telegram: []TelegramRef{}}
	can := e.answerers(q, dests, only)
	if len(can) == 0 {
		unset := ""
		if p.PublicURL == "" {
			unset = ", which is not set: NOTIFY_PUBLIC_URL"
		}
		return nil, nil, nodeErrorf("no one can answer: %s would need Telegram's buttons (a user id in the preset, and a room or their own chat on Telegram) or a link to the reply page (ntfy or email of their own, and the plugin's public_url%s)", strings.Join(allowed, ", "), unset)
	}
	return q, can, nil
}

// cancel is the node cancel.
func (e *Env) cancel(_ context.Context, schemas *Obj, args any, meta map[string]any) (*Result, error) {
	project, err := projectOf(meta)
	if err != nil {
		return nil, err
	}
	s, err := settings(schemas, "cancel", args)
	if err != nil {
		return nil, err
	}
	id, _ := getStr(s, "id")
	e.mu.Lock()
	canceled, status := e.cancelQuestion(id, project)
	e.mu.Unlock()
	text := id + " is already " + status
	switch {
	case canceled:
		text = "withdrew " + id
	case status == "unknown":
		text = "no question " + id + " in this project"
	}
	return &Result{Output: NewObj("canceled", canceled, "status", status), Text: text}, nil
}
