package main

// The channels' credentials, read from the files the preset names (mounted
// secrets), never from the preset itself or a node. Every text that leaves
// the plugin (a node's output, an error, a log line) goes through redact,
// which takes out each of them, the key of a resume address and the ticket
// of a file gosidian handed.

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
)

// Secrets are the channels' credentials.
type Secrets struct {
	TelegramToken string
	NtfyToken     string
	SMTPUser      string
	SMTPPassword  string
}

var (
	secretsMu sync.RWMutex
	secretSet = map[string]bool{}
	secretOrd []string
)

// remember adds a value to what redact takes out.
func remember(v string) {
	if units(v) < 4 {
		return
	}
	secretsMu.Lock()
	defer secretsMu.Unlock()
	if !secretSet[v] {
		secretSet[v] = true
		secretOrd = append(secretOrd, v)
	}
}

var (
	redactQuery   = regexp.MustCompile(`(?i)([?&](?:key|token|access_token|auth)=)[^&` + jsSpace + `"']+`)
	redactBot     = regexp.MustCompile(`/bot[0-9]+:[A-Za-z0-9_-]+`)
	redactTickets = regexp.MustCompile(`(/run-files/)[A-Za-z0-9_-]+`)
)

// redact takes the secrets out of a text, the key of an address like
// gosidian's resume_url (?key=…) and the ticket of a file's
// (/api/v1/run-files/<ticket>).
func redact(s string) string {
	secretsMu.RLock()
	for _, v := range secretOrd {
		if strings.Contains(s, v) {
			s = strings.ReplaceAll(s, v, "[secret]")
		}
	}
	secretsMu.RUnlock()
	s = redactQuery.ReplaceAllString(s, "${1}[secret]")
	s = redactBot.ReplaceAllString(s, "/bot[secret]")
	return redactTickets.ReplaceAllString(s, "${1}[secret]")
}

// redactAll redacts every string in a value (a log's fields, an output).
func redactAll(v any) any {
	switch x := v.(type) {
	case string:
		return redact(x)
	case *string:
		if x == nil {
			return x
		}
		r := redact(*x)
		return &r
	case []string:
		out := make([]string, len(x))
		for i, s := range x {
			out[i] = redact(s)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = redactAll(e)
		}
		return out
	case *Obj:
		if x == nil {
			return x
		}
		out := NewObj()
		for _, k := range x.keys {
			out.Set(k, redactAll(x.m[k]))
		}
		return out
	case interface{ toJS() any }:
		return redactAll(x.toJS())
	}
	return v
}

// errnoCode is the name Node gives a system error (ENOENT, EACCES…).
func errnoCode(err error) string {
	var en syscall.Errno
	if errors.As(err, &en) {
		if name, ok := errnoNames[en]; ok {
			return name
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "ENOENT"
	case errors.Is(err, fs.ErrPermission):
		return "EACCES"
	}
	return ""
}

var errnoNames = map[syscall.Errno]string{
	syscall.ENOENT: "ENOENT", syscall.EACCES: "EACCES", syscall.EISDIR: "EISDIR", syscall.ENOTDIR: "ENOTDIR",
	syscall.EPERM: "EPERM", syscall.ELOOP: "ELOOP", syscall.EMFILE: "EMFILE", syscall.EIO: "EIO",
	syscall.ECONNREFUSED: "ECONNREFUSED", syscall.ECONNRESET: "ECONNRESET", syscall.ETIMEDOUT: "ETIMEDOUT",
	syscall.EHOSTUNREACH: "EHOSTUNREACH", syscall.ENETUNREACH: "ENETUNREACH", syscall.EPIPE: "EPIPE",
	syscall.ECONNABORTED: "ECONNABORTED", syscall.EADDRNOTAVAIL: "EADDRNOTAVAIL",
}

// readSecretFile reads a credential; secret: redact takes it out (the SMTP
// user is not one: it is often the sender's address, or a common word).
func readSecretFile(file, what string, secret bool) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		code := errnoCode(err)
		if code == "" {
			code = "error"
		}
		return "", errors.New(what + ": " + file + " cannot be read (" + code + ")")
	}
	v := jsTrim(strings.ToValidUTF8(string(b), "\uFFFD"))
	if v == "" {
		return "", errors.New(what + ": " + file + " is empty")
	}
	if strings.ContainsAny(v, "\r\n") {
		return "", errors.New(what + ": " + file + " holds more than one line")
	}
	if secret {
		remember(v)
	}
	return v, nil
}

var botToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]{20,}$`)

// loadSecrets reads the files of the channels the preset has; a missing or
// empty one stops the plugin at start, saying which.
func loadSecrets(p *Preset) (Secrets, error) {
	var s Secrets
	var err error
	c := p.Channels
	if c.Telegram != nil {
		if s.TelegramToken, err = readSecretFile(c.Telegram.TokenFile, "channels.telegram.token_file", true); err != nil {
			return s, err
		}
		if !botToken.MatchString(s.TelegramToken) {
			return s, errors.New("channels.telegram.token_file: " + c.Telegram.TokenFile + " does not hold a bot's token (<id>:<secret>, as BotFather gives it)")
		}
	}
	if c.Ntfy != nil && c.Ntfy.TokenFile != "" {
		if s.NtfyToken, err = readSecretFile(c.Ntfy.TokenFile, "channels.ntfy.token_file", true); err != nil {
			return s, err
		}
	}
	if c.Email != nil && c.Email.UserFile != "" {
		if s.SMTPUser, err = readSecretFile(c.Email.UserFile, "channels.email.user_file", false); err != nil {
			return s, err
		}
		if s.SMTPPassword, err = readSecretFile(c.Email.PasswordFile, "channels.email.password_file", true); err != nil {
			return s, err
		}
	}
	return s, nil
}
