package httpd

import (
	"io"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"
)

var echo Handler = func(method, path string, q url.Values) (int, string, []byte) {
	if path == "/missing" {
		return 404, "", []byte(`{"error":"not found"}`)
	}
	if path == "/text" {
		return 200, "text/plain; charset=utf-8", []byte("hello\n")
	}
	return 200, "", []byte(`{"m":"` + method + `","p":"` + path + `","x":"` + q.Get("x") + `"}`)
}

// roundTrip feeds raw bytes through ServeConn over an in-memory pipe and returns everything written back.
func roundTrip(t *testing.T, raw string) string {
	t.Helper()
	cl, sv := net.Pipe()
	go ServeConn(sv, echo)
	cl.SetDeadline(time.Now().Add(3 * time.Second))
	go func() { io.WriteString(cl, raw) }()
	b, _ := io.ReadAll(cl)
	cl.Close()
	return string(b)
}

func TestRequests(t *testing.T) {
	cases := []struct{ name, raw, want string }{
		{"php style HTTP/1.0 with Content-Length 0", "POST /api/pause?x=a%20b HTTP/1.0\r\nHost: spinuptracer\r\nConnection: close\r\nContent-Length: 0\r\n\r\n",
			`HTTP/1.0 200 OK`},
		{"curl style HTTP/1.1", "GET /api/state HTTP/1.1\r\nHost: localhost\r\nUser-Agent: curl/8\r\nAccept: */*\r\n\r\n", `HTTP/1.0 200 OK`},
		{"handler status passes through", "GET /missing HTTP/1.0\r\n\r\n", `HTTP/1.0 404 Not Found`},
		{"body rejected", "POST /x HTTP/1.0\r\nContent-Length: 5\r\n\r\nhello", `HTTP/1.0 400 Bad Request`},
		{"chunked rejected", "POST /x HTTP/1.1\r\nTransfer-Encoding: chunked\r\n\r\n", `HTTP/1.0 400 Bad Request`},
		{"garbage", "hello\r\n\r\n", `HTTP/1.0 400 Bad Request`},
		{"relative target", "GET api HTTP/1.0\r\n\r\n", `HTTP/1.0 400 Bad Request`},
		{"bad query", "GET /x?a=%zz HTTP/1.0\r\n\r\n", `HTTP/1.0 400 Bad Request`},
		{"header without colon", "GET /x HTTP/1.0\r\nbad\r\n\r\n", `HTTP/1.0 400 Bad Request`},
		{"oversized headers", "GET /x HTTP/1.0\r\nX: " + strings.Repeat("a", 9000) + "\r\n\r\n", `HTTP/1.0 400 Bad Request`},
	}
	for _, c := range cases {
		got := roundTrip(t, c.raw)
		if !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: got %q", c.name, got)
		}
		if !strings.Contains(got, "Content-Type: application/json") || !strings.Contains(got, "Connection: close") {
			t.Errorf("%s: missing headers in %q", c.name, got)
		}
	}
	got := roundTrip(t, "POST /api/pause?x=a%20b HTTP/1.0\r\nContent-Length: 0\r\n\r\n")
	if !strings.HasSuffix(got, `{"m":"POST","p":"/api/pause","x":"a b"}`) || !strings.Contains(got, "Content-Length: 39\r\n") {
		t.Errorf("body/length: %q", got)
	}
}

func TestIncompleteRequestTimesOutOrCloses(t *testing.T) {
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { ServeConn(sv, echo); close(done) }()
	io.WriteString(cl, "GET /x HTTP/1.0\r\n") // never finishes the headers
	cl.Close()                                // client gives up
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not return after the client closed")
	}
}

// Real listener. Loopback TCP rather than a unix socket: AF_UNIX on Windows hung this test intermittently,
// and the unix-socket path is exercised by the daemon itself.
func TestServeOverRealListener(t *testing.T) {
	netw := "tcp"
	ln, err := net.Listen(netw, "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	go Serve(ln, echo)
	c, err := net.Dial(netw, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, "GET /api/state?x=1 HTTP/1.0\r\n\r\n")
	b, _ := io.ReadAll(c)
	if !strings.Contains(string(b), `"x":"1"`) {
		t.Errorf("%s (%s): %q", netw, ln.Addr(), b)
	}
}

func TestHandlerChoosesContentType(t *testing.T) {
	got := roundTrip(t, "GET /text HTTP/1.0\r\n\r\n")
	if !strings.Contains(got, "Content-Type: text/plain; charset=utf-8\r\n") || !strings.HasSuffix(got, "\r\n\r\nhello\n") || !strings.Contains(got, "Content-Length: 6\r\n") {
		t.Errorf("got %q", got)
	}
	if got := roundTrip(t, "GET /x HTTP/1.0\r\n\r\n"); !strings.Contains(got, "Content-Type: application/json; charset=utf-8\r\n") {
		t.Errorf("default must stay JSON: %q", got)
	}
}

func TestServeKeyed(t *testing.T) {
	const key = "0123456789abcdef"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	go ServeKeyed(ln, key, map[string]Page{"/page": {"text/html", []byte("free")}}, echo)
	path := "/secret"
	ask := func(head string) string {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		io.WriteString(c, "GET "+path+" HTTP/1.1\r\nHost: x\r\n"+head+"\r\n")
		b, _ := io.ReadAll(c)
		return string(b)
	}
	for range 3 * keyedAtOnce { // slots are given back
		if got := ask("x-api-key: " + key + "\r\n"); !strings.HasPrefix(got, "HTTP/1.0 200") {
			t.Fatalf("right key: %q", got)
		}
	}
	for _, h := range []string{"", "X-API-Key:\r\n", "X-API-Key: 0123456789abcdeF\r\n", "X-API-Key: " + key + "0\r\n", "X-API-Key: 0\r\n", "Authorization: Bearer\r\n", "Authorization: Basic " + key + "\r\n", "Authorization: Bearer " + key + "0\r\n"} {
		if got := ask(h); !strings.HasPrefix(got, "HTTP/1.0 401") || strings.Contains(got, "secret") {
			t.Errorf("%q: %q", h, got)
		}
	}
	if got := ask("Authorization: Bearer " + key + "\r\n"); !strings.HasPrefix(got, "HTTP/1.0 200") {
		t.Errorf("bearer: %q", got)
	}
	path = "/page?x"
	if got := ask(""); !strings.HasPrefix(got, "HTTP/1.0 200") || !strings.HasSuffix(got, "\r\n\r\nfree") {
		t.Errorf("page: %q", got)
	}
	for _, path = range []string{"/page/", "/page/../secret", "//page", "/"} {
		if got := ask(""); !strings.HasPrefix(got, "HTTP/1.0 401") {
			t.Errorf("%s: %q", path, got)
		}
	}
	cl, sv := net.Pipe()
	defer cl.Close()
	empty := ""
	go serveConn(sv, &empty, nil, echo)
	go io.WriteString(cl, "GET /x HTTP/1.0\r\n\r\n")
	if b, _ := io.ReadAll(cl); !strings.HasPrefix(string(b), "HTTP/1.0 401") {
		t.Errorf("no key set must not mean open: %q", b)
	}
}
