package automation

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"minipilot/internal/fixture"
)

type obj map[string]any
type Client struct {
	c        *websocket.Conn
	seq      int
	deadline time.Time
	events   bool
	out      func(any)
	state    viewState
	broken   bool
	remote   bool
	mocked   bool
	fixture  fixture.Batch
	logs     history
	inbox    chan obj
	pending  atomic.Int64
}

func (x *Client) read() (obj, error) {
	if x.inbox != nil {
		timer := time.NewTimer(time.Until(x.deadline))
		defer timer.Stop()
		select {
		case m, ok := <-x.inbox:
			if !ok {
				return nil, errors.New("connection lost")
			}
			return m, nil
		case <-timer.C:
			return nil, os.ErrDeadlineExceeded
		}
	}
	var m obj
	err := x.c.ReadJSON(&m)
	if x.events && err == nil && (m["method"] == "App.logAdded" || m["method"] == "App.exceptionThrown") {
		x.emit(m)
	}
	return m, err
}

func (x *Client) call(method string, p obj) (obj, error) {
	if time.Now().After(x.deadline) {
		return nil, os.ErrDeadlineExceeded
	}
	x.seq++
	x.pending.Store(int64(x.seq))
	id := strconv.Itoa(x.seq)
	if err := x.c.WriteJSON(obj{"id": id, "method": method, "params": p}); err != nil {
		x.broken = true
		return nil, err
	}
	for {
		m, err := x.read()
		if err != nil {
			x.broken = true
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		if m["id"] != id {
			continue
		}
		if m["error"] != nil {
			if strings.Contains(strings.ToLower(fmt.Sprint(m["error"])), "timeout waiting for automator response") {
				x.broken = true
			}
			return nil, fmt.Errorf("%s: %v", method, m["error"])
		}
		r, _ := m["result"].(map[string]any)
		if method == "App.getCurrentPage" && x.state.page != "" && pageKey(r) != x.state.page {
			x.state = viewState{}
		}
		return r, nil
	}
}

func (x *Client) emit(v any) {
	if x.out != nil {
		x.out(v)
	}
}

func Dial(port int, end time.Time) (*Client, error) {
	if time.Until(end) <= 0 {
		return nil, os.ErrDeadlineExceeded
	}
	d := websocket.Dialer{HandshakeTimeout: time.Until(end)}
	c, _, err := d.Dial(fmt.Sprintf("ws://127.0.0.1:%d", port), nil)
	if err != nil {
		return nil, err
	}
	c.SetReadLimit(16 << 20)
	x := &Client{c: c}
	x.Reset(end)
	return x, nil
}

func (x *Client) Reset(end time.Time) {
	x.deadline = end
	if x.inbox == nil {
		x.c.SetReadDeadline(end)
	}
	x.c.SetWriteDeadline(end)
	x.events = false
}

// Close interrupts pending I/O. All other methods require a single owner.
func (x *Client) Close() error    { return x.c.Close() }
func (x *Client) Calls() int      { return x.seq }
func (x *Client) Broken() bool    { return x.broken }
func (x *Client) Streaming() bool { return x.inbox != nil }

// Probe verifies recovery using a read before allowing another action.
func (x *Client) Probe() bool {
	p, err := x.call("App.getCurrentPage", obj{})
	if err != nil || p["pageId"] == nil {
		x.broken = true
		return false
	}
	return true
}

// RemoteStep sends images to the caller and never writes caller-supplied paths.
// The caller validates the plan and owns the batch cleanup.
func (x *Client) RemoteStep(step []string, send func(any)) error {
	x.remote, x.out = true, send
	defer func() { x.remote, x.out = false, nil }()
	return x.run(step)
}
