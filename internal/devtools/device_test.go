package devtools

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestDeviceService(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("X-Wechatide-Mcp-Entry") != "skill-call" {
			t.Error("invalid request")
			w.WriteHeader(401)
			return
		}
		calls.Add(1)
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		var msg obj
		if json.NewDecoder(r.Body).Decode(&msg) != nil {
			t.Error("invalid JSON")
			return
		}
		if msg["method"] != "initialize" && r.Header.Get("Mcp-Session-Id") != "session" {
			t.Error("missing session")
		}
		switch msg["method"] {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session")
			fmt.Fprint(w, `{"id":1,"result":{}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/call":
			if fields(msg["params"])["name"] != "simulator_set_darkmode" {
				t.Error("wrong tool")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, `data: {"id":2,"result":{"structuredContent":{"success":true}}}`)
		default:
			t.Error(msg["method"])
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	data, err := callDevice(ctx, srv.Listener.Addr().(*net.TCPAddr).Port, "fixture", "simulator_set_darkmode", obj{"mode": "dark"})
	if err != nil || data["success"] != true || calls.Load() != 4 {
		t.Fatal(data, err, calls.Load())
	}
}
