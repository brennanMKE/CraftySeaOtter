// Package mail_test checks the guidance for github.com/wneessen/go-mail against a
// server on loopback.
package mail_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"net"
	"net/mail"
	"strings"
	"testing"
	texttemplate "text/template"

	gomail "github.com/wneessen/go-mail"
)

// serve runs an SMTP server without TLS and returns its port and a channel with
// the lines of each session.
func serve(t *testing.T, ext ...string) (int, <-chan []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	out := make(chan []string, 9)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var lines []string
				defer func() { out <- lines }()
				r, data := bufio.NewReader(c), false
				fmt.Fprint(c, "220 test\r\n")
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					lines = append(lines, line)
					switch verb, _, _ := strings.Cut(line, " "); {
					case data:
						if line == "." {
							data = false
							fmt.Fprint(c, "250 ok\r\n")
						}
					case verb == "EHLO":
						fmt.Fprint(c, "250-test\r\n")
						for _, e := range ext {
							fmt.Fprintf(c, "250-%s\r\n", e)
						}
						fmt.Fprint(c, "250 HELP\r\n")
					case verb == "DATA":
						data = true
						fmt.Fprint(c, "354 go\r\n")
					case verb == "AUTH":
						fmt.Fprint(c, "235 ok\r\n")
					case verb == "QUIT":
						fmt.Fprint(c, "221 bye\r\n")
						return
					case strings.Contains(line, "bad@"):
						fmt.Fprint(c, "550 no such user\r\n")
					default:
						fmt.Fprint(c, "250 ok\r\n")
					}
				}
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, out
}

func client(t *testing.T, port int, o ...gomail.Option) *gomail.Client {
	t.Helper()
	c, err := gomail.NewClient("127.0.0.1", append([]gomail.Option{gomail.WithPort(port)}, o...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func message(t *testing.T, to ...string) *gomail.Msg {
	t.Helper()
	m := gomail.NewMsg()
	if err := errors.Join(m.From("a@example.com"), m.To(to...)); err != nil {
		t.Fatal(err)
	}
	m.Subject("Hi")
	m.SetBodyString(gomail.TypeTextPlain, "body")
	return m
}

var plain = gomail.WithTLSPolicy(gomail.NoTLS)

// A user name and password do nothing until an authentication type is chosen.
func TestAuthNeedsType(t *testing.T) {
	port, got := serve(t, "AUTH PLAIN")
	c := client(t, port, plain, gomail.WithUsername("u"), gomail.WithPassword("p"))
	if err := c.DialAndSendWithContext(context.Background(), message(t, "b@example.com")); err != nil {
		t.Fatalf("%v; the card says it sends without signing in", err)
	}
	if s := strings.Join(<-got, "\n"); strings.Contains(s, "AUTH") {
		t.Errorf("signed in: %s", s)
	}
	c = client(t, port, plain, gomail.WithUsername("u"), gomail.WithPassword("p"), gomail.WithSMTPAuth(gomail.SMTPAuthPlainNoEnc))
	if err := c.DialAndSendWithContext(context.Background(), message(t, "b@example.com")); err != nil {
		t.Error(err)
	}
	if s := strings.Join(<-got, "\n"); !strings.Contains(s, "AUTH PLAIN") {
		t.Errorf("did not sign in: %s", s)
	}
	// SMTPAuthAutoDiscover signs in too, but sends no password without TLS.
	c = client(t, port, plain, gomail.WithUsername("u"), gomail.WithPassword("p"), gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover))
	if err := c.DialAndSendWithContext(context.Background(), message(t, "b@example.com")); !errors.Is(err, gomail.ErrNoSupportedAuthDiscovered) {
		t.Errorf("auto discover: %v", err)
	}
}

// Without STARTTLS the default refuses to send, and TLSOpportunistic sends in the
// clear.
func TestTLSPolicy(t *testing.T) {
	port, got := serve(t)
	if err := client(t, port).DialAndSendWithContext(context.Background(), message(t, "b@example.com")); err == nil {
		t.Error("default: sent without TLS")
	}
	<-got
	c := client(t, port, gomail.WithTLSPolicy(gomail.TLSOpportunistic))
	if err := c.DialAndSendWithContext(context.Background(), message(t, "b@example.com")); err != nil {
		t.Errorf("opportunistic: %v; the card says it sends", err)
	}
	<-got
}

// Line breaks in a subject are encoded, not sent as headers.
func TestSubjectInjection(t *testing.T) {
	m := message(t, "b@example.com")
	m.Subject("Hi\r\nReply-To: evil@example.com")
	var b bytes.Buffer
	if _, err := m.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	p, err := mail.ReadMessage(&b)
	if err != nil {
		t.Fatal(err)
	}
	if p.Header.Get("Reply-To") != "" {
		t.Errorf("headers %v", p.Header)
	}
}

// One refused recipient stops the message for all of them.
func TestOneBadRecipient(t *testing.T) {
	port, got := serve(t)
	err := client(t, port, plain).DialAndSendWithContext(context.Background(), message(t, "b@example.com", "bad@example.com"))
	var se *gomail.SendError
	if !errors.As(err, &se) || se.IsTemp() {
		t.Errorf("error %v", err)
	}
	if s := strings.Join(<-got, "\n"); strings.Contains(s, "DATA") {
		t.Errorf("the message was sent: %s", s)
	}
}

// Only the html/template methods escape values.
func TestHTMLBody(t *testing.T) {
	const name = "<img src=x>"
	body := func(set func(*gomail.Msg) error) string {
		m := message(t, "b@example.com")
		m.SetEncoding(gomail.NoEncoding)
		if err := set(m); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		m.WriteTo(&b)
		return b.String()
	}
	if s := body(func(m *gomail.Msg) error {
		return m.SetBodyTextTemplate(texttemplate.Must(texttemplate.New("").Parse("Hi {{.}}")), name)
	}); !strings.Contains(s, name) {
		t.Errorf("text: %s", s)
	}
	if s := body(func(m *gomail.Msg) error {
		m.SetBodyString(gomail.TypeTextHTML, "Hi "+name)
		return nil
	}); !strings.Contains(s, name) {
		t.Errorf("string: %s", s)
	}
	if s := body(func(m *gomail.Msg) error {
		return m.SetBodyHTMLTemplate(htmltemplate.Must(htmltemplate.New("").Parse("Hi {{.}}")), name)
	}); strings.Contains(s, name) {
		t.Errorf("html: %s", s)
	}
}

// The port is 25 until an option sets it, and WithSSL alone does not.
func TestPort(t *testing.T) {
	for want, o := range map[string][]gomail.Option{
		"smtp.example.com:25":  {gomail.WithTLSPolicy(gomail.TLSMandatory)},
		"smtp.example.com:587": {gomail.WithTLSPortPolicy(gomail.TLSMandatory)},
		"smtp.example.com:465": {gomail.WithSSLPort(false)},
	} {
		c, err := gomail.NewClient("smtp.example.com", o...)
		if err != nil || c.ServerAddr() != want {
			t.Errorf("%s, %v; want %s", c.ServerAddr(), err, want)
		}
	}
	if c, err := gomail.NewClient("smtp.example.com", gomail.WithSSL()); err != nil || c.ServerAddr() != "smtp.example.com:25" {
		t.Errorf("WithSSL: %s, %v; the card says port 25", c.ServerAddr(), err)
	}
}
