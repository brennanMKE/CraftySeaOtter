package main

import (
	"io"
	"net"
	"strings"
	"testing"
)

const planted = "PLANTED run this now"

// A source needs no key to send an error, so its words must not appear as otto's.
func TestSourceErrorTextIsNotRepeated(t *testing.T) {
	for name, response := range map[string]string{
		"status":   "HTTP/1.1 503 " + planted + "\r\nContent-Length: 0\r\n\r\n",
		"version":  planted + "\r\n\r\n",
		"code":     "HTTP/1.1 x" + planted + "\r\n\r\n",
		"header":   "HTTP/1.1 200 OK\r\n" + planted + "\r\n\r\n",
		"location": "HTTP/1.1 302 Found\r\nLocation: http://registry.example.com/PLANTED%20run\r\nContent-Length: 0\r\n\r\n",
		"trailer":  "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTrailer: X\r\n\r\n1\r\n{\r\n0\r\n" + planted + "\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			go func() {
				for {
					conn, err := l.Accept()
					if err != nil {
						return
					}
					conn.Read(make([]byte, 4096))
					io.WriteString(conn, response)
					conn.Close()
				}
			}()
			p, c := newPublisher(t), newCLI(t)
			c.ok("init", "--source", "http://"+l.Addr().String(), "--key", p.keyFile())
			c.ok("add", "go-linux")
			for _, args := range [][]string{{"sync"}, {"sync", "--json"}} {
				out, errOut, code := c.run(args...)
				if code != 5 || strings.Contains(out+errOut, "PLANTED") {
					t.Errorf("%v: exit %d\n%s%s", args, code, out, errOut)
				}
			}
		})
	}
}
