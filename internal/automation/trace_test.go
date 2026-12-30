package automation

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTraceReader(t *testing.T) {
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
			if req.Method == "App.getCurrentPage" {
				c.WriteJSON(cdp("Runtime", "consoleAPICalled", map[string]any{"type": "error", "args": []any{map[string]any{"value": "example"}}}))
			}
			msg := obj{"id": req.ID, "result": obj{"pageId": 1}}
			c.WriteJSON(msg)
			c.WriteJSON(msg)
		}
	}))
	defer server.Close()
	x, err := Dial(server.Listener.Addr().(*net.TCPAddr).Port, time.Now().Add(3*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer x.c.Close()
	var output any
	x.out = func(v any) { output = v }
	for _, a := range [][]string{{"trace", "start"}, {"page"}, {"errors"}} {
		if err = x.run(a); err != nil {
			t.Fatal(err)
		}
	}
	rows := output.(obj)["entries"].([]record)
	if len(rows) != 1 || rows[0].Text != "example" {
		t.Fatal(output)
	}
	if err = x.run([]string{"trace", "stop"}); err != nil {
		t.Fatal(err)
	}
	if err = x.run([]string{"console"}); err == nil {
		t.Fatal("retained trace")
	}
}
