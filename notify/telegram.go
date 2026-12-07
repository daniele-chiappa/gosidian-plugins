package main

// Telegram: the Bot API over plain HTTPS, no SDK. A message goes to a
// person's private chat with the bot (their user id) or to a room's group,
// in one of its forum topics (message_thread_id). The group is always the
// preset's: a node names a topic, at most, and with auto_topics the bot
// makes the topic the first time (createForumTopic), its id kept on the
// volume. No parse_mode: the text is shown as it is. A question has inline
// buttons; their presses come with getUpdates (long polling: a bot has one
// consumer of its updates), and once it is decided its buttons become the
// outcome. A node's image goes as a photo, its bytes uploaded (multipart,
// never an address Telegram would fetch), the text its caption when the
// text fits one (1024 characters), else the title, and the text after it.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	telegramTimeout = 15 * time.Second
	uploadTimeout   = 120 * time.Second
	// telegramCaption: the most of a photo's caption, in characters.
	telegramCaption = 1024
)

var (
	telegramUpdates = []any{"callback_query", "message", "my_chat_member"}
	// threadGone: a topic the bot made, deleted in the group since.
	threadGone = regexp.MustCompile(`(?i)thread not found|topic_deleted|TOPIC_DELETED`)
	// asFile: a photo Telegram does not take as a photo (its size, its
	// sides): it goes as a file, which Telegram takes up to 50 MB.
	asFile = regexp.MustCompile(`(?i)PHOTO_INVALID_DIMENSIONS|PHOTO_SAVE_FILE_INVALID|PHOTO_INVALID|PHOTO_EXT_INVALID|IMAGE_PROCESS_FAILED|dimensions|too big|too large`)
)

// TelegramError is an answer of the Bot API that is not ok.
type TelegramError struct {
	ChannelError
	Code        int
	Description string
}

func newTelegramError(method string, code int, description string, after float64) *TelegramError {
	msg := sliceUnits(redact("telegram "+method+": "+itoa(code)+" "+description), 300)
	return &TelegramError{ChannelError: ChannelError{Msg: msg, Retry: code == 429 || code >= 500, After: after}, Code: code, Description: description}
}

// imageRefused: Telegram took the message, not its image.
type imageRefused struct{ msg string }

func (e *imageRefused) Error() string { return e.msg }

// keyboard is a question's buttons, one row of its choices: the data names
// the question and the choice's index, 64 bytes at most.
func keyboard(id string, choices []string) []any {
	row := make([]any, len(choices))
	for i, c := range choices {
		row[i] = NewObj("text", c, "callback_data", "a:"+id+":"+itoa(i))
	}
	return []any{row}
}

// Telegram is the channel telegram.
type Telegram struct {
	env    *Env
	cfg    *TelegramConfig
	token  string
	client *http.Client

	makingMu sync.Mutex
	making   map[string]*topicCall

	stop   context.CancelFunc
	stopCx context.Context
	loop   chan struct{}
}

type topicCall struct {
	done chan struct{}
	id   int64
	err  error
}

// NewTelegram is the channel of a preset's bot.
func NewTelegram(env *Env, token string) *Telegram {
	ctx, cancel := context.WithCancel(context.Background())
	return &Telegram{env: env, cfg: env.Preset.Channels.Telegram, token: token, client: noRedirects(),
		making: map[string]*topicCall{}, stop: cancel, stopCx: ctx}
}

func (t *Telegram) Name() string { return "telegram" }

// Polling: the plugin takes the bot's updates, so a question has buttons.
func (t *Telegram) Polling() bool { return t.cfg.Poll }

func (t *Telegram) Reaches(d Dest) bool {
	if d.Kind == "person" {
		return d.Person.Telegram != nil
	}
	return d.Room.Telegram != nil
}

// api calls a method of the Bot API. The token is in the address: no
// error says the address.
func (t *Telegram) api(ctx context.Context, method string, body *Obj, timeout time.Duration) (any, error) {
	return t.call(ctx, method, "application/json", []byte(jsJSON(body)), timeout)
}

// upload calls a method with a file: multipart/form-data, the file's
// bytes in it, the other fields beside (objects as JSON).
func (t *Telegram) upload(ctx context.Context, method string, fields *Obj, field string, img *Image) (any, error) {
	typ, body := multipartBody(fields, field, img)
	return t.call(ctx, method, typ, body, uploadTimeout)
}

func (t *Telegram) call(ctx context.Context, method, typ string, body []byte, timeout time.Duration) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.cfg.APIURL+"/bot"+t.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, &ChannelError{Msg: "telegram " + method + ": the network failed"}
	}
	req.Header.Set("Content-Type", typ)
	res, err := t.client.Do(req)
	if err != nil {
		c := causeOf(err)
		return nil, &ChannelError{Msg: "telegram " + method + ": " + c, Retry: c != "canceled"}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		c := causeOf(err)
		return nil, &ChannelError{Msg: "telegram " + method + ": " + c, Retry: c != "canceled"}
	}
	j, err := parseJSON(raw)
	if err != nil {
		return nil, newTelegramError(method, res.StatusCode, "the answer is not JSON", 0)
	}
	o, _ := j.(*Obj)
	if ok, _ := o.Get("ok"); ok != true {
		code := res.StatusCode
		if v, ok := getNum(o, "error_code"); ok && v != 0 && !math.IsNaN(v) {
			code = int(v)
		}
		desc := ""
		if v, ok := o.Get("description"); ok && v != nil {
			desc = jsToString(v)
		}
		after := 0.0
		if params := getObj(o, "parameters"); params != nil {
			if v, ok := getNum(params, "retry_after"); ok {
				after = v
			}
		}
		return nil, newTelegramError(method, code, desc, after)
	}
	result, _ := o.Get("result")
	return result, nil
}

func messageID(v any) int64 {
	o, _ := v.(*Obj)
	id, _ := getNum(o, "message_id")
	return int64(id)
}

// where is the chat and the topic of a destination. A topic the room's
// Telegram does not have (one of its ntfy topics, or past
// max_auto_topics) goes to the group's General topic, named in the text.
type where struct {
	chat   int64
	thread int64
	tag    string
	made   bool
}

func (t *Telegram) where(ctx context.Context, d Dest) (where, error) {
	if d.Kind == "person" {
		return where{chat: *d.Person.Telegram}, nil
	}
	rt := d.Room.Telegram
	if d.Topic == "" {
		return where{chat: rt.Chat}, nil
	}
	k := strings.ToLower(d.Topic)
	if id, ok := rt.Topics.Get(k); ok {
		return where{chat: rt.Chat, thread: id}, nil
	}
	t.env.mu.Lock()
	made := t.env.Store.Data.Topics[d.Room.Name][k]
	count := len(t.env.Store.Data.Topics[d.Room.Name])
	t.env.mu.Unlock()
	if made != nil {
		return where{chat: rt.Chat, thread: made.ID, made: true}, nil
	}
	if !rt.AutoTopics {
		return where{chat: rt.Chat, tag: d.Topic}, nil
	}
	if count >= rt.MaxAutoTopics {
		t.env.Log("telegram: the room has as many topics made by the bot as max_auto_topics: to General", "room", d.Room.Name, "topic", d.Topic)
		return where{chat: rt.Chat, tag: d.Topic}, nil
	}
	id, err := t.makeTopic(ctx, d.Room.Name, rt.Chat, d.Topic)
	if err != nil {
		return where{}, err
	}
	return where{chat: rt.Chat, thread: id, made: true}, nil
}

// makeTopic makes a topic in the room's group once, however many sends
// ask for it at the same time.
func (t *Telegram) makeTopic(ctx context.Context, room string, chat int64, name string) (int64, error) {
	k := room + "\x00" + strings.ToLower(name)
	t.makingMu.Lock()
	c, ok := t.making[k]
	if !ok {
		c = &topicCall{done: make(chan struct{})}
		t.making[k] = c
		go func() {
			defer func() {
				t.makingMu.Lock()
				delete(t.making, k)
				t.makingMu.Unlock()
				close(c.done)
			}()
			r, err := tryTwice(func() (any, error) {
				return t.api(ctx, "createForumTopic", NewObj("chat_id", chat, "name", name), telegramTimeout)
			}, 5)
			if err != nil {
				c.err = err
				return
			}
			o, _ := r.(*Obj)
			id, _ := getNum(o, "message_thread_id")
			c.id = int64(id)
			t.env.mu.Lock()
			if t.env.Store.Data.Topics[room] == nil {
				t.env.Store.Data.Topics[room] = map[string]*Topic{}
			}
			t.env.Store.Data.Topics[room][strings.ToLower(name)] = &Topic{ID: c.id, Name: name}
			t.env.save()
			t.env.mu.Unlock()
			t.env.Log("telegram: topic made", "room", room, "topic", name, "thread", c.id)
		}()
	}
	t.makingMu.Unlock()
	<-c.done
	return c.id, c.err
}

// head is a message's first line: its priority's label, the topic it
// stands for, its title.
func (t *Telegram) head(o Outgoing, tag string) string {
	s := t.env.Preset
	label := ""
	switch o.Priority {
	case "urgent":
		label = s.S("urgent")
	case "high":
		label = s.S("high")
	}
	if tag != "" {
		tag = "[" + tag + "]"
	}
	return strings.Join(nonEmpty(label, tag, o.Title), " ")
}

func (t *Telegram) text(o Outgoing, tag string) string {
	s := t.env.Preset
	head := t.head(o, tag)
	answer := ""
	if o.Question != nil && !o.Question.Buttons && o.Question.AnswerURL != "" {
		answer = fill(s.S("answer_at"), map[string]string{"url": o.Question.AnswerURL})
	}
	tail := lines(o.Link, answer)
	limit := s.Limits.Text.Telegram
	room := limit - units(head) - units(tail) - 4
	text := ""
	if o.Text != "" {
		text = capUnits(o.Text, max(room, 16))
	}
	out := capUnits(lines(head, text, tail), limit)
	if out == "" {
		return "…"
	}
	return out
}

func (t *Telegram) Send(ctx context.Context, o Outgoing) (Sent, error) {
	w, err := t.where(ctx, o.Dest)
	if err != nil {
		return Sent{}, err
	}
	sent, err := t.post(ctx, o, w)
	if err == nil {
		return sent, nil
	}
	// A topic the bot made, closed or deleted in the group since: made
	// again, once.
	var te *TelegramError
	if !(w.made && errors.As(err, &te) && threadGone.MatchString(te.Description)) || o.Dest.Kind != "room" {
		return Sent{}, err
	}
	room := o.Dest.Room.Name
	t.env.mu.Lock()
	delete(t.env.Store.Data.Topics[room], strings.ToLower(o.Dest.Topic))
	t.env.save()
	t.env.mu.Unlock()
	t.env.Log("telegram: a topic the bot made is gone: made again", "room", room, "topic", o.Dest.Topic)
	if w, err = t.where(ctx, o.Dest); err != nil {
		return Sent{}, err
	}
	return t.post(ctx, o, w)
}

// post sends a message where it goes. With an image: one message, the
// photo with the text as its caption (and a question's buttons), when the
// text fits a caption; else the photo with the title, silent, then the
// text with the buttons, as without an image. The buttons, and so the
// outcome they become, are always on the message with the whole text.
func (t *Telegram) post(ctx context.Context, o Outgoing, w where) (Sent, error) {
	at := func() *Obj {
		x := NewObj("chat_id", w.chat)
		if w.thread != 0 {
			x.Set("message_thread_id", w.thread)
		}
		return x
	}
	text := t.text(o, w.tag)
	quiet := o.Priority == "low"
	var buttons *Obj
	if o.Question != nil && o.Question.Buttons {
		buttons = NewObj("inline_keyboard", keyboard(o.Question.ID, o.Question.Choices))
	}
	ref := func(id int64) *TelegramRef { return &TelegramRef{Chat: w.chat, MessageID: id} }
	message := func() (int64, error) {
		body := at()
		body.Set("text", text)
		body.Set("link_preview_options", NewObj("is_disabled", true))
		if quiet {
			body.Set("disable_notification", true)
		}
		if buttons != nil {
			body.Set("reply_markup", buttons)
		}
		r, err := tryTwice(func() (any, error) { return t.api(ctx, "sendMessage", body, telegramTimeout) }, 5)
		if err != nil {
			return 0, err
		}
		return messageID(r), nil
	}
	if o.Image == nil {
		id, err := message()
		if err != nil {
			return Sent{}, err
		}
		return Sent{Telegram: ref(id)}, nil
	}
	whole := units(text) <= telegramCaption
	caption := text
	if !whole {
		caption = capUnits(t.head(o, w.tag), telegramCaption)
	}
	fields := at()
	if caption != "" {
		fields.Set("caption", caption)
	}
	if quiet || !whole {
		fields.Set("disable_notification", true)
	}
	if whole && buttons != nil {
		fields.Set("reply_markup", buttons)
	}
	photo, err := t.image(ctx, o.Image, fields)
	note := ""
	if err != nil {
		var refused *imageRefused
		if !errors.As(err, &refused) {
			return Sent{}, err
		}
		note = refused.msg
	}
	if err == nil && whole {
		return Sent{Telegram: ref(photo), Image: "sent"}, nil
	}
	id, merr := message()
	if merr != nil {
		return Sent{}, merr
	}
	if err == nil {
		return Sent{Telegram: ref(id), Image: "sent"}, nil
	}
	return Sent{Telegram: ref(id), Image: "dropped", Note: note}, nil
}

// image sends a node's image: a photo (a GIF as a file, which Telegram
// shows moving); a photo Telegram does not take as one (more than 10 MB,
// sides too long, as a full page's screenshot can be) as a file. One it
// takes in no way (a group where the bot may not send media):
// imageRefused, and the message goes without it.
func (t *Telegram) image(ctx context.Context, img *Image, fields *Obj) (int64, error) {
	id, err := t.sendImage(ctx, img, fields)
	if err == nil {
		return id, nil
	}
	var te *TelegramError
	if errors.As(err, &te) && (te.Code == 400 || te.Code == 413) && !threadGone.MatchString(te.Description) {
		return 0, &imageRefused{msg: "Telegram took no image: " + te.Error()}
	}
	return 0, err
}

func (t *Telegram) sendImage(ctx context.Context, img *Image, fields *Obj) (int64, error) {
	if img.MIME != "image/gif" {
		r, err := tryTwice(func() (any, error) { return t.upload(ctx, "sendPhoto", fields, "photo", img) }, 5)
		if err == nil {
			return messageID(r), nil
		}
		var te *TelegramError
		if !(errors.As(err, &te) && (te.Code == 413 || (te.Code == 400 && asFile.MatchString(te.Description)))) {
			return 0, err
		}
		t.env.Log("telegram: a photo not taken as one, sent as a file", "error", te.Error())
	}
	r, err := tryTwice(func() (any, error) { return t.upload(ctx, "sendDocument", fields, "document", img) }, 5)
	if err != nil {
		return 0, err
	}
	return messageID(r), nil
}

var notModified = regexp.MustCompile(`(?i)not modified`)

// Outcome turns a question's buttons into one that says how it ended;
// pressed, it says it again. editMessageReplyMarkup changes the buttons
// of a text message and of a photo's alike: the caption stays.
func (t *Telegram) Outcome(ref TelegramRef, id, label string) {
	body := NewObj("chat_id", ref.Chat, "message_id", ref.MessageID,
		"reply_markup", NewObj("inline_keyboard", []any{[]any{NewObj("text", capUnits(label, 60), "callback_data", "d:"+id)}}))
	_, err := t.api(context.Background(), "editMessageReplyMarkup", body, telegramTimeout)
	if err == nil {
		return
	}
	var te *TelegramError
	if errors.As(err, &te) && notModified.MatchString(te.Description) {
		return
	}
	t.env.Log("telegram: the buttons of a question did not change", "question", id, "error", err.Error())
}

// AnswerCallback answers a press: an alert, or a short note.
func (t *Telegram) AnswerCallback(id any, text string, alert bool) {
	body := NewObj("callback_query_id", id, "text", capUnits(text, 200), "show_alert", alert)
	if _, err := t.api(context.Background(), "answerCallbackQuery", body, telegramTimeout); err != nil {
		t.env.Log("telegram: answerCallbackQuery failed", "error", err.Error())
	}
}

// Start takes the bot's updates, until Close.
func (t *Telegram) Start() {
	if !t.cfg.Poll || t.loop != nil {
		return
	}
	t.loop = make(chan struct{})
	go func() {
		defer close(t.loop)
		t.poll()
	}()
}

func (t *Telegram) poll() {
	backoff := 1.0
	for t.stopCx.Err() == nil {
		err := t.pollOnce()
		if err == nil {
			backoff = 1
			continue
		}
		if t.stopCx.Err() != nil {
			break
		}
		var te *TelegramError
		conflict := errors.As(err, &te) && te.Code == 409
		msg := "telegram: getUpdates failed"
		wait := backoff
		if conflict {
			msg = "telegram: another consumer takes this bot's updates (a second plugin with the same bot, or a webhook): the buttons answer only one"
			wait = 30
		}
		t.env.Log(msg, "error", err.Error())
		select {
		case <-t.stopCx.Done():
		case <-time.After(time.Duration(wait * float64(time.Second))):
		}
		backoff = math.Min(backoff*2, 60)
	}
}

func (t *Telegram) pollOnce() error {
	t.env.mu.Lock()
	offset := t.env.Store.Data.TelegramOffset
	t.env.mu.Unlock()
	body := NewObj()
	if offset != 0 {
		body.Set("offset", offset)
	}
	body.Set("timeout", t.cfg.PollTimeout)
	body.Set("allowed_updates", telegramUpdates)
	r, err := t.api(t.stopCx, "getUpdates", body, time.Duration(t.cfg.PollTimeout+15)*time.Second)
	if err != nil {
		return err
	}
	updates, ok := r.([]any)
	if !ok {
		return errors.New("updates is not iterable")
	}
	for _, u := range updates {
		uo, _ := u.(*Obj)
		uid, _ := getNum(uo, "update_id")
		t.env.mu.Lock()
		if next := int64(uid) + 1; next > t.env.Store.Data.TelegramOffset {
			t.env.Store.Data.TelegramOffset = next
		}
		t.env.mu.Unlock()
		if err := t.update(uo); err != nil {
			t.env.Log("telegram: an update failed", "update", uid, "error", redact(err.Error()))
		}
	}
	if len(updates) > 0 {
		t.env.mu.Lock()
		t.env.save()
		t.env.mu.Unlock()
	}
	return nil
}

func (t *Telegram) update(u *Obj) error {
	if cqv, ok := u.Get("callback_query"); ok && truthy(cqv) {
		o, ok := cqv.(*Obj)
		if !ok {
			return errors.New("the callback query is not an object")
		}
		cq := CallbackQuery{}
		cq.ID, _ = o.Get("id")
		from := getObj(o, "from")
		if from == nil {
			return errors.New("Cannot read properties of undefined (reading 'id')")
		}
		cq.From, _ = getNum(from, "id")
		if m := getObj(o, "message"); m != nil {
			cq.HasMsg = true
			cq.MessageID, _ = getNum(m, "message_id")
			if chat := getObj(m, "chat"); chat != nil {
				cq.Chat, _ = getNum(chat, "id")
			}
		}
		cq.Data, _ = getStr(o, "data")
		t.env.onCallback(cq)
		return nil
	}
	// Who wrote to the bot and where, for whoever writes the preset: the
	// ids only, never the text.
	m := getObj(u, "message")
	isMessage := m != nil
	if m == nil {
		m = getObj(u, "my_chat_member")
	}
	chat := getObj(m, "chat")
	if chat == nil {
		return nil
	}
	or := func(o *Obj, k string) any {
		if v, ok := o.Get(k); ok && v != nil {
			return v
		}
		return nil
	}
	from := getObj(m, "from")
	msg := "telegram: the bot's membership changed"
	if isMessage {
		msg = "telegram: a message to the bot"
	}
	kv := []any{"user_id", or(from, "id"), "username", or(from, "username"), "chat_id", or(chat, "id"),
		"chat_type", or(chat, "type"), "chat_title", or(chat, "title"), "thread_id", or(m, "message_thread_id")}
	if mcm := getObj(u, "my_chat_member"); mcm != nil {
		kv = append(kv, "status", or(getObj(mcm, "new_chat_member"), "status"))
	}
	t.env.Log(msg, kv...)
	return nil
}

// Close stops taking the updates.
func (t *Telegram) Close() {
	t.stop()
	if t.loop != nil {
		<-t.loop
	}
}

// multipartBody writes a multipart/form-data body by hand: the fields'
// line feeds stay line feeds (a caption's), the fields' names are the
// plugin's, the file's name plain ASCII (image.go), the boundary random
// and in no value.
func multipartBody(fields *Obj, field string, img *Image) (string, []byte) {
	type kv struct{ k, v string }
	var values []kv
	for _, k := range fields.Keys() {
		v, _ := fields.Get(k)
		s := ""
		switch x := v.(type) {
		case *Obj, []any:
			s = jsJSON(x)
		case int64:
			s = jsJSON(x)
		case int:
			s = itoa(x)
		default:
			s = jsToString(x)
		}
		values = append(values, kv{k, s})
	}
	var boundary string
	for {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		boundary = "gosidian-notify-" + hex.EncodeToString(b)
		clash := false
		for _, x := range values {
			if strings.Contains(x.v, boundary) {
				clash = true
			}
		}
		if !clash {
			break
		}
	}
	var buf bytes.Buffer
	for _, x := range values {
		buf.WriteString("--" + boundary + "\r\nContent-Disposition: form-data; name=\"" + x.k + "\"\r\n\r\n" + x.v + "\r\n")
	}
	buf.WriteString("--" + boundary + "\r\nContent-Disposition: form-data; name=\"" + field + "\"; filename=\"" + img.Name + "\"\r\nContent-Type: " + img.MIME + "\r\n\r\n")
	buf.Write(img.Data)
	buf.WriteString("\r\n--" + boundary + "--\r\n")
	return "multipart/form-data; boundary=" + boundary, buf.Bytes()
}
