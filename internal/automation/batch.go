package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"minipilot/internal/report"
)

func ReadBatch(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 1<<20 {
		return nil, errors.New("batch exceeds 1 MiB")
	}
	return DecodeSteps(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
}

func DecodeSteps(b []byte) ([][]string, error) {
	if !utf8.Valid(b) {
		return nil, errors.New("batch must be UTF-8")
	}
	var raw [][]*string
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("expected command arrays")
	}
	steps := make([][]string, len(raw))
	for i, row := range raw {
		if row == nil {
			return nil, fmt.Errorf("step %d: expected command array", i+1)
		}
		steps[i] = make([]string, len(row))
		for j, v := range row {
			if v == nil {
				return nil, fmt.Errorf("step %d argument %d: expected string", i+1, j+1)
			}
			steps[i][j] = *v
		}
	}
	return steps, nil
}

func Validate(steps [][]string, batch bool) error {
	if len(steps) == 0 || len(steps) > 1000 {
		return errors.New("expected 1..1000 steps")
	}
	sizes := map[string]int{"viewport": 2, "reveal": 2, "navigate": 2, "back": 1, "page": 1, "data": 1, "snapshot": 2, "click": 2, "fill": 3, "scroll": 3, "screenshot": 2, "wait": 2}
	for cmd, n := range interactionSizes {
		sizes[cmd] = n
	}
	for cmd := range routes {
		sizes[cmd] = 2
	}
	sizes["pages"] = 1
	sizes["system"] = 1
	sizes["trace"] = 2
	sizes["console"] = 1
	sizes["network"] = 1
	sizes["errors"] = 1
	for i, s := range steps {
		if len(s) == 3 && s[0] == "snapshot" && s[1] == "--stable" && s[2] == "--diff" {
			continue
		}
		if len(s) > 0 && s[0] == "capture" {
			if len(s) < 4 || !strings.HasSuffix(strings.ToLower(s[1]), ".png") || !strings.HasSuffix(strings.ToLower(s[2]), ".png") || strings.EqualFold(filepath.Clean(s[1]), filepath.Clean(s[2])) {
				return fmt.Errorf("step %d: capture RAW.png MARKED.png TARGET... requires distinct PNG files", i+1)
			}
			if err := ValidateLayout(s[3:]); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			continue
		}
		if len(s) > 0 && s[0] == "annotate" {
			if len(s) < 3 || !strings.HasSuffix(strings.ToLower(s[1]), ".png") {
				return fmt.Errorf("step %d: annotate FILE.png TARGET...", i+1)
			}
			if err := ValidateLayout(s[2:]); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			continue
		}
		if len(s) > 0 && s[0] == "layout" {
			if err := ValidateLayout(s[1:]); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			continue
		}
		if len(s) > 0 && s[0] == "wait" {
			if err := validateWait(s); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			continue
		}
		if len(s) > 0 && (s[0] == "storage" || s[0] == "mock") {
			if err := validateEnvironment(s, batch); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			continue
		}
		if len(s) > 0 && interactionSizes[s[0]] != 0 {
			if err := validateInteraction(s); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
		}
		if len(s) > 0 && s[0] == "assert" {
			if err := ValidateAssert(s); err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			continue
		}
		if len(s) == 0 || !(sizes[s[0]] == len(s) || len(s) == 2 && (s[0] == "network" && s[1] == "--failed" || !batch && s[0] == "console" && s[1] == "--follow") || s[0] == "snapshot" && len(s) == 1) {
			return fmt.Errorf("invalid step %d", i+1)
		}
		if s[0] == "trace" && s[1] != "start" && s[1] != "clear" && s[1] != "stop" {
			return errors.New("expected trace start, clear or stop")
		}
		if s[0] == "tab" && strings.ContainsAny(s[1], "?#") {
			return errors.New("tab requires a path without query or fragment")
		}
		if routes[s[0]] != "" && (!strings.HasPrefix(s[1], "/") || strings.HasPrefix(s[1], "//")) {
			return errors.New("expected /page/path")
		}
		if s[0] == "scroll" {
			if _, err := strconv.Atoi(s[2]); err != nil {
				return err
			}
		}
		if len(s) > 1 && strings.TrimSpace(s[1]) == "" {
			return errors.New("empty target")
		}
	}
	return nil
}

func (x *Client) Execute(steps [][]string, batch bool, rep *report.Run, dir string, send func(any)) (result error) {
	x.out = send
	defer func() { x.out = nil }()
	defer func() { result = errors.Join(result, x.CleanupMock()) }()
	for i, s := range steps {
		if err := x.run(s); err != nil {
			if batch {
				if dir != "" {
					err = errors.Join(err, x.Capture(i+1, s[0], err).Save(dir))
				}
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			return err
		}
		rep.Passed(s)
	}
	return nil
}
