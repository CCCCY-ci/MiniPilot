package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPilotStdio(t *testing.T) {
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":"tools","method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"minipilot_run","arguments":{"steps":[["click","#start"],["storage","keys"]]}}}
{"jsonrpc":"2.0","id":4,"method":"ping"}
`)
	var out bytes.Buffer
	s := &pilotMCP{}
	if err := s.serve(in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatal(out.String())
	}
	for _, line := range lines {
		if !json.Valid([]byte(line)) {
			t.Fatal(line)
		}
	}
	if !strings.Contains(lines[0], "2025-06-18") || strings.Contains(lines[1], "minipilot_device") || !strings.Contains(lines[1], "minipilot_screenshot") || !strings.Contains(lines[2], "step 2 unavailable") || !strings.Contains(lines[3], `"result":{}`) {
		t.Fatal(out.String())
	}
	s.project = "project"
	if len(s.tools()) != 7 {
		t.Fatal("missing project tools")
	}
}

func TestMCPAllowlist(t *testing.T) {
	for _, step := range [][]string{{"run", "batch.json"}, {"screenshot", "output.png"}, {"annotate", "a.png", "#x"}, {"console", "--follow"}, {"mock", "network", "wifi"}, {"storage", "keys"}, {}} {
		if _, err := mcpSteps(obj{"steps": [][]string{step}}); err == nil {
			t.Fatal(step)
		}
	}
	if _, err := mcpSteps(obj{"steps": [][]string{{"wait", "--stable"}, {"assert", "layout", "#box"}}}); err != nil {
		t.Fatal(err)
	}
}
