package main

// SMTP, as the plugin speaks it to the preset's server: a connection (TLS
// from the start, or plain and then STARTTLS, which is then required, or
// plain only), the greeting, EHLO (HELO when the server takes no EHLO),
// AUTH PLAIN or LOGIN when the server offers AUTH and the preset has a
// user, MAIL FROM, RCPT TO, DATA, QUIT. net/smtp would add BODY=8BITMIME
// and SMTPUTF8 to every MAIL FROM, and its PLAIN refuses a server without
// TLS that is not on localhost, which a relay on the LAN (security: none)
// is; nodemailer did neither. Its failures are said as nodemailer's
// (ECONNECTION, ESOCKET, ETIMEDOUT, ETLS, EAUTH, EENVELOPE, EMESSAGE,
// EPROTOCOL, with the server's reply).

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

type smtpOptions struct {
	Host              string
	Port              int
	Security          string // starttls, tls, none
	Name              string
	User              string
	Password          string
	ConnectionTimeout time.Duration
	GreetingTimeout   time.Duration
	SocketTimeout     time.Duration
	// TLSConfig, for the tests: a server of their own.
	TLSConfig *tls.Config
}

// smtpError is nodemailer's error: a code, the message, the server's
// reply and its code.
type smtpError struct {
	Code         string
	Message      string
	ResponseCode int
}

func (e *smtpError) Error() string { return e.Message }

func smtpFail(code, msg, reply string) *smtpError {
	e := &smtpError{Code: code, Message: msg}
	if reply != "" {
		e.Message += ": " + reply
		if n, err := strconv.Atoi(firstDigits(reply)); err == nil {
			e.ResponseCode = n
		}
	}
	return e
}

func firstDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// idleConn is a connection whose deadline moves on with each read and
// write: socketTimeout is the inactivity a session may have; until, when
// set, is a fixed one (the greeting's).
type idleConn struct {
	net.Conn
	idle  time.Duration
	until time.Time
}

func (c *idleConn) deadline() {
	if !c.until.IsZero() {
		_ = c.Conn.SetDeadline(c.until)
		return
	}
	_ = c.Conn.SetDeadline(time.Now().Add(c.idle))
}

func (c *idleConn) Read(b []byte) (int, error) {
	c.deadline()
	return c.Conn.Read(b)
}

func (c *idleConn) Write(b []byte) (int, error) {
	c.deadline()
	return c.Conn.Write(b)
}

type smtpConn struct {
	conn   net.Conn
	text   *textproto.Conn
	opts   smtpOptions
	secure bool
	ext    map[string]string
	auth   []string
}

// reply reads the server's reply: its code and its text, lines joined as
// nodemailer has them.
func (c *smtpConn) reply() (int, string, error) {
	var lines []string
	code := 0
	for {
		line, err := c.text.ReadLine()
		if err != nil {
			return 0, "", err
		}
		lines = append(lines, line)
		if len(line) < 4 || line[3] != '-' {
			code, _ = strconv.Atoi(firstDigits(line))
			break
		}
	}
	return code, strings.Join(lines, "\n"), nil
}

func (c *smtpConn) cmd(line string) (int, string, error) {
	if err := c.text.PrintfLine("%s", line); err != nil {
		return 0, "", err
	}
	return c.reply()
}

// netFail is a failure of the connection, as nodemailer says it.
func netFail(err error, what string) *smtpError {
	var se *smtpError
	if errors.As(err, &se) {
		return se
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return smtpFail("ETIMEDOUT", what, "")
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return smtpFail("ECONNECTION", "Connection closed unexpectedly", "")
	}
	if code := errnoCode(err); code != "" {
		return smtpFail("ESOCKET", sysMessage(err, code), "")
	}
	return smtpFail("ESOCKET", err.Error(), "")
}

// sysMessage is Node's message of a system error: "connect ECONNREFUSED
// 127.0.0.1:25", "read ECONNRESET".
func sysMessage(err error, code string) string {
	var oe *net.OpError
	if errors.As(err, &oe) {
		op := oe.Op
		if op == "dial" {
			op = "connect"
		}
		if oe.Addr != nil && op == "connect" {
			return op + " " + code + " " + oe.Addr.String()
		}
		return op + " " + code
	}
	return code
}

// smtpSend hands one mail to the server.
func smtpSend(ctx context.Context, o smtpOptions, from string, to []string, data []byte) error {
	c, err := smtpConnect(ctx, o)
	if err != nil {
		return err
	}
	defer c.conn.Close()
	if o.User != "" && c.ext["AUTH"] != "" || o.User != "" && c.ext == nil {
		if err := c.login(); err != nil {
			return err
		}
	}
	if err := c.send(from, to, data); err != nil {
		return err
	}
	_, _, _ = c.cmd("QUIT")
	return nil
}

func smtpConnect(ctx context.Context, o smtpOptions) (*smtpConn, error) {
	addr := net.JoinHostPort(o.Host, strconv.Itoa(o.Port))
	dctx, cancel := context.WithTimeout(ctx, o.ConnectionTimeout)
	defer cancel()
	var d net.Dialer
	raw, err := d.DialContext(dctx, "tcp", addr)
	if err != nil {
		var dns *net.DNSError
		if errors.As(err, &dns) {
			return nil, smtpFail("EDNS", dnsMessage(dns), "")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, smtpFail("ETIMEDOUT", "Connection timeout", "")
		}
		return nil, netFail(err, "Connection timeout")
	}
	ic := &idleConn{Conn: raw, idle: o.SocketTimeout}
	conn := net.Conn(ic)
	secure := false
	if o.Security == "tls" {
		tc := tls.Client(raw, o.tlsConfig())
		hctx, cancel := context.WithTimeout(ctx, o.GreetingTimeout)
		err := tc.HandshakeContext(hctx)
		cancel()
		if err != nil {
			raw.Close()
			return nil, smtpFail("ETLS", "Error initiating TLS - "+err.Error(), "")
		}
		ic = &idleConn{Conn: tc, idle: o.SocketTimeout}
		conn = ic
		secure = true
	}
	c := &smtpConn{conn: conn, text: textproto.NewConn(conn), opts: o, secure: secure}
	ic.until = time.Now().Add(o.GreetingTimeout)
	code, msg, err := c.reply()
	ic.until = time.Time{}
	if err != nil {
		conn.Close()
		return nil, netFail(err, "Greeting never received")
	}
	if code != 220 {
		conn.Close()
		return nil, smtpFail("EPROTOCOL", "Invalid greeting. response="+msg, msg)
	}
	if err := c.hello(); err != nil {
		conn.Close()
		return nil, err
	}
	if !c.secure && o.Security == "starttls" {
		code, msg, err := c.cmd("STARTTLS")
		if err != nil {
			conn.Close()
			return nil, netFail(err, "Timeout")
		}
		if code/100 != 2 {
			conn.Close()
			return nil, smtpFail("ETLS", "Error upgrading connection with STARTTLS", msg)
		}
		tc := tls.Client(raw, o.tlsConfig())
		hctx, cancel := context.WithTimeout(ctx, o.GreetingTimeout)
		err = tc.HandshakeContext(hctx)
		cancel()
		if err != nil {
			raw.Close()
			return nil, smtpFail("ETLS", "Error initiating TLS - "+err.Error(), "")
		}
		c.conn = &idleConn{Conn: tc, idle: o.SocketTimeout}
		c.text = textproto.NewConn(c.conn)
		c.secure = true
		if err := c.hello(); err != nil {
			c.conn.Close()
			return nil, err
		}
	}
	return c, nil
}

// tlsConfig checks the server's certificate against the preset's host, a
// name or an address: crypto/tls sends no SNI for an address, and refuses
// to connect with no name to check.
func (o smtpOptions) tlsConfig() *tls.Config {
	if o.TLSConfig != nil {
		cfg := o.TLSConfig.Clone()
		if cfg.ServerName == "" {
			cfg.ServerName = o.Host
		}
		return cfg
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: o.Host}
}

func dnsMessage(e *net.DNSError) string {
	if e.IsNotFound {
		return "queryA ENOTFOUND " + e.Name
	}
	return "queryA EAI_AGAIN " + e.Name
}

// hello is EHLO, or HELO when the server takes no EHLO (and STARTTLS is
// not required).
func (c *smtpConn) hello() error {
	code, msg, err := c.cmd("EHLO " + c.opts.Name)
	if err != nil {
		return netFail(err, "Timeout")
	}
	if code == 421 {
		return smtpFail("ECONNECTION", "Server terminates connection. response="+msg, msg)
	}
	if code/100 != 2 {
		if c.opts.Security == "starttls" && !c.secure {
			return smtpFail("ECONNECTION", "EHLO failed but HELO does not support required STARTTLS. response="+msg, msg)
		}
		code, msg, err = c.cmd("HELO " + c.opts.Name)
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code/100 != 2 {
			return smtpFail("EPROTOCOL", "Invalid HELO. response="+msg, msg)
		}
		// HELO says nothing of AUTH: try it, as nodemailer does.
		c.ext = nil
		return nil
	}
	c.ext = map[string]string{}
	c.auth = nil
	for i, line := range strings.Split(msg, "\n") {
		if i == 0 || len(line) < 4 {
			continue
		}
		kw, args, _ := strings.Cut(strings.TrimSpace(line[4:]), " ")
		kw = strings.ToUpper(kw)
		if k, rest, ok := strings.Cut(kw, "="); ok {
			kw, args = k, rest+" "+args
		}
		c.ext[kw] = strings.TrimSpace(args)
		if kw == "AUTH" {
			if args == "" {
				c.ext[kw] = " "
			}
			for _, m := range strings.FieldsFunc(args, func(r rune) bool { return r == ' ' || r == '\t' || r == '=' }) {
				c.auth = append(c.auth, strings.ToUpper(m))
			}
		}
	}
	return nil
}

// login authenticates: PLAIN, LOGIN or CRAM-MD5, the first the server
// offers in that order; PLAIN when it names none of them.
func (c *smtpConn) login() error {
	method := "PLAIN"
	for _, m := range []string{"PLAIN", "LOGIN", "CRAM-MD5"} {
		if contains(c.auth, m) {
			method = m
			break
		}
	}
	switch method {
	case "CRAM-MD5":
		code, msg, err := c.cmd("AUTH CRAM-MD5")
		if err != nil {
			return netFail(err, "Timeout")
		}
		_, challenge, _ := strings.Cut(msg, " ")
		if code != 334 {
			return smtpFail("EAUTH", "Invalid login sequence while waiting for server challenge string", msg)
		}
		raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(challenge))
		mac := hmac.New(md5.New, []byte(c.opts.Password))
		mac.Write(raw)
		code, msg, err = c.cmd(base64.StdEncoding.EncodeToString([]byte(c.opts.User + " " + hex.EncodeToString(mac.Sum(nil)))))
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code != 235 {
			return smtpFail("EAUTH", `Invalid login sequence while waiting for "235"`, msg)
		}
		return nil
	case "LOGIN":
		code, msg, err := c.cmd("AUTH LOGIN")
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code != 334 {
			return smtpFail("EAUTH", `Invalid login sequence while waiting for "334 VXNlcm5hbWU6"`, msg)
		}
		code, msg, err = c.cmd(base64.StdEncoding.EncodeToString([]byte(c.opts.User)))
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code != 334 {
			return smtpFail("EAUTH", `Invalid login sequence while waiting for "334 UGFzc3dvcmQ6"`, msg)
		}
		code, msg, err = c.cmd(base64.StdEncoding.EncodeToString([]byte(c.opts.Password)))
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code/100 != 2 {
			return smtpFail("EAUTH", "Invalid login", msg)
		}
		return nil
	default:
		resp := base64.StdEncoding.EncodeToString([]byte("\x00" + c.opts.User + "\x00" + c.opts.Password))
		code, msg, err := c.cmd("AUTH PLAIN " + resp)
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code/100 != 2 {
			return smtpFail("EAUTH", "Invalid login", msg)
		}
		return nil
	}
}

// send is MAIL FROM, RCPT TO and DATA. MAIL FROM says SMTPUTF8 when an
// address is not ASCII and the server takes it.
func (c *smtpConn) send(from string, to []string, data []byte) error {
	if from != "" && strings.ContainsAny(from, "\r\n<>") {
		return smtpFail("EENVELOPE", "Invalid sender "+jsString(from), "")
	}
	utf8Addr := !isASCII(from)
	for _, t := range to {
		if t == "" || strings.ContainsAny(t, "\r\n<>") {
			return smtpFail("EENVELOPE", "Invalid recipient "+jsString(t), "")
		}
		if !isASCII(t) {
			utf8Addr = true
		}
	}
	line := "MAIL FROM:<" + from + ">"
	if _, ok := c.ext["SMTPUTF8"]; ok && utf8Addr {
		line += " SMTPUTF8"
	}
	code, msg, err := c.cmd(line)
	if err != nil {
		return netFail(err, "Timeout")
	}
	if code/100 != 2 {
		return smtpFail("EENVELOPE", "Mail command failed", msg)
	}
	accepted := 0
	var deferred, last string
	for _, t := range to {
		code, msg, err := c.cmd("RCPT TO:<" + t + ">")
		if err != nil {
			return netFail(err, "Timeout")
		}
		if code/100 == 2 {
			accepted++
			continue
		}
		last = msg
		if code < 500 && deferred == "" {
			deferred = msg
		}
	}
	if accepted == 0 {
		reply := last
		if deferred != "" {
			reply = deferred
		}
		return smtpFail("EENVELOPE", "Can't send mail - all recipients were rejected", reply)
	}
	code, msg, err = c.cmd("DATA")
	if err != nil {
		return netFail(err, "Timeout")
	}
	if code/100 != 2 && code/100 != 3 {
		return smtpFail("EENVELOPE", "Data command failed", msg)
	}
	w := c.text.DotWriter()
	if _, err := w.Write(data); err != nil {
		return netFail(err, "Timeout")
	}
	if err := w.Close(); err != nil {
		return netFail(err, "Timeout")
	}
	code, msg, err = c.reply()
	if err != nil {
		return netFail(err, "Timeout")
	}
	if code/100 != 2 {
		return smtpFail("EMESSAGE", "Message failed", msg)
	}
	return nil
}
