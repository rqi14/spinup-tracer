// Package helper splits the daemon in two. The helper keeps root and does a few fixed things, listed in request; the
// worker does everything else without root. They talk over a socket pair that nobody else can reach. The helper trusts
// nothing the worker sends: a request names an operation and numbers, never a command or a file to open.
package helper

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	maxRequest = 64 << 20 // the history, on save
	maxReply   = 64 << 20 // the history, on load
	atOnce     = 4        // per operation; one that hangs in the kernel must not pile up others behind it
)

// callTimeout is how long the worker waits. A variable for the tests.
var callTimeout = 10 * time.Second

type request struct {
	ID    uint64 `json:"id"`
	Op    string `json:"op"`
	Tid   int    `json:"tid,omitempty"`
	PPid  int    `json:"ppid,omitempty"`
	Dev   uint32 `json:"dev,omitempty"`
	Ino   uint64 `json:"ino,omitempty"`
	Mount string `json:"mount,omitempty"` // only compared with paths
	State []byte `json:"state,omitempty"` // the history to save
}

type reply struct {
	ID    uint64            `json:"id"`
	Err   string            `json:"err,omitempty"`
	Text  string            `json:"text,omitempty"`
	Lines []string          `json:"lines,omitempty"`
	Names map[string]string `json:"names,omitempty"`
	IO    [][3]int64        `json:"io,omitempty"` // pid, bytes read, bytes written
	State []byte            `json:"state,omitempty"`
}

// Work is what the helper can do. Every field must be set.
type Work struct {
	OpenFile    func(tid int, dev uint32, ino uint64, mount string) string
	ReadDir     func(tid int, dev uint32, mount string) string
	SSHAddr     func(pid, ppid int) string
	DockerNames func() map[string]string
	SmbStatus   func() (string, error)
	ProcIO      func() [][3]int64
	Cron        func() []string
	Load        func() ([]byte, error)
	Save        func([]byte) error
	Corrupt     func() error // put an unreadable history aside
}

func (w *Work) do(q *request) (r reply) {
	fail := func(err error) {
		if err != nil {
			r.Err = err.Error()
		}
	}
	var err error
	switch q.Op {
	case "file":
		r.Text = w.OpenFile(q.Tid, q.Dev, q.Ino, q.Mount)
	case "dir":
		r.Text = w.ReadDir(q.Tid, q.Dev, q.Mount)
	case "ssh":
		r.Text = w.SSHAddr(q.Tid, q.PPid)
	case "names":
		r.Names = w.DockerNames()
	case "smb":
		r.Text, err = w.SmbStatus()
	case "io":
		r.IO = w.ProcIO()
	case "cron":
		r.Lines = w.Cron()
	case "load":
		r.State, err = w.Load()
	case "save":
		err = w.Save(q.State)
	case "corrupt":
		err = w.Corrupt()
	default:
		err = errors.New("unknown operation")
	}
	fail(err)
	return r
}

func writeMsg(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(binary.BigEndian.AppendUint32(make([]byte, 0, len(b)+4), uint32(len(b))), b...)
	_, err = w.Write(b)
	return err
}

// readMsg reads into a buffer that grows with what really arrives, not with what the header promises.
func readMsg(r io.Reader, max int64, v any) error {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return err
	}
	n := int64(binary.BigEndian.Uint32(h[:]))
	if n > max {
		return fmt.Errorf("message of %d bytes", n)
	}
	b, err := io.ReadAll(io.LimitReader(r, n))
	if err != nil {
		return err
	}
	if int64(len(b)) != n {
		return io.ErrUnexpectedEOF
	}
	return json.Unmarshal(b, v)
}

// Serve answers the worker until it is gone or sends something that is no request.
func Serve(conn io.ReadWriter, w *Work) error {
	var out sync.Mutex
	slots := map[string]chan struct{}{}
	for _, op := range []string{"file", "dir", "ssh", "names", "smb", "io", "cron", "load", "save", "corrupt"} {
		n := atOnce
		if op == "save" || op == "smb" || op == "io" {
			n = 1
		}
		slots[op] = make(chan struct{}, n)
	}
	answer := func(r reply) {
		out.Lock()
		defer out.Unlock()
		_ = writeMsg(conn, r) // the read below ends when the worker is gone
	}
	in := bufio.NewReader(conn)
	for {
		var q request
		if err := readMsg(in, maxRequest, &q); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		slot := slots[q.Op]
		if slot == nil {
			answer(reply{ID: q.ID, Err: "unknown operation"})
			continue
		}
		select {
		case slot <- struct{}{}:
		default:
			answer(reply{ID: q.ID, Err: "busy"})
			continue
		}
		go func() {
			r := reply{Err: "failed"}
			defer func() {
				if x := recover(); x != nil { // one bad answer must not end the helper
					r = reply{Err: fmt.Sprint("failed: ", x)}
				}
				<-slot
				r.ID = q.ID
				answer(r)
			}()
			r = w.do(&q)
		}()
	}
}

// Client is the worker's end.
type Client struct {
	conn io.ReadWriter
	out  sync.Mutex

	mu   sync.Mutex
	next uint64
	wait map[uint64]chan reply
	gone bool
}

// NewClient starts reading the answers. lost is called once when the helper is gone.
func NewClient(conn io.ReadWriter, lost func(error)) *Client {
	c := &Client{conn: conn, wait: map[uint64]chan reply{}}
	go func() {
		in := bufio.NewReader(conn)
		for {
			var r reply
			if err := readMsg(in, maxReply*2, &r); err != nil {
				c.mu.Lock()
				c.gone = true
				for id, ch := range c.wait {
					delete(c.wait, id)
					ch <- reply{Err: "the helper is gone"}
				}
				c.mu.Unlock()
				lost(err)
				return
			}
			c.mu.Lock()
			ch := c.wait[r.ID] // nil when the caller gave up
			delete(c.wait, r.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- r
			}
		}
	}()
	return c
}

func (c *Client) call(q request) (reply, error) {
	ch := make(chan reply, 1)
	c.mu.Lock()
	if c.gone {
		c.mu.Unlock()
		return reply{}, errors.New("the helper is gone")
	}
	c.next++
	q.ID = c.next
	c.wait[q.ID] = ch
	c.mu.Unlock()
	c.out.Lock()
	err := writeMsg(c.conn, q)
	c.out.Unlock()
	if err == nil {
		t := time.NewTimer(callTimeout)
		defer t.Stop()
		select {
		case r := <-ch:
			if r.Err != "" {
				return r, errors.New(r.Err)
			}
			return r, nil
		case <-t.C:
			err = errors.New("the helper did not answer")
		}
	}
	c.mu.Lock()
	delete(c.wait, q.ID)
	c.mu.Unlock()
	return reply{}, err
}

func (c *Client) OpenFile(tid int, dev uint32, ino uint64, mount string) string {
	r, _ := c.call(request{Op: "file", Tid: tid, Dev: dev, Ino: ino, Mount: mount})
	return r.Text
}

func (c *Client) ReadDir(tid int, dev uint32, mount string) string {
	r, _ := c.call(request{Op: "dir", Tid: tid, Dev: dev, Mount: mount})
	return r.Text
}

func (c *Client) SSHAddr(pid, ppid int) string {
	r, _ := c.call(request{Op: "ssh", Tid: pid, PPid: ppid})
	return r.Text
}

func (c *Client) DockerNames() map[string]string {
	r, _ := c.call(request{Op: "names"})
	return r.Names
}

func (c *Client) SmbStatus() ([]byte, error) {
	r, err := c.call(request{Op: "smb"})
	return []byte(r.Text), err
}

func (c *Client) ProcIO() [][3]int64 {
	r, _ := c.call(request{Op: "io"})
	return r.IO
}

func (c *Client) Cron() []string {
	r, _ := c.call(request{Op: "cron"})
	return r.Lines
}

func (c *Client) Load() ([]byte, error) {
	r, err := c.call(request{Op: "load"})
	return r.State, err
}

func (c *Client) Save(b []byte) error {
	_, err := c.call(request{Op: "save", State: b})
	return err
}

func (c *Client) Corrupt() error {
	_, err := c.call(request{Op: "corrupt"})
	return err
}
