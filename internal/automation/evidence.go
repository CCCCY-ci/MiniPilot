package automation

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// No client-supplied paths cross the daemon boundary.
type Evidence struct {
	Step       int      `json:"step"`
	Action     string   `json:"action"`
	Page       obj      `json:"page,omitempty"`
	Tree       obj      `json:"snapshot,omitempty"`
	Layout     obj      `json:"layout,omitempty"`
	Console    obj      `json:"console,omitempty"`
	Network    obj      `json:"network,omitempty"`
	Missing    []string `json:"unavailable,omitempty"`
	Screenshot string   `json:"screenshot,omitempty"`
	Annotated  string   `json:"annotated,omitempty"`
}

func (x *Client) Capture(i int, cmd string, cause error) *Evidence {
	e := &Evidence{Step: i, Action: cmd}
	var failure *layoutFailure
	if errors.As(cause, &failure) {
		e.Layout = failure.result
	}
	until := time.Now().Add(min(4*time.Second, time.Until(x.deadline)-300*time.Millisecond))
	if !x.broken && time.Now().Before(until) {
		x.Reset(until)
		page, err := x.call("App.getCurrentPage", obj{})
		if err == nil && page["pageId"] != nil {
			e.Page = obj{"pageId": page["pageId"], "path": page["path"], "title": page["title"]}
			if r, err := x.call("App.captureScreenshot", obj{}); err == nil {
				e.Screenshot, _ = r["data"].(string)
			}
			if !x.broken {
				out, oldState := x.out, x.state
				x.out = func(v any) { e.Tree, _ = v.(obj) }
				_ = x.snapshot(false)
				x.out = out
				x.state = oldState
			}
		}
	}
	e.Console, _ = x.logs.report("console", false)
	e.Network, _ = x.logs.report("network", false)
	if e.Page == nil {
		e.Missing = append(e.Missing, "page")
	}
	if e.Screenshot == "" {
		e.Missing = append(e.Missing, "screenshot")
	}
	if e.Tree == nil {
		e.Missing = append(e.Missing, "snapshot")
	}
	if e.Console == nil {
		e.Missing = append(e.Missing, "trace")
	}
	return e
}

func (e *Evidence) Save(dir string) error {
	if dir == "" || e == nil {
		return nil
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	var imgErr error
	if e.Screenshot != "" {
		raw := e.Screenshot
		var b []byte
		b, imgErr = base64.StdEncoding.DecodeString(e.Screenshot)
		e.Screenshot = ""
		if imgErr == nil {
			imgErr = os.WriteFile(filepath.Join(dir, "screenshot.png"), b, 0600)
		}
		if imgErr == nil {
			e.Screenshot = "screenshot.png"
			if e.Layout != nil {
				if err := e.saveOverlay(dir, raw); err != nil {
					e.Missing = append(e.Missing, "annotated")
				}
			}
		} else {
			e.Missing = append(e.Missing, "screenshot")
		}
	}
	b, err := json.MarshalIndent(e, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "failure.json"), b, 0600)
	}
	return errors.Join(imgErr, err)
}

func (e *Evidence) saveOverlay(dir, raw string) error {
	if e.Page["pageId"] == nil || e.Layout["pageId"] != e.Page["pageId"] {
		return errors.New("page changed")
	}
	marked, err := annotatePNG(raw, e.Layout)
	if err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(marked)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "annotated.png"), b, 0600); err != nil {
		return err
	}
	e.Annotated = "annotated.png"
	return nil
}

func CheckDestination(dir string) error {
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		return fmt.Errorf("provide a new evidence directory: %s", dir)
	}
	info, err := os.Stat(filepath.Dir(dir))
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("evidence parent must be a directory")
	}
	return nil
}
