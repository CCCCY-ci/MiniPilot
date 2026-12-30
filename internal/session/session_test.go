package session

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"minipilot/internal/ipc"
)

func TestRequestFraming(t *testing.T) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(request{Steps: [][]string{{"page"}, {"page"}}}); err != nil {
		t.Fatal(err)
	}
	line := buf.Bytes()
	wire := append(bytes.Clone(line), 1)
	for split := 0; split <= len(wire); split++ {
		stream := io.MultiReader(bytes.NewReader(wire[:split]), bytes.NewReader(wire[split:]))
		var r request
		acks, err := readRequest(stream, &r)
		if err != nil || len(r.Steps) != 2 {
			t.Fatalf("split %d: %v", split, err)
		}
		got, err := io.ReadAll(acks)
		if err != nil || !bytes.Equal(got, []byte{1}) {
			t.Fatalf("split %d: ack %v, error %v", split, got, err)
		}
	}
	if _, err := readRequest(bytes.NewReader(line[:len(line)-1]), &request{}); err == nil {
		t.Fatal("accepted a truncated frame")
	}
}

func TestReuseAndLostClick(t *testing.T) {
	var taps atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for {
			var req struct{ ID, Method string }
			if c.ReadJSON(&req) != nil {
				return
			}
			var result obj
			switch req.Method {
			case "App.getCurrentPage":
				result = obj{"pageId": 2, "path": "home"}
			case "Page.getElement":
				result = obj{"elementId": "btn"}
			case "Element.tap":
				taps.Add(1)
				return
			default:
				t.Error(req.Method)
				return
			}
			for n := 0; n < 2; n++ {
				c.WriteJSON(obj{"id": req.ID, "result": result})
			}
		}
	}))
	defer server.Close()
	d := daemon{port: server.Listener.Addr().(*net.TCPAddr).Port}
	defer d.drop()
	invoke := func(step ...string) reply {
		a, b := net.Pipe()
		defer a.Close()
		done := make(chan struct{})
		go func() { defer close(done); defer b.Close(); d.handle(b) }()
		end := time.Now().UTC().Add(3 * time.Second)
		a.SetDeadline(end)
		if err := json.NewEncoder(a).Encode(request{End: end, Steps: [][]string{step}}); err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(a)
		var v reply
		if err := dec.Decode(&v); err != nil {
			t.Fatal(err)
		}
		if v.Failure == "" {
			var final reply
			if dec.Decode(&final) != nil || !final.Done {
				t.Fatal("missing completion")
			}
		}
		<-done
		return v
	}
	for i := 0; i < 3; i++ {
		if v := invoke("page"); v.Failure != "" {
			t.Fatal(v)
		}
	}
	if d.connections != 1 {
		t.Fatal("no reuse")
	}
	if v := invoke("click", "#btn"); v.Failure == "" || d.x != nil {
		t.Fatal("lost tap accepted")
	}
	if v := invoke("page"); v.Failure != "" || d.connections != 2 || taps.Load() != 1 {
		t.Fatal("bad recovery", v)
	}
}

func TestBatchIPC(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for {
			var req struct{ ID string }
			if c.ReadJSON(&req) != nil {
				return
			}
			if err := c.WriteJSON(obj{"id": req.ID, "result": obj{"pageId": 1}}); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	path, err := ipc.Path(port)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := ipc.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan int, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			done <- 0
			return
		}
		defer c.Close()
		d := daemon{port: port}
		defer d.drop()
		d.handle(c)
		if d.x == nil {
			done <- 0
			return
		}
		done <- d.x.Calls()
	}()
	if err = session(port, time.Minute, request{Steps: [][]string{{"page"}, {"page"}, {"page"}}, Batch: true, End: time.Now().Add(3 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if n := <-done; n != 3 {
		t.Fatal(n)
	}
}
