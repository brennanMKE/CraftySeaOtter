// Package smtp_test checks the guidance for net/smtp against a server on
// loopback.
package smtp_test

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"testing"
	"time"
)

// session answers one client and returns the message it sent.
func session(c net.Conn) string {
	defer c.Close()
	r := bufio.NewReader(c)
	fmt.Fprint(c, "220 test\r\n")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return ""
		}
		switch strings.ToUpper(strings.TrimSpace(line)) {
		case "DATA":
			fmt.Fprint(c, "354 go\r\n")
			var msg strings.Builder
			for {
				line, err := r.ReadString('\n')
				if err != nil || line == ".\r\n" {
					break
				}
				msg.WriteString(line)
			}
			fmt.Fprint(c, "250 ok\r\n")
			if line, _ := r.ReadString('\n'); strings.HasPrefix(line, "QUIT") {
				fmt.Fprint(c, "221 bye\r\n")
			}
			return msg.String()
		default: // EHLO, MAIL, RCPT; no STARTTLS offered
			if strings.HasPrefix(line, "STARTTLS") {
				fmt.Fprint(c, "502 no\r\n")
				continue
			}
			fmt.Fprint(c, "250 ok\r\n")
		}
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func send(t *testing.T, msg string) *mail.Message {
	t.Helper()
	l := listen(t)
	got := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			got <- ""
			return
		}
		got <- session(c)
	}()
	if err := smtp.SendMail(l.Addr().String(), nil, "a@example.com", []string{"b@example.com"}, []byte(msg)); err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-got))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestHeaderInjection(t *testing.T) {
	const subject = "Hi\r\nReply-To: evil@example.com"
	m := send(t, "Subject: "+subject+"\r\n\r\nbody\r\n")
	if m.Header.Get("Reply-To") != "evil@example.com" {
		t.Errorf("headers %v; the card says the line break is sent", m.Header)
	}
	m = send(t, "Subject: "+mime.QEncoding.Encode("utf-8", subject)+"\r\n\r\nbody\r\n")
	if m.Header.Get("Reply-To") != "" {
		t.Errorf("encoded: %v", m.Header)
	}
	if got, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err != nil || got != subject {
		t.Errorf("subject %q, %v", got, err)
	}
}

// SendMail succeeds without encryption when the server offers no STARTTLS.
func TestPlainTextIsNoError(t *testing.T) {
	send(t, "Subject: Hi\r\n\r\nbody\r\n") // fails the test on an error

	l := listen(t)
	go func() {
		if c, err := l.Accept(); err == nil {
			session(c)
		}
	}()
	c, err := smtp.Dial(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.StartTLS(&tls.Config{ServerName: "example.com"}); err == nil {
		t.Error("StartTLS succeeded on a server without it")
	}
}

func TestImplicitTLSHangs(t *testing.T) {
	web := httptest.NewTLSServer(nil) // for its certificate
	defer web.Close()
	l := tls.NewListener(listen(t), &tls.Config{Certificates: web.TLS.Certificates})
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go session(c)
		}
	}()
	addr := l.Addr().String()

	raw, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	done := make(chan error, 1)
	go func() {
		_, err := smtp.NewClient(raw, "example.com") // what SendMail does after dialing
		done <- err
	}()
	select {
	case err := <-done:
		t.Errorf("returned: %v; the card says it hangs", err)
	case <-time.After(200 * time.Millisecond):
	}
	raw.SetDeadline(time.Now())
	if err := <-done; !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("after the deadline: %v", err)
	}

	roots := web.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	conn, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: roots, ServerName: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	c, err := smtp.NewClient(conn, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(c.Mail("a@example.com"), c.Rcpt("b@example.com")); err != nil {
		t.Error(err)
	}
}
