package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A server named by its address is reached over TLS, from the start and
// with STARTTLS, its certificate checked for that address: one that does
// not name it is refused.
func TestSMTPOverTLSAtAnAddress(t *testing.T) {
	web := httptest.NewTLSServer(nil) // for its certificate, of 127.0.0.1
	defer web.Close()
	roots := x509.NewCertPool()
	roots.AddCert(web.Certificate())
	cert := web.TLS.Certificates[0]

	serve := func(security string) int {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go smtpOverTLS(c, cert, security == "tls")
			}
		}()
		return ln.Addr().(*net.TCPAddr).Port
	}
	for _, security := range []string{"tls", "starttls"} {
		o := smtpOptions{Host: "127.0.0.1", Port: serve(security), Security: security, Name: "test",
			ConnectionTimeout: 5 * time.Second, GreetingTimeout: 5 * time.Second, SocketTimeout: 5 * time.Second,
			TLSConfig: &tls.Config{RootCAs: roots}}
		if err := smtpSend(context.Background(), o, "a@example.com", []string{"b@example.com"}, []byte("Subject: x\r\n\r\nx\r\n")); err != nil {
			t.Errorf("%s: %v", security, err)
		}
		o.TLSConfig = nil // the system's authorities do not know it
		if err := smtpSend(context.Background(), o, "a@example.com", []string{"b@example.com"}, nil); err == nil || !strings.Contains(err.Error(), "certificate") {
			t.Errorf("%s, a certificate of no authority: %v", security, err)
		}
	}
}

// smtpOverTLS takes one mail.
func smtpOverTLS(c net.Conn, cert tls.Certificate, first bool) {
	defer func() { c.Close() }()
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	if first {
		c = tls.Server(c, cfg)
	}
	r := bufio.NewReader(c)
	fmt.Fprint(c, "220 test\r\n")
	data := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch verb, _, _ := strings.Cut(line, " "); {
		case data:
			if line == "." {
				data = false
				fmt.Fprint(c, "250 ok\r\n")
			}
		case verb == "EHLO" && !first:
			fmt.Fprint(c, "250-test\r\n250 STARTTLS\r\n")
		case verb == "STARTTLS":
			fmt.Fprint(c, "220 go\r\n")
			c = tls.Server(c, cfg)
			r = bufio.NewReader(c)
			first = true
		case verb == "DATA":
			data = true
			fmt.Fprint(c, "354 go\r\n")
		case verb == "QUIT":
			fmt.Fprint(c, "221 bye\r\n")
			return
		default:
			fmt.Fprint(c, "250 ok\r\n")
		}
	}
}
