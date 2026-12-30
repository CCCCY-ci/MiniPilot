package session

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func daemonCall(t *testing.T, d *daemon, r request) reply {
	t.Helper()
	a, b := net.Pipe()
	defer a.Close()
	done := make(chan struct{})
	go func() { defer close(done); defer b.Close(); d.handle(b) }()
	if r.End.IsZero() {
		r.End = time.Now().Add(3 * time.Second)
	}
	a.SetDeadline(r.End.Add(time.Second))
	if err := json.NewEncoder(a).Encode(r); err != nil {
		t.Fatal(err)
	}
	var v reply
	dec := json.NewDecoder(a)
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	if v.Failure == "" {
		var end reply
		if dec.Decode(&end) != nil || !end.Done {
			t.Fatal("missing done")
		}
	}
	<-done
	return v
}

func TestRecoverStaleRead(t *testing.T) {
	var num atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for {
			var msg struct{ ID string }
			if c.ReadJSON(&msg) != nil {
				return
			}
			if num.Add(1) == 2 {
				return
			}
			c.WriteJSON(obj{"id": msg.ID, "result": obj{"pageId": 1}})
		}
	}))
	defer srv.Close()
	d := daemon{port: srv.Listener.Addr().(*net.TCPAddr).Port}
	defer d.drop()
	for i := 0; i < 2; i++ {
		v := daemonCall(t, &d, request{Steps: [][]string{{"page"}}})
		if v.Failure != "" {
			t.Fatal(v)
		}
	}
	if d.recoveries != 1 || d.connections != 2 || num.Load() != 3 || d.failures != 0 {
		t.Fatal(d, num.Load())
	}
}

func TestOpenAndProbeCircuit(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for {
			var msg struct{ ID, Method string }
			if c.ReadJSON(&msg) != nil {
				return
			}
			if msg.Method != "App.getCurrentPage" {
				t.Error(msg.Method)
				return
			}
			switch n.Add(1) {
			case 1, 2, 3:
				c.WriteJSON(obj{"id": msg.ID, "error": obj{"message": "timeout waiting for automator response"}})
			case 4:
				c.WriteJSON(obj{"id": msg.ID, "result": obj{}})
			default:
				c.WriteJSON(obj{"id": msg.ID, "result": obj{"pageId": 1}})
			}
		}
	}))
	defer srv.Close()
	d := daemon{port: srv.Listener.Addr().(*net.TCPAddr).Port}
	defer d.drop()
	read := request{Steps: [][]string{{"page"}}}
	for i := 0; i < 3; i++ {
		if daemonCall(t, &d, read).Failure == "" {
			t.Fatal("timeout accepted")
		}
	}
	if d.failures != 3 || d.retryAt.IsZero() {
		t.Fatal(d)
	}
	v := daemonCall(t, &d, request{Control: "status"})
	if v.Value.(map[string]any)["retryAfterMs"].(float64) <= 0 {
		t.Fatal(v)
	}
	click := request{Steps: [][]string{{"click", "#send"}}}
	if !strings.Contains(daemonCall(t, &d, click).Failure, "retry in") || n.Load() != 3 {
		t.Fatal("circuit did not block action")
	}
	d.retryAt = time.Now().Add(-time.Second)
	if !strings.Contains(daemonCall(t, &d, click).Failure, "probe failed") || n.Load() != 4 {
		t.Fatal("failed probe let action through")
	}
	d.retryAt = time.Now().Add(-time.Second)
	if daemonCall(t, &d, read).Failure != "" || d.failures != 0 || !d.retryAt.IsZero() || n.Load() != 6 {
		t.Fatal("did not recover")
	}
}

func TestStalledTransport(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	d := daemon{port: srv.Listener.Addr().(*net.TCPAddr).Port}
	defer d.drop()
	result := daemonCall(t, &d, request{Steps: [][]string{{"page"}}, End: time.Now().Add(400 * time.Millisecond)})
	if result.Failure == "" || d.x != nil || d.connections != 1 || d.failures != 1 {
		t.Fatal(result, d)
	}
}

func TestRetryScope(t *testing.T) {
	for _, step := range [][]string{{"snapshot", "--diff"}, {"click", "#ok"}, {"fill", "#q", "a"}, {"trace", "start"}, {"back"}, {"screenshot", "a.png"}} {
		if retryRead(request{Steps: [][]string{step}}) {
			t.Fatal(step)
		}
	}
	if retryRead(request{Batch: true, Steps: [][]string{{"page"}}}) {
		t.Fatal("batch retry")
	}
}
