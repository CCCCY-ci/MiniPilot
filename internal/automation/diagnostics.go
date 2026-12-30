package automation

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const capacity = 128

type record struct {
	Kind   string `json:"kind"`
	Level  string `json:"level,omitempty"`
	Text   string `json:"text,omitempty"`
	URL    string `json:"url,omitempty"`
	Method string `json:"method,omitempty"`
	Status int    `json:"status,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	ID     string `json:"id,omitempty"`
}
type history struct {
	sync.Mutex
	active   bool
	entries  [capacity]record
	total    int
	pending  map[string]bool
	activity time.Time
	overflow bool
}

func (h *history) reset(active bool) {
	h.Lock()
	defer h.Unlock()
	if !active || !h.active {
		h.pending = nil
		h.overflow = false
		h.activity = time.Now()
	}
	h.active = active
	h.total = 0
	h.entries = [capacity]record{}
}

func short(s string) string {
	if len(s) > 768 {
		return strings.ToValidUTF8(s[:768], "") + "…"
	}
	return s
}

func str(v any) string { s, _ := v.(string); return short(s) }
func fields(v any) obj { m, _ := v.(map[string]any); return m }
func textArgs(v any) string {
	args, _ := v.([]any)
	var parts []string
	for _, arg := range args[:min(12, len(args))] {
		a := fields(arg)
		switch value := a["value"].(type) {
		case string:
			parts = append(parts, short(value))
		case float64, bool:
			parts = append(parts, fmt.Sprint(value))
		default:
			parts = append(parts, str(a["description"]))
		}
	}
	return short(strings.Join(parts, " "))
}

func (h *history) capture(m obj) {
	h.Lock()
	defer h.Unlock()
	if !h.active {
		return
	}
	p := fields(m["params"])
	data := fields(p["params"])
	var r record
	switch m["method"] {
	case "App.exceptionThrown":
		r = record{Kind: "console", Level: "exception", Text: str(p["message"])}
	case "App.CDPEvent":
		if p["domain"] == "Network" {
			h.trackNetwork(str(p["event"]), data)
		}
		switch str(p["domain"]) + "." + str(p["event"]) {
		case "Runtime.consoleAPICalled":
			// DevTools replays previous console messages with a zero timestamp.
			if data["timestamp"] == float64(0) {
				return
			}
			r = record{Kind: "console", Level: str(data["type"]), Text: textArgs(data["args"])}
		case "Runtime.exceptionThrown":
			details := fields(data["exceptionDetails"])
			r = record{Kind: "console", Level: "exception", Text: short(str(details["text"]) + " " + str(fields(details["exception"])["description"]))}
		case "Network.requestWillBeSent":
			req := fields(data["request"])
			r = record{Kind: "network", ID: str(data["requestId"]), Method: str(req["method"])}
			if u, err := url.Parse(str(req["url"])); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
				r.URL = short(u.Scheme + "://" + u.Host + u.EscapedPath())
			}
		case "Network.responseReceived", "Network.loadingFailed":
			id := str(data["requestId"])
			if id == "" {
				return
			}
			for i := h.total - 1; i >= max(0, h.total-capacity); i-- {
				old := &h.entries[i%capacity]
				if old.Kind == "network" && old.ID == id {
					if p["event"] == "loadingFailed" {
						old.Failed = true
					} else {
						code, _ := fields(data["response"])["status"].(float64)
						old.Status = int(code)
						old.Failed = old.Failed || code >= 400
					}
					return
				}
			}
			return
		default:
			return
		}
	default:
		return
	}
	h.entries[h.total%capacity] = r
	h.total++
}

func (h *history) report(cmd string, failed bool) (obj, error) {
	h.Lock()
	defer h.Unlock()
	if !h.active {
		return nil, errors.New("diagnostics inactive; run trace start before reproducing")
	}
	rows := []record{}
	for i := max(0, h.total-capacity); i < h.total; i++ {
		r := h.entries[i%capacity]
		bad := r.Failed || r.Level == "error" || r.Level == "exception" || r.Level == "assert"
		if (cmd == r.Kind || cmd == "errors") && (!(failed || cmd == "errors") || bad) {
			rows = append(rows, r)
		}
	}
	return obj{"entries": rows, "evicted": max(0, h.total-capacity)}, nil
}

// While tracing, a single reader drains events even between CLI invocations.
// Only one RPC is in flight. Repeated replies cannot block the reader.
func (x *Client) startReader() {
	if x.inbox != nil {
		return
	}
	x.inbox = make(chan obj, 1)
	x.c.SetReadDeadline(time.Time{})
	go func() {
		defer close(x.inbox)
		last := ""
		for {
			var m obj
			if err := x.c.ReadJSON(&m); err != nil {
				return
			}
			id, _ := m["id"].(string)
			if id == "" {
				x.logs.capture(m)
				continue
			}
			if id != strconv.FormatInt(x.pending.Load(), 10) || id == last {
				continue
			}
			last = id
			select {
			case x.inbox <- m:
			default:
				return
			}
		}
	}()
}

func (x *Client) diagnose(a []string) error {
	if a[0] != "trace" {
		if x.inbox != nil {
			select {
			case <-x.inbox:
				x.broken = true
				return errors.New("trace disconnected; start a new trace")
			default:
			}
		}
		r, err := x.logs.report(a[0], len(a) == 2)
		if err != nil {
			return err
		}
		x.emit(r)
		return nil
	}
	switch a[1] {
	case "clear":
		if !x.logs.active {
			return errors.New("run trace start first")
		}
		x.logs.reset(true)
	case "start", "stop":
		enable := a[1] == "start"
		action := "disable"
		if enable {
			action = "enable"
			x.startReader()
			if _, err := x.call("App.CDPEnable", obj{}); err != nil {
				x.broken = true
				return err
			}
		} else if x.inbox == nil {
			return errors.New("no active trace")
		}
		x.logs.reset(enable)
		for _, domain := range []string{"Runtime", "Network"} {
			if _, err := x.call("App.CDPCommand", obj{"domain": domain, "method": action, "params": obj{}}); err != nil {
				x.broken = true
				return err
			}
		}
	}
	x.emit(obj{"trace": a[1]})
	return nil
}
