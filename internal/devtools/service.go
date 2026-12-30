package devtools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func Discover(port int) (int, error) {
	if port == 0 {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return 0, errors.New("specify -ide PORT")
		}
		paths, err := filepath.Glob(filepath.Join(base, "微信开发者工具", "User Data", "*", "Default", ".ide"))
		if err != nil {
			return 0, err
		}
		if len(paths) > 1 {
			return 0, errors.New("multiple IDE profiles; specify -ide PORT")
		}
		if len(paths) == 0 {
			return 0, os.ErrNotExist
		}
		b, err := os.ReadFile(paths[0])
		if err != nil {
			return 0, err
		}
		port, err = strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			return 0, err
		}
	}
	if port < 1 || port > 65535 {
		return 0, errors.New("invalid IDE port")
	}
	return port, nil
}

func Get(ctx context.Context, port int, route string) (obj, error) {
	h := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/v2/%s", port, route), nil)
	if err != nil {
		return nil, err
	}
	res, err := h.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var v obj
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v); err != nil {
		return nil, err
	}
	if v == nil || res.StatusCode != 200 || (v["code"] != nil && v["code"] != float64(0)) {
		return nil, fmt.Errorf("IDE HTTP %d: %v", res.StatusCode, v)
	}
	return v, nil
}

func Launch(ctx context.Context, requested int, emit func(any)) error {
	started := false
	for {
		port, err := Discover(requested)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil {
			probe, cancel := context.WithTimeout(ctx, time.Second)
			r, e := Get(probe, port, "islogin")
			cancel()
			if e == nil {
				if _, ok := r["login"].(bool); !ok {
					return errors.New("unexpected IDE login response")
				}
				r["started"] = started
				r["idePort"] = port
				emit(r)
				return nil
			}
		}
		if ctx.Err() != nil {
			return fmt.Errorf("IDE service unavailable; check service port settings: %w", ctx.Err())
		}
		if !started {
			path, err := Executable()
			if err != nil {
				return err
			}
			cmd := exec.Command(path)
			cmd.Dir = filepath.Dir(path)
			if err = cmd.Start(); err != nil {
				return err
			}
			cmd.Process.Release()
			started = true
		}
		select {
		case <-ctx.Done():
			return errors.New("IDE launched but service did not become ready; check service port settings")
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func ProjectRoot(path string, parents bool) (string, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for {
		f, err := os.Stat(filepath.Join(root, "project.config.json"))
		if err == nil && f.Mode().IsRegular() {
			return root, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if !parents || filepath.Dir(root) == root {
			return "", errors.New("project.config.json not found")
		}
		root = filepath.Dir(root)
	}
}

type obj = map[string]any

func fields(v any) obj { m, _ := v.(map[string]any); return m }
