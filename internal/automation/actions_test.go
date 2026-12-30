package automation

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"minipilot/internal/snapshot"
)

func TestUniqueLabel(t *testing.T) {
	nodes, err := snapshot.Parse("<view><text>查商品</text><button hidden='true'>查商品</button><button><text>查商品</text></button><button>查商品</button></view>")
	if err != nil {
		t.Fatal(err)
	}
	if i, err := uniqueLabel(nodes[:5], "button", "查商品"); err != nil || i != 3 {
		t.Fatal(i, err)
	}
	if i, err := uniqueLabel(nodes, "button", "商品"); err != nil || i != -1 {
		t.Fatal(i, err)
	}
	if _, err := uniqueLabel(nodes, "button", "查商品"); err == nil {
		t.Fatal("ambiguous match")
	}
}

func TestClickSequence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for i, method := range []string{"App.getCurrentPage", "Page.getElement", "Element.tap"} {
			var req struct {
				ID, Method string
				Params     obj
			}
			if err := c.ReadJSON(&req); err != nil {
				t.Error(err)
				return
			}
			if req.Method != method || i > 0 && req.Params["pageId"] != float64(2) || i == 1 && req.Params["selector"] != "#add" || i == 2 && req.Params["elementId"] != "btn" {
				t.Errorf("unexpected request: %+v", req)
				return
			}
			c.WriteJSON(obj{"method": "App.initialized"})
			c.WriteJSON(obj{"id": req.ID, "result": []obj{{"pageId": 2}, {"elementId": "btn"}, {}}[i]})
		}
	}))
	defer server.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if err := (&Client{c: c, deadline: time.Now().Add(2 * time.Second)}).run([]string{"click", "#add"}); err != nil {
		t.Fatal(err)
	}
}

func TestConditionalSnapshot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := new(websocket.Upgrader).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		rendering := true
		for {
			var req struct{ ID, Method string }
			if c.ReadJSON(&req) != nil {
				return
			}
			var result obj
			switch req.Method {
			case "App.getCurrentPage":
				result = obj{"pageId": 1, "path": "pages/index"}
			case "Page.getElements":
				var els []obj
				for i, tag := range []string{"view", "button", "wx:if", "text", "wx:for", "virtual", "button", "virtual", "button"} {
					els = append(els, obj{"tagName": tag, "elementId": i + 1})
				}
				result = obj{"elements": els}
			case "Element.getWXML":
				if rendering {
					rendering = false
					result = obj{"wxml": "<view><button/><text/><button/><button/><button/></view>"}
					break
				}
				result = obj{"wxml": "<view id='root'><button>Fetch</button><text>ready</text><button>Row 1</button><button>Row 2</button></view>"}
			default:
				t.Error(req.Method)
				return
			}
			c.WriteJSON(obj{"id": req.ID, "result": result})
		}
	}))
	defer server.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	x := &Client{c: c, out: func(any) {}}
	x.Reset(time.Now().Add(4 * time.Second))
	if err = x.snapshot(false); err != nil {
		t.Fatal(err)
	}
	if len(x.state.nodes) != 5 || x.state.refs[x.state.nodes[4].Ref].ID != "9" {
		t.Fatal(x.state)
	}
	got, err := x.resolve(obj{"pageId": 1, "path": "pages/index"}, "@button:Row 2")
	if err != nil || got.ID != "9" || x.state.seq != 5 {
		t.Fatal(got, err, x.state.seq)
	}
	if err = x.wait([]string{"wait", "--stable"}); err != nil {
		t.Fatal(err)
	}
}
