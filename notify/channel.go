package main

// What a channel is to the plugin: it sends a message, already made plain,
// to a destination of the preset (a person or a room) and says what it
// sent, or fails with a ChannelError, which says why with no secret in it.
// A new channel (a self-hosted chat, Nextcloud) is one more of these, a
// setting of the people and the rooms, and its credentials in a file.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
)

// Dest is a destination of the preset: a person, or a room (and one of
// its topics).
type Dest struct {
	Kind   string // "person" or "room"
	Key    string
	Person *Person
	Room   *Room
	Topic  string
}

// Question is what a channel shows of a question: its id and choices;
// AnswerURL, the person's reply page (none in a room); Buttons,
// Telegram's (its updates are taken).
type OutQuestion struct {
	ID        string
	Choices   []string
	AnswerURL string
	Buttons   bool
}

// Outgoing is a message for a destination.
type Outgoing struct {
	Dest     Dest
	Title    string
	Text     string
	Link     string
	Priority string
	Question *OutQuestion
	// Image: the node's image, its bytes checked. A channel sends it with
	// the message, or the message without it, saying why.
	Image *Image
}

// Sent is what a channel sent.
type Sent struct {
	// Telegram: a Telegram message, whose buttons change once the question
	// is decided.
	Telegram *TelegramRef
	// Image: with an image, "sent" with the message, or "dropped" (the
	// server took the message, not the image), Note saying why.
	Image string
	Note  string
}

// Channel sends messages on one channel.
type Channel interface {
	Name() string
	// Reaches is true when the channel has an address for the
	// destination.
	Reaches(d Dest) bool
	Send(ctx context.Context, o Outgoing) (Sent, error)
}

// ChannelError is a send that failed. Retry: a second try may work (the
// network, a busy server). After: seconds the server asked to wait
// (Telegram's retry_after).
type ChannelError struct {
	Msg   string
	Retry bool
	After float64
}

func (e *ChannelError) Error() string { return e.Msg }

// retryable is an error a second try may help, and the wait it asks.
type retryable interface {
	retryAfter() (bool, float64)
}

func (e *ChannelError) retryAfter() (bool, float64) { return e.Retry, e.After }

// causeOf says why a request failed, without its address: the system's
// code (ECONNREFUSED, ENOTFOUND), a timeout, or what else Node's fetch
// would say.
func causeOf(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		if dns.IsNotFound {
			return "ENOTFOUND"
		}
		if dns.IsTimeout {
			return "EAI_AGAIN"
		}
		return "EAI_AGAIN"
	}
	if code := errnoCode(err); code != "" {
		return code
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timed out"
	}
	var ua x509.UnknownAuthorityError
	if errors.As(err, &ua) {
		return "UNABLE_TO_VERIFY_LEAF_SIGNATURE"
	}
	var hn x509.HostnameError
	if errors.As(err, &hn) {
		return "ERR_TLS_CERT_ALTNAME_INVALID"
	}
	var ci x509.CertificateInvalidError
	if errors.As(err, &ci) {
		if ci.Reason == x509.Expired {
			return "CERT_HAS_EXPIRED"
		}
		return "CERT_INVALID"
	}
	var rec tls.RecordHeaderError
	if errors.As(err, &rec) {
		return "ERR_SSL_WRONG_VERSION_NUMBER"
	}
	if errors.Is(err, errRedirect) {
		return "unexpected redirect"
	}
	if errors.Is(err, errBodyTooBig) {
		return "the network failed"
	}
	return "the network failed"
}

var errRedirect = errors.New("unexpected redirect")
var errBodyTooBig = errors.New("too much")

// noRedirects is a client that follows no redirect (fetch's redirect:
// "error").
func noRedirects() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect }}
}

// tryTwice tries a send again once when its error says it may work: at
// once for the network, after the wait a server asked for (at most maxWait
// seconds; longer, the error stands).
func tryTwice[T any](fn func() (T, error), maxWait float64) (T, error) {
	v, err := fn()
	if err == nil {
		return v, nil
	}
	var r retryable
	if !errors.As(err, &r) {
		return v, err
	}
	retry, after := r.retryAfter()
	if !retry || after > maxWait {
		return v, err
	}
	wait := after
	if wait < 0.5 {
		wait = 0.5
	}
	time.Sleep(time.Duration(wait * float64(time.Second)))
	return fn()
}

// lines joins the parts of a message that are there, a blank line apart.
func lines(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, "\n\n")
}
