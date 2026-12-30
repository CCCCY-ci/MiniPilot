package automation

import (
	"fmt"
	"testing"
	"time"
)

func TestNetworkQuietWindow(t *testing.T) {
	var h history
	now := time.Now()
	if _, err := h.idle(now, now); err == nil {
		t.Fatal("inactive")
	}
	h.reset(true)
	event := func(name, id string) { h.capture(cdp("Network", name, map[string]any{"requestId": id})) }
	event("requestWillBeSent", "1")
	event("responseReceived", "1")
	h.reset(true)
	if ok, _ := h.idle(now, now.Add(time.Second)); ok {
		t.Fatal("body still pending after clear")
	}
	event("loadingFinished", "1")
	if ok, _ := h.idle(now, now); ok {
		t.Fatal("not yet quiet")
	}
	if ok, err := h.idle(now, now.Add(2*time.Second)); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for i := 0; i <= capacity; i++ {
		event("requestWillBeSent", fmt.Sprint(i))
	}
	if _, err := h.idle(now, now.Add(time.Minute)); err == nil {
		t.Fatal("overflow")
	}
}

func TestWaitArgs(t *testing.T) {
	for _, a := range [][]string{{"wait", "--page"}, {"wait", "--gone", "@old"}, {"wait", "--text", "#btn"}, {"wait", "--typo"}, {"wait"}} {
		if Validate([][]string{a}, true) == nil {
			t.Fatal(a)
		}
	}
	for _, a := range [][]string{{"wait", "#btn"}, {"wait", "--stable"}, {"wait", "--text", "#btn", "OK"}, {"wait", "--network-idle"}, {"wait", "--page", "pages/index"}, {"wait", "--gone", "#tip"}} {
		if err := Validate([][]string{a}, true); err != nil {
			t.Fatal(a, err)
		}
	}
}

func TestDataWait(t *testing.T) {
	if validateWait([]string{"wait", "--data", "loading", "false"}) != nil || validateWait([]string{"wait", "--data", "loading", "invalid"}) == nil {
		t.Fatal("data wait validation")
	}
}
