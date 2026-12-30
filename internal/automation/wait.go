package automation

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"minipilot/internal/snapshot"
)

const quietPeriod = 500 * time.Millisecond

func validateWait(s []string) error {
	if len(s) == 4 && s[1] == "--data" {
		return ValidateAssert([]string{"assert", "data", s[2], s[3]})
	}
	if len(s) == 2 && (s[1] == "--stable" || s[1] == "--network-idle") {
		return nil
	}
	if len(s) == 2 && !strings.HasPrefix(s[1], "--") && strings.TrimSpace(s[1]) != "" {
		return nil
	}
	if len(s) == 3 && strings.TrimSpace(s[2]) != "" {
		switch s[1] {
		case "--page":
			return nil
		case "--gone":
			if !strings.HasPrefix(s[2], "@") {
				return nil
			}
		}
	}
	if len(s) == 4 && s[1] == "--text" && strings.TrimSpace(s[2]) != "" {
		return nil
	}
	return errors.New("wait TARGET | --stable | --network-idle | --page PATH | --gone SELECTOR | --text TARGET TEXT | --data KEY JSON")
}

// Retain only observations from this call. Standalone waits never advance
// the diff baseline; snapshot --stable publishes the final sample once.
func (x *Client) waitStable(publish, diff bool) error {
	var prev []snapshot.Node
	var key string
	var since time.Time
	for {
		current, nodes, els, err := x.observe()
		delay := 180 * time.Millisecond
		if err != nil {
			if x.broken {
				return err
			}
			prev = nil
		} else if key != current || !slices.Equal(nodes, prev) {
			key, prev, since = current, nodes, time.Now()
		} else if remaining := quietPeriod - time.Since(since); remaining > 0 {
			delay = min(delay, remaining)
		} else {
			if publish {
				x.emitSnapshot(current, nodes, els, diff)
			} else {
				x.emit(obj{"ready": "--stable"})
			}
			return nil
		}
		if !x.sleepPoll(delay) {
			return errors.Join(errors.New("wait --stable timeout"), err)
		}
	}
}

func (x *Client) sleepPoll(delay time.Duration) bool {
	left := time.Until(x.deadline)
	if left < 120*time.Millisecond {
		return false
	}
	time.Sleep(min(delay, left-90*time.Millisecond))
	return true
}

// Each poll uses the same deadline and never replays a page action.
func (x *Client) wait(a []string) error {
	mode := a[1]
	if mode == "--stable" {
		return x.waitStable(false, false)
	}
	since := time.Now()
	var ping time.Time
	var last error
	for poll := 0; ; poll++ {
		var ok bool
		var err error
		delay := time.Duration(min(400, 100+max(0, poll-2)*50)) * time.Millisecond
		switch mode {
		case "--network-idle":
			if x.inbox == nil {
				return errors.New("run trace start before waiting for network idle")
			}
			delay = 100 * time.Millisecond
			candidate, e := x.logs.idle(since, time.Now())
			if e != nil {
				return e
			}
			// The active reader tracks network events during sleeps. Fence
			// success with a reply to drain any events still in transit.
			if !candidate && time.Since(ping) < time.Second {
				break
			}
			ping = time.Now()
			if _, err = x.call("App.getCurrentPage", obj{}); err == nil {
				ok, err = x.logs.idle(since, time.Now())
				if err != nil {
					return err
				}
			}
		case "--page":
			ok, err = x.matches([]string{"assert", "page", a[2]})
		case "--text":
			ok, err = x.matches([]string{"assert", "text", a[2], a[3]})
		case "--data":
			ok, err = x.matches([]string{"assert", "data", a[2], a[3]})
		case "--gone":
			// Never treat a missing page, a disconnect or a malformed selector as absence.
			var page obj
			page, err = x.call("App.getCurrentPage", obj{})
			if err == nil && page["pageId"] != nil {
				var r obj
				r, err = x.call("Page.getElements", obj{"pageId": page["pageId"], "selector": a[2]})
				els, valid := r["elements"].([]any)
				ok = err == nil && valid && len(els) == 0
			}
		default:
			ok, err = x.matches([]string{"assert", "exists", mode})
		}
		if err != nil {
			if x.broken || strings.Contains(err.Error(), "stale reference") {
				return err
			}
			last = err
		} else {
			last = nil
		}
		if ok {
			x.emit(obj{"ready": mode})
			return nil
		}
		if !x.sleepPoll(delay) {
			if last != nil {
				return fmt.Errorf("wait %s timeout: %w", mode, last)
			}
			return fmt.Errorf("wait %s timeout", mode)
		}
	}
}

func (h *history) idle(start, now time.Time) (bool, error) {
	h.Lock()
	defer h.Unlock()
	if !h.active {
		return false, errors.New("run trace start before waiting for network idle")
	}
	if h.overflow {
		return false, errors.New("request tracking overflow; restart trace")
	}
	return len(h.pending) == 0 && now.Sub(start) >= quietPeriod && now.Sub(h.activity) >= quietPeriod, nil
}

func (h *history) trackNetwork(event string, data obj) {
	id := str(data["requestId"])
	switch event {
	case "requestWillBeSent":
		if id == "" || len(h.pending) >= capacity {
			h.overflow = true
			return
		}
		if h.pending == nil {
			h.pending = make(map[string]bool)
		}
		h.pending[id] = true
	case "loadingFinished", "loadingFailed":
		delete(h.pending, id)
	case "responseReceived", "dataReceived":
	default:
		return
	}
	h.activity = time.Now()
}
