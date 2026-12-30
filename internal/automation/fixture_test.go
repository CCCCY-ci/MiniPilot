package automation

import (
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestFixtureValidation(t *testing.T) {
	base := "http://127.0.0.1:8080/search"
	for _, s := range [][]string{
		{"mock", "http", "http://0.0.0.0:8000/a", "drop"},
		{"mock", "http", "http://127.0.0.1:80/a", "drop"},
		{"mock", "http", base + "?k=a&k=b", "drop"},
		{"mock", "http", base, "503", "bad"},
		{"mock", "http", base, "200", "{}", "30001"},
		{"mock", "http", base, "204", "{}"},
	} {
		if Validate([][]string{s}, true) == nil {
			t.Fatal(s)
		}
	}
	if Validate([][]string{{"mock", "http", base, "drop"}}, false) == nil {
		t.Fatal("standalone mock")
	}
}

func TestFixtureLifecycle(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	url := "http://" + addr + "/search?kind=item"
	x := &Client{out: func(any) {}}
	defer x.fixture.Close()
	start := []string{"mock", "http", url, "200", `{"data":[]}`, "40"}
	verify := []string{"mock", "http", "verify"}
	if x.run(start) == nil {
		t.Fatal("port in use")
	}
	ln.Close()
	if err = x.run(start); err != nil {
		t.Fatal(err)
	}
	h := http.Client{Timeout: 2 * time.Second}
	for _, u := range []string{url + "s", url + "&kind=item", "http://" + addr + "/other"} {
		resp, err := h.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatal(resp.StatusCode)
		}
	}
	if x.run(verify) == nil {
		t.Fatal("false hit")
	}
	before := time.Now()
	resp, err := h.Get(url + "&page=2")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || string(b) != start[4] || time.Since(before) < 40*time.Millisecond || x.run(verify) != nil {
		t.Fatal(err, string(b))
	}
	if err = x.run([]string{"mock", "http", url, "drop"}); err != nil || x.run(verify) == nil {
		t.Fatal("rule not reset")
	}
	if resp, err = h.Get(url); err == nil {
		resp.Body.Close()
		t.Fatal("expected dropped connection")
	}
	if err = x.run(verify); err != nil {
		t.Fatal(err)
	}
	if err = x.CleanupMock(); err != nil {
		t.Fatal(err)
	}
	if err = x.Execute([][]string{start, verify}, true, nil, "", nil); err == nil || x.fixture.Active() {
		t.Fatal("failed batch retained listener")
	}
	again, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}
