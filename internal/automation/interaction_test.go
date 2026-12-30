package automation

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestInteractionValidation(t *testing.T) {
	for _, s := range [][]string{{"tap", "-1", "1"}, {"swipe", "#a", "upward"}, {"drag", "#a", "1", "2", "3", "4", "0"}, {"mock", "network", "slow"}, {"storage", "clear"}, {"storage", "set", "x", "invalid"}, {"longpress", ""}} {
		if Validate([][]string{s}, true) == nil {
			t.Fatal(s)
		}
	}
	if Validate([][]string{{"mock", "network", "2g"}}, false) == nil {
		t.Fatal("unscoped mock")
	}
	data, err := os.ReadFile("../../testdata/gestures.json")
	if err != nil {
		t.Fatal(err)
	}
	var steps [][]string
	if err = json.Unmarshal(data, &steps); err != nil {
		t.Fatal(err)
	}
	if err = Validate(steps, true); err != nil {
		t.Fatal(err)
	}
}

func TestMockRestoreAfterFailure(t *testing.T) {
	var restores atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for {
			var req struct {
				ID, Method string
				Params     obj
			}
			if c.ReadJSON(&req) != nil {
				return
			}
			if req.Method != "App.mockWxMethod" {
				t.Error(req.Method)
				return
			}
			if _, set := req.Params["result"]; !set {
				restores.Add(1)
			}
			c.WriteJSON(obj{"id": req.ID, "result": obj{}})
		}
	}))
	defer srv.Close()
	x, err := Dial(srv.Listener.Addr().(*net.TCPAddr).Port, time.Now().Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer x.c.Close()
	if err = x.Execute([][]string{{"mock", "network", "2g"}, {"assert", "no-errors"}}, true, nil, "", nil); err == nil || restores.Load() != 1 || x.mocked {
		t.Fatal(err, restores.Load())
	}
}
