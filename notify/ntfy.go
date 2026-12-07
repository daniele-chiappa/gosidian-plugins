package main

// ntfy: a POST of JSON to the server's root, to the person's topic or the
// room's, with the access token of a file. The message is plain (no
// markdown), its priority ntfy's own (low 2, normal 3, high 4, urgent 5);
// a link opens on a tap; a question's reply page is the action Answer. The
// posts go one at a time: ntfy 2.28 answers some of a token's concurrent
// posts 403, as if the token were not valid. A node's image is an
// attachment: a PUT to the topic with its bytes and its name (X-Filename),
// the message's fields in headers (RFC 2047, so UTF-8 passes). A server
// that takes no attachments (no attachment-cache-dir), or not one so big:
// the message goes without it, and the entry says so.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ntfyPriority = map[string]int{"low": 2, "normal": 3, "high": 4, "urgent": 5}

const (
	ntfyTimeout = 15 * time.Second
	// ntfyNoAttachments is ntfy's code for a server without attachments;
	// a server found so is not sent one again for an hour.
	ntfyNoAttachments = 40014
	ntfyOffFor        = time.Hour
)

// word is a header's value as RFC 2047 says, in UTF-8: ntfy decodes it.
func word(s string) string {
	return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
}

// NtfyError is an answer of ntfy's that is not ok.
type NtfyError struct {
	ChannelError
	Status int
	Code   int
}

type ntfyBody struct {
	topic    string
	message  string
	title    string
	priority int
	tags     []string
	click    string
	actions  []any
}

func (b ntfyBody) toJS() any {
	o := NewObj("topic", b.topic, "message", b.message)
	if b.title != "" {
		o.Set("title", b.title)
	}
	o.Set("priority", b.priority)
	if b.tags != nil {
		o.Set("tags", b.tags)
	}
	if b.click != "" {
		o.Set("click", b.click)
	}
	if len(b.actions) > 0 {
		o.Set("actions", b.actions)
	}
	return o
}

// Ntfy is the channel ntfy.
type Ntfy struct {
	env    *Env
	cfg    *NtfyConfig
	token  string
	client *http.Client
	// queue: the posts go one at a time, in the order they came.
	queue chan struct{}
	off   struct {
		sync.Mutex
		until time.Time
	}
}

// NewNtfy is the channel of a preset's ntfy server.
func NewNtfy(env *Env, token string) *Ntfy {
	q := make(chan struct{}, 1)
	return &Ntfy{env: env, cfg: env.Preset.Channels.Ntfy, token: token, client: noRedirects(), queue: q}
}

func (n *Ntfy) Name() string { return "ntfy" }

func (n *Ntfy) Reaches(d Dest) bool {
	if d.Kind == "person" {
		return d.Person.Ntfy != ""
	}
	return d.Room.Ntfy != nil
}

// topicOf is the ntfy topic of a destination; a room's topic without one
// of its own goes to the room's, tagged with its name.
func (n *Ntfy) topicOf(d Dest) (string, string) {
	if d.Kind == "person" {
		return d.Person.Ntfy, ""
	}
	rn := d.Room.Ntfy
	if d.Topic == "" {
		return rn.Topic, ""
	}
	if own, ok := rn.Topics.Get(strings.ToLower(d.Topic)); ok && own != "" {
		return own, ""
	}
	return rn.Topic, d.Topic
}

func (n *Ntfy) Send(ctx context.Context, o Outgoing) (Sent, error) {
	topic, tag := n.topicOf(o.Dest)
	s := n.env.Preset
	answer := ""
	if o.Question != nil {
		answer = o.Question.AnswerURL
	}
	// The link and the answer's always fit: the text is cut first.
	answerLine := ""
	if answer != "" {
		answerLine = fill(s.S("answer_at"), map[string]string{"url": answer})
	}
	tail := lines(o.Link, answerLine)
	room := s.Limits.Text.Ntfy - len(tail) - 2
	text := ""
	if o.Text != "" {
		text = capBytes(o.Text, max(room, 16))
	}
	message := lines(text, tail)
	title := o.Title
	if message == "" {
		message, title = title, ""
	}
	var actions []any
	if answer != "" {
		actions = append(actions, NewObj("action", "view", "label", s.S("answer"), "url", answer, "clear", true))
	}
	if o.Link != "" {
		actions = append(actions, NewObj("action", "view", "label", s.S("open_link"), "url", o.Link))
	}
	body := ntfyBody{topic: topic, message: message, title: title, priority: ntfyPriority[o.Priority], actions: actions}
	if tag != "" {
		body.tags = []string{tag}
	}
	if answer != "" {
		body.click = answer
	} else if o.Link != "" {
		body.click = o.Link
	}
	select {
	case n.queue <- struct{}{}:
	case <-ctx.Done():
		return Sent{}, &ChannelError{Msg: "ntfy: canceled"}
	}
	defer func() { <-n.queue }()
	return n.deliver(ctx, body, o.Image)
}

// deliver posts a message, with its image when it has one and the server
// takes it.
func (n *Ntfy) deliver(ctx context.Context, body ntfyBody, image *Image) (Sent, error) {
	plain := func() error {
		_, err := tryTwice(func() (struct{}, error) {
			return struct{}{}, n.request(ctx, http.MethodPost, n.cfg.Server+"/", map[string]string{"content-type": "application/json"}, []byte(jsJSON(body)), ntfyTimeout)
		}, 5)
		return err
	}
	if image == nil {
		return Sent{}, plain()
	}
	off := "the ntfy server takes no attachments (its attachment-cache-dir is not set): sent without the image"
	n.off.Lock()
	isOff := n.off.until.After(time.Now())
	n.off.Unlock()
	if isOff {
		if err := plain(); err != nil {
			return Sent{}, err
		}
		return Sent{Image: "dropped", Note: off}, nil
	}
	_, err := tryTwice(func() (struct{}, error) {
		return struct{}{}, n.request(ctx, http.MethodPut, n.cfg.Server+"/"+encodeURIComponent(body.topic), n.headers(body, image), image.Data, uploadTimeout)
	}, 5)
	if err == nil {
		return Sent{Image: "sent"}, nil
	}
	var ne *NtfyError
	if !(errors.As(err, &ne) && (ne.Code == ntfyNoAttachments || ne.Status == http.StatusRequestEntityTooLarge)) {
		return Sent{}, err
	}
	if ne.Code == ntfyNoAttachments {
		n.off.Lock()
		n.off.until = time.Now().Add(ntfyOffFor)
		n.off.Unlock()
	}
	if err := plain(); err != nil {
		return Sent{}, err
	}
	if ne.Code == ntfyNoAttachments {
		return Sent{Image: "dropped", Note: off}, nil
	}
	return Sent{Image: "dropped", Note: "ntfy took no attachment (" + ne.Error() + "): sent without the image"}, nil
}

var printableASCII = regexp.MustCompile(`^[\x21-\x7e]+$`)

// headers are a message's fields for a PUT of its attachment.
func (n *Ntfy) headers(b ntfyBody, image *Image) map[string]string {
	h := map[string]string{
		"content-type": image.MIME,
		"x-filename":   image.Name,
		"x-message":    word(b.message),
		"x-priority":   strconv.Itoa(b.priority),
	}
	if b.title != "" {
		h["x-title"] = word(b.title)
	}
	if b.tags != nil {
		tags := make([]string, len(b.tags))
		for i, t := range b.tags {
			tags[i] = strings.ReplaceAll(t, ",", " ")
		}
		h["x-tags"] = word(strings.Join(tags, ","))
	}
	if b.click != "" {
		if printableASCII.MatchString(b.click) {
			h["x-click"] = b.click
		} else {
			h["x-click"] = word(b.click)
		}
	}
	if len(b.actions) > 0 {
		h["x-actions"] = word(jsJSON(b.actions))
	}
	return h
}

func (n *Ntfy) request(ctx context.Context, method, url string, headers map[string]string, body []byte, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return &ChannelError{Msg: "ntfy: the network failed", Retry: true}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if n.token != "" {
		req.Header.Set("Authorization", "Bearer "+n.token)
	}
	res, err := n.client.Do(req)
	if err != nil {
		c := causeOf(err)
		return &ChannelError{Msg: "ntfy: " + c, Retry: c != "canceled"}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	why, code := "", 0
	if j, err := parseJSON(raw); err == nil {
		if o, ok := j.(*Obj); ok {
			if e, ok := getStr(o, "error"); ok {
				why = ": " + e
			}
			if c, ok := o.Get("code"); ok {
				code = jsNumberInt(c)
			}
		}
	}
	msg := sliceUnits(redact("ntfy answered "+itoa(res.StatusCode)+why), 300)
	if res.StatusCode == 429 || res.StatusCode >= 500 {
		after := 1.0
		if a, err := strconv.ParseFloat(strings.TrimSpace(res.Header.Get("Retry-After")), 64); err == nil && a != 0 && !math.IsNaN(a) {
			after = a
		}
		return &NtfyError{ChannelError: ChannelError{Msg: msg, Retry: true, After: after}, Status: res.StatusCode, Code: code}
	}
	return &NtfyError{ChannelError: ChannelError{Msg: msg}, Status: res.StatusCode, Code: code}
}

// jsNumberInt is Number(v) || 0, as an int.
func jsNumberInt(v any) int {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0
		}
		return int(x)
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0
		}
		return int(f)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}
