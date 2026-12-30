package cli

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestCompileWaitsWithoutReopening(t *testing.T) {
	var opened, pages atomic.Int32
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			v := obj{"id": req.ID}
			switch req.Method {
			case "App.getCurrentPage":
				if pages.Add(1) == 1 {
					v["error"] = "not ready"
				} else {
					v["result"] = obj{"pageId": 2, "path": "pages/index"}
				}
			case "Page.getElement":
				v["result"] = obj{"elementId": "3"}
			case "Element.getWXML":
				v["result"] = obj{"wxml": "<button>Ready</button>"}
			default:
				t.Errorf("unexpected RPC %s", req.Method)
				return
			}
			c.WriteJSON(v)
		}
	}))
	defer ws.Close()
	dir := filepath.Join(t.TempDir(), "a & b")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.config.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		opened.Add(1)
		if r.URL.Path != "/v2/auto" || r.URL.Query().Get("project") != dir || r.URL.Query().Get("autoPort") != "9420" {
			t.Error(r.URL)
		}
		json.NewEncoder(w).Encode(obj{"autoPort": ws.Listener.Addr().(*net.TCPAddr).Port})
	}))
	defer api.Close()
	if err := ide(api.Listener.Addr().(*net.TCPAddr).Port, []string{"compile", dir, "assert", "text", "#btn", "Ready"}, 4*time.Second, 9420); err != nil {
		t.Fatal(err)
	}
	if opened.Load() != 1 || pages.Load() < 2 {
		t.Fatal("expected a single reload and repeated observations")
	}
}

func TestIDEArgs(t *testing.T) {
	for _, a := range [][]string{{"compile"}, {"close", ""}, {"compile", ".", "assert", "no-errors"}, {"compile", ".", "assert", "text", "@old", "stale"}, {"open", "foo", "bar"}} {
		if validateIDE(a) == nil {
			t.Fatal(a)
		}
	}
	if err := validateIDE([]string{"compile", ".", "assert", "data", "count", "0"}); err != nil {
		t.Fatal(err)
	}
}

func TestCompileLayoutRejected(t *testing.T) {
	if validateIDE([]string{"compile", "project", "assert", "layout", "#one"}) == nil {
		t.Fatal("unsupported compile check")
	}
}
