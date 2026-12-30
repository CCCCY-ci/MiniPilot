// Package tests exercises the compiled program through its public interfaces.
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a binary and starts a local session")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "minipilot.exe")
	if out, err := exec.Command("go", "build", "-o", exe, "..").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var connects atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connects.Add(1)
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
			result := map[string]any{"pageId": 1, "path": "pages/home"}
			switch req.Method {
			case "App.getCurrentPage":
			case "App.captureScreenshot":
				result = map[string]any{"data": "dGVzdA=="}
			default:
				t.Errorf("unexpected action %q", req.Method)
				return
			}
			if c.WriteJSON(map[string]any{"id": req.ID, "result": result}) != nil {
				return
			}
		}
	}))
	defer server.Close()
	port := strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)
	run := func(input string, wantOK bool, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, append([]string{"-port", port, "-idle", "15s"}, args...)...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		if (err == nil) != wantOK || ctx.Err() != nil {
			t.Fatalf("%v: %v %s", args, err, stderr.String())
		}
		if !wantOK {
			return stderr.String()
		}
		return strings.TrimSpace(string(output))
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("taken.png", "existing")
	write("bad.json", `[["click","#send"],["screenshot","taken.png"]]`)
	if msg := run("", false, "run", "bad.json"); !strings.Contains(msg, "step 2") || connects.Load() != 0 {
		t.Fatal(msg)
	}
	direct := run("", true, "-direct", "page")
	if !strings.Contains(direct, "pages/home") {
		t.Fatal(direct)
	}
	if status := run("", true, "status"); !strings.Contains(status, `"running":false`) {
		t.Fatal(status)
	}
	func() {
		defer run("", true, "stop")
		if run("", true, "page") != direct || run("", true, "page") != direct || connects.Load() != 2 {
			t.Fatal("session did not reuse connection")
		}
		write("case.json", `[["screenshot","image.png"],["page"]]`)
		result := run("", true, "run", "case.json")
		if !strings.HasSuffix(result, direct) {
			t.Fatal(result)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "image.png")); err != nil || string(b) != "test" {
			t.Fatal("image not saved in caller directory", err)
		}
	}()
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"minipilot_run","arguments":{"steps":[["page"]]}}}
`
	lines := strings.Split(run(input, true, "mcp"), "\n")
	var reply struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if len(lines) != 2 || json.Unmarshal([]byte(lines[1]), &reply) != nil || reply.Result.IsError || len(reply.Result.Content) != 1 || reply.Result.Content[0].Text != direct {
		t.Fatal(lines)
	}
}
