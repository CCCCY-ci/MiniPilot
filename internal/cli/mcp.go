package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"minipilot/internal/automation"
	"minipilot/internal/buildinfo"
	"minipilot/internal/devtools"
)

// One stdio peer owns one simulator connection. Keep actions ordered and
// never retry a failed interaction on a replacement connection.
type pilotMCP struct {
	port, ide   int
	timeout     time.Duration
	project     string
	x           *automation.Client
	initialized bool
	afterIDE    bool
}

func (s *pilotMCP) close() {
	if s.x != nil {
		s.x.Close()
		s.x = nil
	}
}

func (s *pilotMCP) tools() []obj {
	str := obj{"type": "string"}
	targets := obj{"type": "array", "items": str, "maxItems": 24}
	tool := func(name, desc string, props obj, required ...string) obj {
		schema := obj{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return obj{"name": name, "description": desc, "inputSchema": schema}
	}
	tools := []obj{
		tool("minipilot_page", "Read current simulator page and device. Verify the app before interacting.", obj{}),
		tool("minipilot_snapshot", "Read visible roles, labels and temporary refs for the current page.", obj{}),
		tool("minipilot_screenshot", "Return a PNG directly. Optional targets add numbered layout boxes. No file writes.", obj{"targets": targets}),
		tool("minipilot_run", "Run 1-64 MiniPilot command arrays in order. Examples: [[\"wait\",\"--stable\"],[\"click\",\"@button:Search\"],[\"assert\",\"page\",\"pages/results\"]]. Supports navigation, interactions, layout, snapshots, waits, assertions and trace diagnostics. No file, mock or storage commands. Stops on failure without replay.", obj{"steps": obj{"type": "array", "minItems": 1, "maxItems": 64, "items": obj{"type": "array", "items": str, "minItems": 1}}}, "steps"),
	}
	if s.project != "" {
		tools = append(tools, tool("minipilot_open", "Open or recompile the fixed project in the running IDE and wait for its page. Resets state, refs and tracing.", obj{}))
		tools = append(tools, tool("minipilot_device", "Read IDE device list or set a named model for the configured project. Requires IDE authorization. Restore after testing.", obj{"model": str}),
			tool("minipilot_theme", "Set simulator theme for the configured project. Requires IDE authorization.", obj{"mode": obj{"type": "string", "enum": []string{"dark", "light"}}}, "mode"))
	}
	return tools
}

func mcpSteps(args obj) ([][]string, error) {
	b, _ := json.Marshal(args["steps"])
	steps, err := automation.DecodeSteps(b)
	if len(args) != 1 || err != nil || len(steps) < 1 || len(steps) > 64 {
		return nil, errors.New("expected 1..64 command arrays")
	}
	for i, a := range steps {
		if len(a) == 0 {
			return nil, errors.New("empty command")
		}
		switch a[0] {
		case "page", "system", "snapshot", "pages", "wait", "assert", "layout", "viewport", "reveal", "click", "fill", "scroll", "navigate", "tab", "back", "redirect", "relaunch", "tap", "longpress", "swipe", "drag", "style", "attr", "value", "trace", "console", "network", "errors":
		default:
			return nil, fmt.Errorf("step %d unavailable via MCP", i+1)
		}
	}
	return steps, automation.Validate(steps, true)
}

func mcpText(v string) obj { return obj{"type": "text", "text": v} }
func (s *pilotMCP) call(name string, args obj) ([]obj, error) {
	var steps [][]string
	switch name {
	case "minipilot_open":
		if s.project == "" || len(args) != 0 {
			return nil, errors.New("requires a configured project and no arguments")
		}
		port, err := devtools.Discover(s.ide)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
		defer cancel()
		end, _ := ctx.Deadline()
		s.close()
		_, actual, err := openAutomation(ctx, port, s.project, s.port, end)
		if err != nil {
			return nil, err
		}
		s.port = actual
		s.afterIDE = true
		path, err := automation.AwaitPage(actual, end, nil)
		if err != nil {
			return nil, err
		}
		s.afterIDE = false
		b, _ := json.Marshal(obj{"path": path, "autoPort": actual, "ready": true})
		return []obj{mcpText(string(b))}, nil
	case "minipilot_device", "minipilot_theme":
		if s.project == "" {
			return nil, errors.New("start mcp with a project directory")
		}
		a := []string{"device", s.project}
		key := "model"
		if name == "minipilot_theme" {
			a[0] = "theme"
			key = "mode"
		}
		if len(args) != 0 {
			v, ok := args[key].(string)
			if !ok || len(args) != 1 || strings.TrimSpace(v) == "" {
				return nil, errors.New("expected " + key)
			}
			a = append(a, v)
		}
		// Even reading the device list can replace the IDE automation peer.
		s.close()
		s.afterIDE = true
		data, err := devtools.Device(a, s.timeout, s.ide)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(data)
		return []obj{mcpText(string(b))}, nil
	case "minipilot_page", "minipilot_snapshot":
		if len(args) > 0 {
			return nil, errors.New("expected no arguments")
		}
		steps = [][]string{{"page"}, {"system"}}
		if name == "minipilot_snapshot" {
			steps = [][]string{{"snapshot"}}
		}
	case "minipilot_screenshot":
		steps = [][]string{{"screenshot", "inline.png"}}
		if len(args) != 0 {
			var targets []string
			b, _ := json.Marshal(args["targets"])
			if len(args) != 1 || json.Unmarshal(b, &targets) != nil || targets == nil {
				return nil, errors.New("expected targets array")
			}
			if len(targets) > 0 {
				if err := automation.ValidateLayout(targets); err != nil {
					return nil, err
				}
				steps = [][]string{append([]string{"annotate", "inline.png"}, targets...)}
			}
		}
	case "minipilot_run":
		var err error
		steps, err = mcpSteps(args)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unknown MiniPilot tool")
	}
	end := time.Now().Add(s.timeout)
	if s.afterIDE {
		if _, err := automation.AwaitPage(s.port, end, nil); err != nil {
			return nil, fmt.Errorf("waiting for simulator after device operation: %w", err)
		}
		s.afterIDE = false
	}
	if s.x == nil {
		x, err := automation.Dial(s.port, end)
		if err != nil {
			return nil, err
		}
		s.x = x
	}
	x := s.x
	x.Reset(end)

	var content []obj
	size := 0
	send := func(v any) {
		if img, ok := v.(automation.ImageResult); ok {
			content = append(content, obj{"type": "image", "mimeType": "image/png", "data": img.Data})
			return
		}
		b, _ := json.Marshal(v)
		size += len(b)
		if size <= 512<<10 {
			content = append(content, mcpText(string(b)))
		}
	}
	defer func() {
		if x.Broken() {
			s.close()
		}
	}()
	for i, step := range steps {
		if err := x.RemoteStep(step, send); err != nil {
			return content, fmt.Errorf("step %d: %w", i+1, err)
		}
		if size > 512<<10 {
			return content, fmt.Errorf("step %d completed but output exceeds 512 KiB; remaining steps skipped", i+1)
		}
	}
	return content, nil
}

func (s *pilotMCP) handle(line []byte) obj {
	var msg obj
	d := json.NewDecoder(bytes.NewReader(line))
	d.UseNumber()
	if d.Decode(&msg) != nil || d.Decode(new(any)) != io.EOF {
		return obj{"jsonrpc": "2.0", "id": nil, "error": obj{"code": -32700, "message": "parse error"}}
	}
	id, hasID := msg["id"]
	reply := obj{"jsonrpc": "2.0", "id": id}
	fail := func(code int, message string) obj {
		reply["error"] = obj{"code": code, "message": message}
		return reply
	}
	method, _ := msg["method"].(string)
	if msg["jsonrpc"] != "2.0" || method == "" {
		return fail(-32600, "invalid request")
	}
	if !hasID {
		return nil
	}
	params := fields(msg["params"])
	switch method {
	case "initialize":
		protocol, _ := params["protocolVersion"].(string)
		switch protocol {
		case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			protocol = "2025-03-26"
		}
		reply["result"] = obj{"protocolVersion": protocol, "capabilities": obj{"tools": obj{}}, "serverInfo": obj{"name": "minipilot", "version": buildinfo.Version}}
		s.initialized = true
	case "ping":
		reply["result"] = obj{}
	case "tools/list", "tools/call":
		if !s.initialized {
			return fail(-32600, "initialize first")
		}
		if method == "tools/list" {
			reply["result"] = obj{"tools": s.tools()}
			break
		}
		name, _ := params["name"].(string)
		args := fields(params["arguments"])
		if name == "" || params["arguments"] != nil && args == nil {
			return fail(-32602, "invalid tool parameters")
		}
		content, err := s.call(name, args)
		if err != nil {
			content = append(content, mcpText(err.Error()))
		}
		reply["result"] = obj{"content": content, "isError": err != nil}
	default:
		return fail(-32601, "method not found")
	}
	return reply
}

func (s *pilotMCP) serve(in io.Reader, out io.Writer) error {
	defer s.close()
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, 1<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		if resp := s.handle(sc.Bytes()); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}
