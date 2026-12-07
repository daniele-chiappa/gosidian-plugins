package main

// Email: the preset's SMTP server (STARTTLS required by default, TLS on
// 465, none only when the preset says so), its user and password from
// files, one text/plain message per destination. A node's image is an
// attachment (multipart/mixed: the text/plain part as without it, then the
// image, its bytes given, never a path or an address); a server that
// refuses the size (552) gets the message without it.
//
// The plugin wrote its mails with nodemailer when it was JavaScript; this
// writes them the same way with the standard library: the headers in the
// same order (Auto-Submitted, X-Priority and Importance first, then From,
// To, Subject, Message-ID, Date, MIME-Version, Content-Type), a subject or
// a sender's name that is not plain ASCII as RFC 2047 encoded words (Q
// when the text is mostly Latin, else B), the text 7bit when it is plain
// ASCII in short lines, else quoted-printable or base64 by the same rule;
// and it speaks SMTP as nodemailer did (smtp.go): EHLO with its name,
// STARTTLS required (or TLS from the start, or none), AUTH PLAIN or LOGIN
// when the server offers AUTH, the errors in nodemailer's words.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The SMTP errors worth a second try: the connection, a timeout, a server
// that says to try later (4xx).
var mailRetryCodes = map[string]bool{"ECONNECTION": true, "ETIMEDOUT": true, "ESOCKET": true, "EDNS": true, "ECONNREFUSED": true}

// MailError is a mail that did not go; TooBig: the server refused its
// size (552).
type MailError struct {
	ChannelError
	TooBig bool
}

// Email is the channel email.
type Email struct {
	env      *Env
	cfg      *EmailConfig
	user     string
	password string
	// name is the name the plugin gives itself in EHLO: the machine's,
	// when it is a domain, else [127.0.0.1].
	name string
	// dial is how it reaches the server (tests may change it).
	dial func(ctx context.Context) (*smtpConn, error)
}

// NewEmail is the channel of a preset's SMTP server.
func NewEmail(env *Env, user, password string) *Email {
	e := &Email{env: env, cfg: env.Preset.Channels.Email, user: user, password: password, name: ehloName()}
	return e
}

func ehloName() string {
	h, err := os.Hostname()
	if err != nil || !strings.Contains(h, ".") {
		return "[127.0.0.1]"
	}
	if regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}$`).MatchString(h) {
		return "[" + h + "]"
	}
	return h
}

func (m *Email) Name() string { return "email" }

func (m *Email) Reaches(d Dest) bool {
	if d.Kind == "person" {
		return d.Person.Email != ""
	}
	return d.Room.Email != ""
}

func (m *Email) Send(ctx context.Context, o Outgoing) (Sent, error) {
	d := o.Dest
	var to string
	if d.Kind == "person" {
		to = d.Person.Email
	} else {
		to = d.Room.Email
	}
	s := m.env.Preset
	label := ""
	switch o.Priority {
	case "urgent":
		label = s.S("urgent")
	case "high":
		label = s.S("high")
	}
	topic := ""
	if d.Kind == "room" && d.Topic != "" {
		topic = "[" + d.Topic + "]"
	}
	subj := o.Title
	if subj == "" {
		subj = capUnits(strings.SplitN(o.Text, "\n", 2)[0], 120)
	}
	subject := strings.Join(nonEmpty(label, topic, subj), " ")
	choices, answer := "", ""
	if o.Question != nil {
		choices = strings.Join(o.Question.Choices, " / ")
		if o.Question.AnswerURL != "" {
			answer = fill(s.S("answer_at"), map[string]string{"url": o.Question.AnswerURL})
		}
	}
	tail := lines(choices, o.Link, answer)
	text := lines(capUnits(o.Text, max(s.Limits.Text.Email-units(tail)-2, 100)), tail) + "\n"
	important := o.Priority == "high" || o.Priority == "urgent"
	send := func(withImage bool) error {
		_, err := tryTwice(func() (struct{}, error) {
			var att *Image
			if withImage {
				att = o.Image
			}
			msg := composeMail(m.cfg.From, to, subject, text, important, att, time.Now())
			return struct{}{}, m.deliver(ctx, msg)
		}, 5)
		return err
	}
	if o.Image == nil {
		return Sent{}, send(false)
	}
	err := send(true)
	if err == nil {
		return Sent{Image: "sent"}, nil
	}
	var me *MailError
	if !(errors.As(err, &me) && me.TooBig) {
		return Sent{}, err
	}
	if err := send(false); err != nil {
		return Sent{}, err
	}
	return Sent{Image: "dropped", Note: "the SMTP server refused the message with the image (" + me.Error() + "): sent without it"}, nil
}

// deliver hands one mail to the server, and says why it did not go in
// nodemailer's words: email: <code> <reply code>: <what>.
func (m *Email) deliver(ctx context.Context, msg *mailMessage) error {
	err := smtpSend(ctx, smtpOptions{
		Host: m.cfg.Host, Port: m.cfg.Port, Security: m.cfg.Security, Name: m.name,
		User: m.user, Password: m.password,
		ConnectionTimeout: 15 * time.Second, GreetingTimeout: 15 * time.Second, SocketTimeout: 30 * time.Second,
	}, msg.from, []string{msg.to}, msg.data)
	if err == nil {
		return nil
	}
	var se *smtpError
	if !errors.As(err, &se) {
		se = &smtpError{Code: "error", Message: err.Error()}
	}
	text := "email: " + se.Code
	if se.ResponseCode != 0 {
		text += " " + itoa(se.ResponseCode)
	}
	text = sliceUnits(redact(text+": "+se.Message), 300)
	retry := mailRetryCodes[se.Code] || (se.ResponseCode >= 400 && se.ResponseCode < 500)
	tooBig := se.ResponseCode == 552 || (se.Code == "EMESSAGE" && strings.Contains(strings.ToLower(se.Message), "larger than allowed"))
	return &MailError{ChannelError: ChannelError{Msg: text, Retry: retry, After: 1}, TooBig: tooBig}
}

// mailMessage is a mail, its envelope and its bytes.
type mailMessage struct {
	from string
	to   string
	data []byte
}

// composeMail writes a mail: text/plain, or multipart/mixed with the image
// attached; lines end in CRLF.
func composeMail(from, to, subject, text string, important bool, image *Image, now time.Time) *mailMessage {
	fromAddr, fromHeader := parseFrom(from)
	var h []string
	h = append(h, "Auto-Submitted: auto-generated")
	if important {
		h = append(h, "X-Priority: 1 (Highest)", "Importance: high")
	}
	h = append(h, "From: "+fromHeader, "To: "+to, foldHeader("Subject: "+encodeWords(subject)))
	h = append(h, "Message-ID: <"+messageUUID()+"@"+domainOf(fromAddr)+">")
	enc := textEncoding(text)
	if image == nil {
		h = append(h, "Content-Transfer-Encoding: "+enc)
	}
	h = append(h, "Date: "+now.UTC().Format("Mon, 02 Jan 2006 15:04:05")+" +0000", "MIME-Version: 1.0")
	var body bytes.Buffer
	if image == nil {
		h = append(h, "Content-Type: text/plain; charset=utf-8")
		body.WriteString(encodeBody(text, enc))
	} else {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		boundary := "--_NmP-" + hex.EncodeToString(b) + "-Part_1"
		h = append(h, `Content-Type: multipart/mixed; boundary="`+boundary+`"`)
		body.WriteString("--" + boundary + "\r\n")
		body.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: " + enc + "\r\n\r\n")
		body.WriteString(encodeBody(text, enc))
		body.WriteString("\r\n--" + boundary + "\r\n")
		body.WriteString("Content-Type: " + image.MIME + "; name=" + paramValue(image.Name) + "\r\n")
		body.WriteString("Content-Transfer-Encoding: base64\r\n")
		body.WriteString("Content-Disposition: attachment; filename=" + paramValue(image.Name) + "\r\n\r\n")
		body.WriteString(base64Lines(image.Data))
		body.WriteString("\r\n--" + boundary + "--\r\n")
	}
	var out bytes.Buffer
	for _, line := range h {
		out.WriteString(line + "\r\n")
	}
	out.WriteString("\r\n")
	out.Write(body.Bytes())
	return &mailMessage{from: fromAddr, to: to, data: out.Bytes()}
}

// parseFrom reads the preset's from: the envelope's address, and the
// header (its name quoted or encoded when it must be).
func parseFrom(from string) (string, string) {
	a, err := mail.ParseAddress(from)
	if err != nil {
		return jsTrim(from), jsTrim(from)
	}
	if a.Name == "" {
		return a.Address, a.Address
	}
	return a.Address, encodeAddressName(a.Name) + " <" + a.Address + ">"
}

var plainName = regexp.MustCompile(`^[\w ]*$`)

func encodeAddressName(name string) string {
	if plainName.MatchString(name) {
		return name
	}
	if regexp.MustCompile(`^[\x20-\x7e]*$`).MatchString(name) {
		return `"` + strings.ReplaceAll(strings.ReplaceAll(name, `\`, `\\`), `"`, `\"`) + `"`
	}
	return encodeWord(name, wordEncoding(name))
}

func domainOf(addr string) string {
	if i := strings.LastIndexByte(addr, '@'); i >= 0 && i+1 < len(addr) {
		return addr[i+1:]
	}
	return "localhost"
}

func messageUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	x := hex.EncodeToString(b)
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}

// wordEncoding is the encoding of a text that is not plain: Q when it has
// more Latin letters than other characters, else B.
func wordEncoding(s string) string {
	nonLatin, latin := 0, 0
	for _, r := range s {
		n := 1
		if r >= 0x10000 {
			n = 2
		}
		switch {
		case r <= 0x08 || r == 0x0b || r == 0x0c || (r >= 0x0e && r <= 0x1f) || r >= 0x80:
			nonLatin += n
		case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'):
			latin++
		}
	}
	if nonLatin < latin {
		return "Q"
	}
	return "B"
}

// encodeWords encodes a header's text when it holds a quote or anything
// but ASCII: the whole of it, in words of 40 characters at most.
func encodeWords(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return r == '"' || r >= 0x80 }) {
		return s
	}
	return encodeWord(s, wordEncoding(s))
}

func encodeWord(s, enc string) string {
	const maxLen = 40
	var words []string
	if enc == "Q" {
		cur := ""
		for _, r := range s {
			var buf [4]byte
			n := utf8.EncodeRune(buf[:], r)
			e := ""
			for _, b := range buf[:n] {
				switch {
				case b == ' ':
					e += "_"
				case (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || strings.IndexByte("!*+-/", b) >= 0:
					e += string(rune(b))
				default:
					e += "=" + strings.ToUpper(hex2(b))
				}
			}
			if cur != "" && len(cur)+len(e) > maxLen {
				words = append(words, cur)
				cur = ""
			}
			cur += e
		}
		words = append(words, cur)
	} else {
		limit := maxLen / 4 * 3
		cur := ""
		for _, r := range s {
			if cur != "" && len(cur)+utf8.RuneLen(r) > limit {
				words = append(words, base64.StdEncoding.EncodeToString([]byte(cur)))
				cur = ""
			}
			cur += string(r)
		}
		words = append(words, base64.StdEncoding.EncodeToString([]byte(cur)))
	}
	for i, w := range words {
		words[i] = "=?UTF-8?" + enc + "?" + w + "?="
	}
	return strings.Join(words, " ")
}

// foldHeader folds a header's line at its spaces, at 76 characters.
func foldHeader(line string) string {
	if len(line) <= 76 {
		return line
	}
	parts := strings.Split(line, " ")
	var out []string
	cur := parts[0]
	for _, p := range parts[1:] {
		if len(cur)+1+len(p) > 76 {
			out = append(out, cur)
			cur = p
			continue
		}
		cur += " " + p
	}
	out = append(out, cur)
	return strings.Join(out, "\r\n ")
}

// textEncoding is how the text goes: 7bit when it is plain ASCII in lines
// of 76 characters at most, else quoted-printable or base64.
func textEncoding(text string) string {
	plain := !strings.ContainsFunc(text, func(r rune) bool {
		return r <= 0x08 || r == 0x0b || r == 0x0c || (r >= 0x0e && r <= 0x1f) || r >= 0x80
	})
	long := units(text) > 128*1024
	if !long {
		for _, l := range strings.Split(text, "\n") {
			if units(l) > 76 {
				long = true
				break
			}
		}
	}
	if plain && !long {
		return "7bit"
	}
	if wordEncoding(text) == "Q" {
		return "quoted-printable"
	}
	return "base64"
}

func encodeBody(text, enc string) string {
	switch enc {
	case "quoted-printable":
		var b bytes.Buffer
		w := quotedprintable.NewWriter(&b)
		_, _ = w.Write([]byte(text))
		_ = w.Close()
		return b.String()
	case "base64":
		return base64Lines([]byte(text))
	}
	return strings.ReplaceAll(text, "\n", "\r\n")
}

func base64Lines(data []byte) string {
	s := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

var paramSpecial = regexp.MustCompile(`[\s'"\\;:/=(),<>@\[\]?]|^-`)

// paramValue is a parameter's value, quoted when it must be.
func paramValue(v string) string {
	if paramSpecial.MatchString(v) {
		return jsString(v)
	}
	return v
}
