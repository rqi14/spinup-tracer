// Package httpd is the smallest HTTP/1.0 server that does the job: one request per connection, no bodies,
// no keep-alive, no TLS. net/http would add roughly 3 MB to the binary and a pile of background goroutines;
// the only clients are the plugin's api.php and curl on the local unix socket.
package httpd

import (
	"bytes"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxHeader = 8 << 10
	timeout   = 5 * time.Second
)

// Handler answers one request; the body is sent with the returned Content-Type.
type Handler func(method, path string, query url.Values) (status int, contentType string, body []byte)

// Serve accepts connections until the listener is closed, one goroutine per connection. It returns the
// accept error (net.ErrClosed after a normal close).
func Serve(ln net.Listener, h Handler) error {
	for {
		c, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil { // e.g. out of file descriptors: passes, and must not end the API for good
			time.Sleep(time.Second)
			continue
		}
		go ServeConn(c, h)
	}
}

// ServeConn handles exactly one request on c and closes it.
func ServeConn(c net.Conn, h Handler) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	method, target, err := readRequest(c)
	if err != "" {
		write(c, 400, "", []byte(`{"error":"`+err+`"}`))
		return
	}
	p, qs, _ := strings.Cut(target, "?")
	q, qerr := url.ParseQuery(qs)
	if qerr != nil {
		write(c, 400, "", []byte(`{"error":"bad query string"}`))
		return
	}
	status, ctype, body := h(method, p, q)
	_ = c.SetDeadline(time.Now().Add(timeout)) // a slow answer still gets its time to be sent
	write(c, status, ctype, body)
}

// readRequest reads the request line and headers. It returns a short error text (safe to embed in JSON)
// instead of an error value because every failure is answered the same way, with a 400.
func readRequest(c net.Conn) (method, target, errText string) {
	buf := make([]byte, 0, 1024)
	for {
		if len(buf) >= maxHeader {
			return "", "", "request too large"
		}
		if cap(buf)-len(buf) < 512 {
			buf = append(make([]byte, 0, min(2*cap(buf), maxHeader)), buf...)
		}
		n, err := c.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if i := bytes.Index(buf, []byte("\r\n\r\n")); i >= 0 {
			buf = buf[:i]
			break
		}
		if err != nil {
			return "", "", "incomplete request"
		}
	}
	lines := strings.Split(string(buf), "\r\n")
	f := strings.Split(lines[0], " ")
	if len(f) != 3 || !strings.HasPrefix(f[2], "HTTP/1.") || !strings.HasPrefix(f[1], "/") {
		return "", "", "malformed request line"
	}
	for _, l := range lines[1:] {
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			return "", "", "malformed header"
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "content-length":
			if strings.TrimSpace(v) != "0" {
				return "", "", "request bodies are not accepted"
			}
		case "transfer-encoding":
			return "", "", "request bodies are not accepted"
		}
	}
	return f[0], f[1], ""
}

func write(c net.Conn, status int, ctype string, body []byte) {
	if ctype == "" {
		ctype = "application/json; charset=utf-8"
	}
	head := make([]byte, 0, 160+len(body))
	head = append(head, "HTTP/1.0 "...)
	head = strconv.AppendInt(head, int64(status), 10)
	head = append(head, ' ')
	head = append(head, statusText(status)...)
	head = append(head, "\r\nContent-Type: "...)
	head = append(head, ctype...)
	head = append(head, "\r\nContent-Length: "...)
	head = strconv.AppendInt(head, int64(len(body)), 10)
	head = append(head, "\r\nConnection: close\r\n\r\n"...)
	head = append(head, body...)
	_, _ = c.Write(head)
}

func statusText(code int) string {
	switch code {
	case 200:
		return "OK"
	case 400:
		return "Bad Request"
	case 404:
		return "Not Found"
	case 405:
		return "Method Not Allowed"
	}
	return "Internal Server Error"
}
