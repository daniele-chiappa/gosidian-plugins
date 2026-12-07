// Package fake holds what the plugin's tests and its separation harness
// talk to instead of the real services: the Telegram Bot API with long
// polling and its uploads, an ntfy server with its attachments, an SMTP
// server, gosidian's resume address and its file tickets.
package fake

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Listen is where a fake listens: 127.0.0.1 on a free port, or (the
// separation test's harness) every address on a port of its own, reached
// by a name.
type Listen struct {
	Port int
	Host string
	Name string
}

func serve(h http.Handler, at *Listen) (*http.Server, string, error) {
	host, port, name := "127.0.0.1", 0, "127.0.0.1"
	if at != nil {
		host, port, name = at.Host, at.Port, at.Name
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, "", err
	}
	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(ln) }()
	return srv, fmt.Sprintf("http://%s:%d", name, ln.Addr().(*net.TCPAddr).Port), nil
}

// The images of the tests: their first bytes are what the plugin looks at.
var (
	PNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	JPEG   = concat([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}, []byte("JFIF\x00"), bytes.Repeat([]byte{1}, 64), []byte{0xff, 0xd9})
	WEBP   = concat([]byte("RIFF"), []byte{0x24, 0, 0, 0}, []byte("WEBPVP8 "), bytes.Repeat([]byte{2}, 28))
	GIF    = concat([]byte("GIF89a"), []byte{1, 0, 1, 0, 0x80, 0, 0}, bytes.Repeat([]byte{3}, 16), []byte(";"))
)

func concat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// SHA256 is a hex SHA-256.
func SHA256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Upload is an uploaded file, as a fake took it.
type Upload struct {
	Name string
	Type string
	Data []byte
}

// --- Telegram ---

// TgCall is a call of the Bot API.
type TgCall struct {
	Method string
	Body   map[string]any
	// Result: sendMessage's, sendPhoto's, sendDocument's message, as the
	// API gave it back.
	Result *TgMessage
	// Type and File: an upload's content type, and its file.
	Type string
	File *Upload
}

// TgMessage is a message the fake API made.
type TgMessage struct {
	MessageID int64
	Chat      int64
}

// TgFail is a method's answer, by the test.
type TgFail struct {
	Code        int
	Description string
	RetryAfter  int
}

// Telegram is the Bot API as the plugin uses it: sendMessage, sendPhoto
// and sendDocument (multipart, their file kept), createForumTopic,
// editMessageReplyMarkup, answerCallbackQuery and getUpdates, whose long
// poll waits for an update pushed by the test.
type Telegram struct {
	URL string

	mu          sync.Mutex
	calls       []*TgCall
	updates     []map[string]any
	fail        map[string][]TgFail
	wake        chan struct{}
	nextMessage int64
	nextThread  int64
	nextUpdate  int64
	srv         *http.Server
	token       string
}

var botPath = regexp.MustCompile(`^/bot([^/]+)/([A-Za-z]+)$`)

// NewTelegram starts a fake Bot API for a token.
func NewTelegram(token string, at *Listen) (*Telegram, error) {
	t := &Telegram{token: token, fail: map[string][]TgFail{}, wake: make(chan struct{}), nextMessage: 100, nextThread: 500, nextUpdate: 1}
	srv, url, err := serve(http.HandlerFunc(t.handle), at)
	if err != nil {
		return nil, err
	}
	t.srv, t.URL = srv, url
	return t, nil
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (t *Telegram) handle(w http.ResponseWriter, r *http.Request) {
	m := botPath.FindStringSubmatch(r.URL.Path)
	if m == nil || r.Method != http.MethodPost {
		reply(w, 404, map[string]any{"ok": false, "error_code": 404, "description": "Not Found"})
		return
	}
	raw, _ := io.ReadAll(r.Body)
	typ := r.Header.Get("Content-Type")
	body := map[string]any{}
	var file *Upload
	if strings.HasPrefix(typ, "multipart/form-data") {
		// Fields come as text: made what a JSON call would give.
		fields, files := formOf(raw, typ)
		for k, v := range fields {
			switch k {
			case "reply_markup":
				var x any
				_ = json.Unmarshal([]byte(v), &x)
				body[k] = x
			case "chat_id", "message_thread_id":
				f, _ := strconv.ParseFloat(v, 64)
				body[k] = f
			case "disable_notification":
				body[k] = v == "true"
			default:
				body[k] = v
			}
		}
		for k, f := range files {
			body[k] = "<file>"
			file = f
		}
	} else if len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	if m[1] != t.token {
		reply(w, 401, map[string]any{"ok": false, "error_code": 401, "description": "Unauthorized"})
		return
	}
	method := m[2]
	call := &TgCall{Method: method, Body: body}
	if file != nil {
		call.Type, call.File = typ, file
	}
	t.mu.Lock()
	if method != "getUpdates" {
		t.calls = append(t.calls, call)
	}
	var f *TgFail
	if q := t.fail[method]; len(q) > 0 {
		f = &q[0]
		t.fail[method] = q[1:]
	}
	t.mu.Unlock()
	if f != nil {
		res := map[string]any{"ok": false, "error_code": f.Code, "description": f.Description}
		if f.RetryAfter > 0 {
			res["parameters"] = map[string]any{"retry_after": f.RetryAfter}
		}
		reply(w, f.Code, res)
		return
	}
	num := func(k string) int64 { v, _ := body[k].(float64); return int64(v) }
	switch method {
	case "sendMessage":
		t.mu.Lock()
		call.Result = &TgMessage{MessageID: t.nextMessage, Chat: num("chat_id")}
		t.nextMessage++
		t.mu.Unlock()
		res := map[string]any{"message_id": call.Result.MessageID, "chat": map[string]any{"id": call.Result.Chat}, "text": body["text"]}
		if num("message_thread_id") != 0 {
			res["message_thread_id"] = num("message_thread_id")
		}
		reply(w, 200, map[string]any{"ok": true, "result": res})
	case "sendPhoto", "sendDocument":
		if file == nil {
			reply(w, 400, map[string]any{"ok": false, "error_code": 400, "description": "Bad Request: there is no photo in the request"})
			return
		}
		t.mu.Lock()
		call.Result = &TgMessage{MessageID: t.nextMessage, Chat: num("chat_id")}
		t.nextMessage++
		t.mu.Unlock()
		res := map[string]any{"message_id": call.Result.MessageID, "chat": map[string]any{"id": call.Result.Chat}}
		if c, ok := body["caption"]; ok {
			res["caption"] = c
		}
		reply(w, 200, map[string]any{"ok": true, "result": res})
	case "createForumTopic":
		t.mu.Lock()
		id := t.nextThread
		t.nextThread++
		t.mu.Unlock()
		reply(w, 200, map[string]any{"ok": true, "result": map[string]any{"message_thread_id": id, "name": body["name"], "icon_color": 7322096}})
	case "editMessageReplyMarkup", "answerCallbackQuery":
		reply(w, 200, map[string]any{"ok": true, "result": true})
	case "getUpdates":
		t.mu.Lock()
		t.calls = append(t.calls, call)
		t.mu.Unlock()
		offset := num("offset")
		take := func() []map[string]any {
			t.mu.Lock()
			defer t.mu.Unlock()
			out := []map[string]any{}
			for _, u := range t.updates {
				if id, _ := u["update_id"].(int64); id >= offset {
					out = append(out, u)
				}
			}
			return out
		}
		if len(take()) == 0 {
			t.mu.Lock()
			wake := t.wake
			t.mu.Unlock()
			timeout := time.Duration(num("timeout")) * time.Second
			select {
			case <-wake:
			case <-time.After(timeout):
			case <-r.Context().Done():
				return
			}
		}
		if r.Context().Err() != nil {
			return
		}
		reply(w, 200, map[string]any{"ok": true, "result": take()})
	default:
		reply(w, 404, map[string]any{"ok": false, "error_code": 404, "description": "Not Found: method not found"})
	}
}

// Calls are the calls so far, getUpdates among them.
func (t *Telegram) Calls() []*TgCall {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]*TgCall(nil), t.calls...)
}

// Of are the calls of a method.
func (t *Telegram) Of(method string) []*TgCall {
	var out []*TgCall
	for _, c := range t.Calls() {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// Fail sets a method's next answers.
func (t *Telegram) Fail(method string, f ...TgFail) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fail[method] = append([]TgFail(nil), f...)
}

// Push adds an update; a long poll waiting takes it.
func (t *Telegram) Push(u map[string]any) {
	t.mu.Lock()
	u["update_id"] = t.nextUpdate
	t.nextUpdate++
	t.updates = append(t.updates, u)
	close(t.wake)
	t.wake = make(chan struct{})
	t.mu.Unlock()
}

// Press is a press of a button of a message, by a user id; it gives the
// press's id.
func (t *Telegram) Press(from, chat, messageID int64, data string) string {
	t.mu.Lock()
	id := "cq" + strconv.FormatInt(t.nextUpdate, 10)
	t.mu.Unlock()
	t.Push(map[string]any{"callback_query": map[string]any{"id": id, "from": map[string]any{"id": from, "is_bot": false, "first_name": "U"},
		"message": map[string]any{"message_id": messageID, "chat": map[string]any{"id": chat}}, "chat_instance": "1", "data": data}})
	return id
}

// Close stops the fake.
func (t *Telegram) Close() {
	_ = t.srv.Close()
}

// formOf reads a multipart/form-data body: its fields, and its files.
func formOf(data []byte, typ string) (map[string]string, map[string]*Upload) {
	fields, files := map[string]string{}, map[string]*Upload{}
	_, params, err := mime.ParseMediaType(typ)
	if err != nil {
		return fields, files
	}
	mr := multipart.NewReader(bytes.NewReader(data), params["boundary"])
	for {
		p, err := mr.NextRawPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(p)
		if p.FileName() != "" {
			files[p.FormName()] = &Upload{Name: p.FileName(), Type: p.Header.Get("Content-Type"), Data: b}
		} else {
			fields[p.FormName()] = string(b)
		}
	}
	return fields, files
}

// --- ntfy ---

// NtfyFail is an answer of ntfy's, by the test.
type NtfyFail struct {
	Status int
	Error  string
	Code   int
}

// Ntfy takes ntfy's JSON publishing, with a token, and a PUT of an
// attachment to a topic, its fields in headers (RFC 2047); with
// attachments off, a PUT is answered as ntfy does without an
// attachment-cache-dir (400, 40014).
type Ntfy struct {
	URL string

	mu          sync.Mutex
	messages    []map[string]any
	fail        []NtfyFail
	auth        []string
	puts        []string
	attachments bool
	srv         *http.Server
}

var topicPath = regexp.MustCompile(`^/[A-Za-z0-9_-]{1,64}$`)

// NewNtfy starts a fake ntfy for a token.
func NewNtfy(token string) (*Ntfy, error) {
	n := &Ntfy{attachments: true}
	srv, url, err := serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		n.mu.Lock()
		n.auth = append(n.auth, r.Header.Get("Authorization"))
		n.mu.Unlock()
		put := r.Method == http.MethodPut && topicPath.MatchString(r.URL.Path)
		if !put && (r.Method != http.MethodPost || r.URL.Path != "/") {
			w.WriteHeader(404)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			reply(w, 403, map[string]any{"code": 40301, "http": 403, "error": "forbidden"})
			return
		}
		n.mu.Lock()
		if put {
			n.puts = append(n.puts, r.URL.Path[1:])
		}
		var f *NtfyFail
		if len(n.fail) > 0 {
			f = &n.fail[0]
			n.fail = n.fail[1:]
		}
		attachments := n.attachments
		n.mu.Unlock()
		if f != nil {
			res := map[string]any{"http": f.Status, "error": f.Error}
			if f.Code != 0 {
				res["code"] = f.Code
			}
			reply(w, f.Status, res)
			return
		}
		var m map[string]any
		if put {
			if !attachments {
				reply(w, 400, map[string]any{"code": 40014, "http": 400, "error": "invalid request: attachments not allowed"})
				return
			}
			h := func(k string) (string, bool) {
				v, ok := r.Header[http.CanonicalHeaderKey(k)]
				if !ok {
					return "", false
				}
				return v[0], true
			}
			m = map[string]any{"topic": r.URL.Path[1:]}
			msg, _ := h("x-message")
			m["message"] = Unword(msg)
			if v, ok := h("x-title"); ok && v != "" {
				m["title"] = Unword(v)
			}
			pr, _ := h("x-priority")
			p, _ := strconv.ParseFloat(pr, 64)
			m["priority"] = p
			if v, ok := h("x-tags"); ok && Unword(v) != "" {
				tags := []any{}
				for _, t := range strings.Split(Unword(v), ",") {
					tags = append(tags, t)
				}
				m["tags"] = tags
			}
			if v, ok := h("x-click"); ok && v != "" {
				m["click"] = Unword(v)
			}
			if v, ok := h("x-actions"); ok && Unword(v) != "" {
				var a any
				_ = json.Unmarshal([]byte(Unword(v)), &a)
				m["actions"] = a
			}
			name, _ := h("x-filename")
			m["attachment"] = map[string]any{"name": name, "type": r.Header.Get("Content-Type"), "size": float64(len(raw)), "data": raw}
		} else {
			_ = json.Unmarshal(raw, &m)
		}
		n.mu.Lock()
		n.messages = append(n.messages, m)
		id := len(n.messages)
		n.mu.Unlock()
		reply(w, 200, map[string]any{"id": "m" + strconv.Itoa(id), "event": "message"})
	}), nil)
	if err != nil {
		return nil, err
	}
	n.srv, n.URL = srv, url
	return n, nil
}

// Messages are the messages ntfy took.
func (n *Ntfy) Messages() []map[string]any {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]map[string]any(nil), n.messages...)
}

// Puts are the topics a PUT went to.
func (n *Ntfy) Puts() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.puts...)
}

// Fail queues answers.
func (n *Ntfy) Fail(f ...NtfyFail) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.fail = append(n.fail, f...)
}

// SetAttachments turns the attachments on or off.
func (n *Ntfy) SetAttachments(on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.attachments = on
}

// Close stops the fake.
func (n *Ntfy) Close() { _ = n.srv.Close() }

var encodedWord = regexp.MustCompile(`(?i)=\?utf-8\?([bq])\?([^?]*)\?=`)

// Unword undoes RFC 2047 (=?UTF-8?B?…?= and =?UTF-8?Q?…?=), as ntfy does.
func Unword(h string) string {
	return encodedWord.ReplaceAllStringFunc(h, func(m string) string {
		g := encodedWord.FindStringSubmatch(m)
		if strings.EqualFold(g[1], "b") {
			b, _ := base64.StdEncoding.DecodeString(g[2])
			return string(b)
		}
		return qDecode(g[2])
	})
}

func qDecode(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '=' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

// --- SMTP ---

// Mail is a mail the sink took.
type Mail struct {
	From string
	To   []string
	Data string
	User string
}

// SMTP is an SMTP server that keeps what it gets: EHLO, AUTH PLAIN or
// LOGIN (with the user and password given, when given), MAIL, RCPT, DATA;
// a message past Max bytes (when set) is refused, 552, as a server with
// a size limit does.
type SMTP struct {
	Port int

	mu      sync.Mutex
	mails   []Mail
	max     int
	refused int
	ln      net.Listener
}

// NewSMTP starts a sink; user and pass empty: no login needed.
func NewSMTP(user, pass string) (*SMTP, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &SMTP{Port: ln.Addr().(*net.TCPAddr).Port, ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.session(c, user, pass)
		}
	}()
	return s, nil
}

func (s *SMTP) session(c net.Conn, user, pass string) {
	defer c.Close()
	w := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	authed := user == ""
	cur := Mail{}
	state := "cmd"
	loginUser := ""
	check := func(u, p string) {
		if user == "" || (u == user && p == pass) {
			authed = true
			cur.User = u
			w("235 2.7.0 Authentication successful")
		} else {
			w("535 5.7.8 Authentication credentials invalid")
		}
		state = "cmd"
	}
	b64 := func(x string) string { d, _ := base64.StdEncoding.DecodeString(x); return string(d) }
	w("220 sink ESMTP")
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := c.Read(tmp)
		if err != nil {
			return
		}
		buf = append(buf, tmp[:n]...)
		for {
			i := bytes.Index(buf, []byte("\r\n"))
			if i < 0 {
				break
			}
			line := string(buf[:i])
			buf = buf[i+2:]
			switch state {
			case "data":
				if line == "." {
					s.mu.Lock()
					if s.max > 0 && len(cur.Data) > s.max {
						s.refused++
						s.mu.Unlock()
						w("552 5.3.4 Message size exceeds fixed maximum message size")
					} else {
						s.mails = append(s.mails, cur)
						s.mu.Unlock()
						w("250 2.0.0 OK queued")
					}
					cur = Mail{User: cur.User}
					state = "cmd"
				} else {
					if strings.HasPrefix(line, "..") {
						line = line[1:]
					}
					cur.Data += line + "\r\n"
				}
				continue
			case "plain":
				parts := strings.Split(b64(line), "\x00")
				if len(parts) < 3 {
					parts = append(parts, "", "", "")
				}
				check(parts[1], parts[2])
				continue
			case "login-user":
				loginUser = b64(line)
				state = "login-pass"
				w("334 UGFzc3dvcmQ6")
				continue
			case "login-pass":
				check(loginUser, b64(line))
				continue
			}
			verb, rest, _ := strings.Cut(line, " ")
			args := strings.Fields(rest)
			switch strings.ToUpper(verb) {
			case "EHLO":
				_, _ = c.Write([]byte("250-sink\r\n250-AUTH PLAIN LOGIN\r\n250-8BITMIME\r\n250 SMTPUTF8\r\n"))
			case "HELO":
				w("250 sink")
			case "AUTH":
				switch {
				case len(args) > 0 && strings.EqualFold(args[0], "PLAIN"):
					if len(args) > 1 {
						parts := strings.Split(b64(args[1]), "\x00")
						if len(parts) < 3 {
							parts = append(parts, "", "", "")
						}
						check(parts[1], parts[2])
					} else {
						state = "plain"
						w("334 ")
					}
				case len(args) > 0 && strings.EqualFold(args[0], "LOGIN"):
					state = "login-user"
					w("334 VXNlcm5hbWU6")
				default:
					w("504 5.5.4 Unrecognized authentication type")
				}
			case "MAIL":
				if !authed {
					w("530 5.7.0 Authentication required")
					break
				}
				cur.From = regexp.MustCompile(`(?i)^MAIL FROM:\s*`).ReplaceAllString(line, "")
				w("250 2.1.0 OK")
			case "RCPT":
				cur.To = append(cur.To, regexp.MustCompile(`(?i)^RCPT TO:\s*`).ReplaceAllString(line, ""))
				w("250 2.1.5 OK")
			case "DATA":
				state = "data"
				w("354 End data with <CR><LF>.<CR><LF>")
			case "RSET", "NOOP":
				w("250 OK")
			case "QUIT":
				w("221 bye")
				return
			default:
				w("502 5.5.2 Command not recognized")
			}
		}
	}
}

// Mails are the mails taken.
func (s *SMTP) Mails() []Mail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Mail(nil), s.mails...)
}

// SetMax sets the most a message may be (0: no most).
func (s *SMTP) SetMax(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.max = n
}

// Refused counts the messages refused for their size.
func (s *SMTP) Refused() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refused
}

// Close stops the sink.
func (s *SMTP) Close() { _ = s.ln.Close() }

// --- gosidian ---

// Resumed is what a run got at its resume address.
type Resumed struct {
	Run  string
	Key  string
	Step *string
	Body map[string]any
}

// Gosidian is gosidian's resume address: it keeps what a run got, and
// answers what the test says (200 by default); and its file tickets
// (/api/v1/run-files/<ticket>), as a node with file_refs gets them: Ref
// hands a file, Fetched counts the GETs of each ticket.
type Gosidian struct {
	URL string

	mu      sync.Mutex
	resumes []Resumed
	answers []int
	files   map[string][]byte
	fetched []string
	srv     *http.Server
}

var (
	ticketRE = regexp.MustCompile(`^/api/v1/run-files/([0-9a-f]{32})$`)
	resumeRE = regexp.MustCompile(`^/api/v1/runs/([^/]+)/resume$`)
)

// NewGosidian starts a fake gosidian.
func NewGosidian(at *Listen) (*Gosidian, error) {
	g := &Gosidian{files: map[string][]byte{}}
	srv, url, err := serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m := ticketRE.FindStringSubmatch(r.URL.Path); m != nil && r.Method == http.MethodGet {
			g.mu.Lock()
			g.fetched = append(g.fetched, m[1])
			f, ok := g.files[m[1]]
			g.mu.Unlock()
			if !ok {
				reply(w, 404, map[string]any{"error": map[string]any{"code": "not_found", "message": "no such file ticket"}})
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.Itoa(len(f)))
			_, _ = w.Write(f)
			return
		}
		m := resumeRE.FindStringSubmatch(r.URL.Path)
		raw, _ := io.ReadAll(r.Body)
		if m == nil || r.Method != http.MethodPost {
			w.WriteHeader(404)
			return
		}
		g.mu.Lock()
		status := 200
		if len(g.answers) > 0 {
			status = g.answers[0]
			g.answers = g.answers[1:]
		}
		if status == 200 {
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			q := r.URL.Query()
			var step *string
			if v, ok := q["step"]; ok {
				step = &v[0]
			}
			g.resumes = append(g.resumes, Resumed{Run: m[1], Key: q.Get("key"), Step: step, Body: body})
		}
		g.mu.Unlock()
		if status == 200 {
			reply(w, 200, map[string]any{"run": map[string]any{"id": m[1], "status": "running"}})
		} else {
			reply(w, status, map[string]any{"error": map[string]any{"code": "conflict", "message": "no step waits"}})
		}
	}), at)
	if err != nil {
		return nil, err
	}
	g.srv, g.URL = srv, url
	return g, nil
}

// Ref hands a file of the project as gosidian does, by reference; lie
// changes what the reference says.
func (g *Gosidian) Ref(name string, data []byte, lie map[string]any) map[string]any {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	ticket := hex.EncodeToString(b)
	g.mu.Lock()
	g.files[ticket] = data
	g.mu.Unlock()
	ref := map[string]any{"name": name, "mime": "image/png", "size": len(data), "sha256": SHA256(data), "url": g.URL + "/api/v1/run-files/" + ticket}
	for k, v := range lie {
		ref[k] = v
	}
	return ref
}

// TicketOf is a reference's ticket.
func TicketOf(ref map[string]any) string {
	u, _ := ref["url"].(string)
	return u[strings.LastIndexByte(u, '/')+1:]
}

// Resumes are the answers runs got.
func (g *Gosidian) Resumes() []Resumed {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]Resumed(nil), g.resumes...)
}

// Answer queues the statuses of the next resumes.
func (g *Gosidian) Answer(statuses ...int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.answers = append(g.answers, statuses...)
}

// Fetched are the tickets fetched, one a GET.
func (g *Gosidian) Fetched() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.fetched...)
}

// Forget takes a ticket back; ForgetAll every one.
func (g *Gosidian) Forget(ticket string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.files, ticket)
}

// ForgetAll takes every ticket back.
func (g *Gosidian) ForgetAll() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.files = map[string][]byte{}
}

// Close stops the fake.
func (g *Gosidian) Close() { _ = g.srv.Close() }
