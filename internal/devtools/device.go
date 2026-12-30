package devtools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"minipilot/internal/buildinfo"
)

// Only these IDE operations use the separate authenticated loopback MCP service.
func Device(args []string, timeout time.Duration, idePort int) (obj, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return DeviceContext(ctx, args, idePort)
}
func DeviceContext(ctx context.Context, args []string, idePort int) (obj, error) {
	if len(args) < 2 || len(args) > 3 || strings.TrimSpace(args[1]) == "" {
		return nil, errors.New("expected device PROJECT [MODEL] or theme PROJECT dark|light")
	}
	root, err := ProjectRoot(args[1], false)
	if err != nil {
		return nil, err
	}
	input := obj{"project": root}
	name := "simulator_get_device"
	if args[0] == "theme" {
		if len(args) != 3 || (args[2] != "dark" && args[2] != "light") {
			return nil, errors.New("expected theme PROJECT dark|light")
		}
		name = "simulator_set_darkmode"
		input["mode"] = args[2]
	} else if len(args) == 3 {
		if strings.TrimSpace(args[2]) == "" {
			return nil, errors.New("missing device name")
		}
		name = "simulator_set_device"
		input["device"] = args[2]
	}
	port, err := DevicePort(idePort)
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(os.Getenv("MINIPILOT_MCP_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("WECHAT_DEVTOOLS_CLI_TOKEN"))
	}
	if file := os.Getenv("MINIPILOT_MCP_CONFIG"); token == "" && file != "" {
		token, err = ideToken(file)
		if err != nil {
			return nil, err
		}
	}
	if token == "" {
		return nil, errors.New("configure MINIPILOT_MCP_TOKEN for the authorized local IDE MCP service")
	}
	return callDevice(ctx, port, token, name, input)
}
func DevicePort(port int) (int, error) {
	var err error
	if configured := os.Getenv("MINIPILOT_MCP_PORT"); port == 0 && configured != "" {
		port, err = strconv.Atoi(configured)
		if err != nil || port <= 0 {
			return 0, errors.New("invalid MINIPILOT_MCP_PORT")
		}
	}
	return Discover(port)
}

// Only read an explicitly selected config. Never execute a config command.
func ideToken(file string) (string, error) {
	if !filepath.IsAbs(file) {
		return "", errors.New("MINIPILOT_MCP_CONFIG requires an absolute path")
	}
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var cfg struct {
		Servers map[string]struct {
			Args []string `json:"args"`
		} `json:"mcpServers"`
	}
	if json.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&cfg) != nil {
		return "", errors.New("invalid MCP JSON configuration")
	}
	args := cfg.Servers["wechat-devtools"].Args
	for i, v := range args {
		if strings.HasPrefix(v, "--token=") {
			return strings.TrimSpace(strings.TrimPrefix(v, "--token=")), nil
		}
		if v == "--token" && i+1 < len(args) {
			return strings.TrimSpace(args[i+1]), nil
		}
	}
	return "", errors.New("missing wechat-devtools token in selected MCP config")
}

func callDevice(ctx context.Context, port int, token, name string, input obj) (obj, error) {
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
	sessionID := ""
	send := func(method string, id int, params obj) (obj, error) {
		msg := obj{"jsonrpc": "2.0", "method": method, "params": params}
		if id > 0 {
			msg["id"] = id
		}
		data, err := json.Marshal(msg)
		if err != nil {
			return nil, err
		}
		verb := http.MethodPost
		if method == "" {
			verb = http.MethodDelete
			data = nil
		}
		req, err := http.NewRequestWithContext(ctx, verb, endpoint, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Wechatide-Mcp-Entry", "skill-call")
		if method == "tools/call" {
			req.Header.Set("X-Wechatide-Requested-Tool", name)
		}
		req.Header.Set("MCP-Protocol-Version", "2025-03-26")
		if sessionID != "" {
			req.Header.Set("Mcp-Session-Id", sessionID)
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return nil, fmt.Errorf("IDE MCP %s HTTP %d", method, res.StatusCode)
		}
		if id == 0 {
			return nil, nil
		}
		if method == "initialize" {
			sessionID = res.Header.Get("Mcp-Session-Id")
		}
		return readDeviceReply(res, id)
	}
	if _, err := send("initialize", 1, obj{"protocolVersion": "2025-03-26", "capabilities": obj{}, "clientInfo": obj{"name": "MiniPilot", "version": buildinfo.Version}}); err != nil {
		return nil, err
	}
	if sessionID != "" {
		defer send("", 0, nil)
	}
	if _, err := send("notifications/initialized", 0, obj{}); err != nil {
		return nil, err
	}
	result, err := send("tools/call", 2, obj{"name": name, "arguments": input})
	if err != nil {
		return nil, err
	}
	if result["isError"] == true {
		return nil, fmt.Errorf("%s rejected by IDE", name)
	}
	data := fields(result["structuredContent"])
	if data == nil {
		content, _ := result["content"].([]any)
		if len(content) > 0 {
			text, _ := fields(content[0])["text"].(string)
			if json.Unmarshal([]byte(text), &data) != nil {
				return nil, errors.New("unexpected IDE device result; verify simulator state")
			}
		}
	}
	if data == nil || data["success"] == false || data["ok"] == false {
		return nil, fmt.Errorf("%s not confirmed; check device list and IDE state", name)
	}
	return data, nil
}
func readDeviceReply(res *http.Response, id int) (obj, error) {
	r := io.LimitReader(res.Body, 2<<20)
	var reply obj
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(r)
		scanner.Buffer(nil, 2<<20)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			reply = nil
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &reply) == nil && reply["id"] == float64(id) {
				break
			}
		}
		if err := scanner.Err(); err != nil {
			return nil, err
		}
	} else if err := json.NewDecoder(r).Decode(&reply); err != nil {
		return nil, err
	}
	result := fields(reply["result"])
	if reply["id"] != float64(id) || reply["error"] != nil || result == nil {
		return nil, errors.New("invalid or rejected IDE MCP response")
	}
	return result, nil
}
