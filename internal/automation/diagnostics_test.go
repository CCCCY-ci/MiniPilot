package automation

import (
	"encoding/json"
	"strings"
	"testing"

	"minipilot/internal/snapshot"
)

func cdp(domain, event string, p map[string]any) obj {
	return obj{"method": "App.CDPEvent", "params": map[string]any{"domain": domain, "event": event, "params": p}}
}

func TestNetworkSummary(t *testing.T) {
	var h history
	h.reset(true)
	for _, id := range []string{"ok", "bad", "lost"} {
		h.capture(cdp("Network", "requestWillBeSent", map[string]any{"requestId": id, "request": map[string]any{"method": "GET", "url": "https://user:secret@test.invalid/route?secret=1#secret", "headers": "secret", "postData": "secret"}}))
	}
	for id, status := range map[string]float64{"ok": 200, "bad": 503} {
		h.capture(cdp("Network", "responseReceived", map[string]any{"requestId": id, "response": map[string]any{"status": status}}))
	}
	h.capture(cdp("Network", "loadingFailed", map[string]any{"requestId": "lost"}))
	report, _ := h.report("network", true)
	entries := report["entries"].([]record)
	b, _ := json.Marshal(report)
	if len(entries) != 2 || entries[0].Status != 503 || entries[1].ID != "lost" || entries[1].URL != "https://test.invalid/route" || strings.Contains(string(b), "secret") {
		t.Fatal(report)
	}
}

func TestHistoryBounds(t *testing.T) {
	var h history
	if _, err := h.report("errors", false); err == nil {
		t.Fatal("inactive")
	}
	h.reset(true)
	h.capture(cdp("Runtime", "consoleAPICalled", map[string]any{"timestamp": float64(0)}))
	for i := 0; i < capacity; i++ {
		h.capture(cdp("Runtime", "consoleAPICalled", map[string]any{"type": "log"}))
	}
	h.capture(obj{"method": "App.exceptionThrown", "params": map[string]any{"message": "boom"}})
	report, _ := h.report("errors", false)
	entries := report["entries"].([]record)
	if report["evicted"] != 1 || len(entries) != 1 || entries[0].Text != "boom" {
		t.Fatal(report)
	}
	h.reset(false)
	if h.entries[0].Text != "" || h.total != 0 {
		t.Fatal("not cleared")
	}
}

func TestAnonymousComponent(t *testing.T) {
	nodes, err := snapshot.Parse(`<view><button>Go</button><pages/widgets/sample id="x"><button>Go</button></pages/widgets/sample></view>`)
	if err != nil || len(nodes) != 4 || nodes[2].Role != "component" {
		t.Fatal(nodes, err)
	}
	var v viewState
	els := []element{{}, {}, {}, {parent: "/9"}}
	v.update("2:p", nodes, []string{"1", "2", "9", "3"}, false, els...)
	a, b := v.nodes[0].Ref, v.nodes[2].Ref
	if a == "" || b == "" || a == b || v.refs[b].Scope != "/9" {
		t.Fatal(v.nodes)
	}
	nodes[3].Label = "changed"
	v.update("2:p", nodes, []string{"1", "2", "9", "3"}, true, els...)
	if _, ok := v.refs[b]; ok {
		t.Fatal("reused stale anonymous reference")
	}
}
