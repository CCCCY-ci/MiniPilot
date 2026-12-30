package automation

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

func (x *Client) run(a []string) error {
	cmd := a[0]
	switch cmd {
	case "layout":
		return x.layout(a[1:], false, "")
	case "annotate":
		return x.layout(a[2:], false, a[1])
	case "capture":
		return x.layout(a[3:], false, a[2], a[1])
	case "storage":
		return x.storage(a)
	case "tap":
		return x.tapAt(a)
	case "mock":
		if a[1] == "http" {
			return x.fixture.Apply(a, x.emit)
		}
		if err := x.networkMock(a[2]); err != nil {
			return err
		}
		x.emit(obj{"mock": "getNetworkType", "type": a[2]})
		return nil
	}
	if cmd == "assert" {
		if a[1] == "layout" {
			return x.layout(a[2:], true, "")
		}
		if err := x.check(a); err != nil {
			return err
		}
		x.emit(obj{"assert": a[1], "ok": true})
		return nil
	}
	if cmd == "snapshot" && len(a) > 1 && a[1] == "--stable" {
		return x.waitStable(true, len(a) == 3)
	}
	if cmd == "snapshot" && (len(a) == 1 || a[1] == "--diff") {
		return x.snapshot(len(a) == 2)
	}
	if cmd == "pages" {
		r, err := x.call("App.getPageStack", obj{})
		if err != nil {
			return err
		}
		if _, ok := r["pageStack"].([]any); !ok {
			return errors.New("missing page stack")
		}
		x.emit(r)
		return nil
	}
	if cmd == "system" {
		r, err := x.call("App.callWxMethod", obj{"method": "getSystemInfoSync", "args": []any{}})
		if err != nil {
			return err
		}
		info := fields(r["result"])
		if info == nil {
			return errors.New("missing system info")
		}
		out := obj{}
		for _, key := range []string{"platform", "model", "system", "SDKVersion", "screenWidth", "screenHeight", "windowWidth", "windowHeight", "pixelRatio", "safeArea", "theme"} {
			if info[key] != nil {
				out[key] = info[key]
			}
		}
		x.emit(out)
		return nil
	}
	if routes[cmd] != "" || cmd == "back" {
		return x.navigate(a)
	}
	if cmd == "wait" {
		return x.wait(a)
	}
	if cmd == "trace" || cmd == "errors" || cmd == "network" || cmd == "console" && len(a) == 1 {
		return x.diagnose(a)
	}
	if cmd == "console" {
		x.events = true
		if _, err := x.call("App.enableLog", obj{}); err != nil {
			return err
		}
		for {
			if _, err := x.read(); err != nil {
				if !time.Now().Before(x.deadline) {
					return nil
				}
				return err
			}
		}
	}
	if cmd == "screenshot" {
		r, err := x.call("App.captureScreenshot", obj{})
		if err != nil {
			return err
		}
		s, _ := r["data"].(string)
		if s == "" {
			return errors.New("empty screenshot")
		}
		if x.remote {
			x.emit(ImageResult{s})
			return nil
		}
		return SaveImage(a[1], s, x.emit)
	}
	page, err := x.call("App.getCurrentPage", obj{})
	if err != nil {
		return err
	}
	if page["pageId"] == nil {
		return errors.New("no current page")
	}
	if cmd == "page" {
		x.emit(page)
		return nil
	}
	p := obj{"pageId": page["pageId"]}
	if cmd == "data" {
		r, err := x.call("Page.getData", p)
		if err == nil {
			x.emit(r)
		}
		return err
	}
	target, err := x.resolve(page, a[1])
	if err != nil {
		return err
	}
	e, err := x.find(page["pageId"], target)
	if err != nil {
		return err
	}
	p = elementParams(page["pageId"], e)
	method := "Element.tap"
	switch cmd {
	case "style", "attr", "value":
		return x.inspect(a, p)
	case "longpress", "swipe", "drag":
		return x.gesture(a, p)
	case "viewport", "reveal":
		return x.viewport(p, cmd == "reveal")
	case "snapshot":
		method = "Element.getWXML"
		p["type"] = "outer"
	case "fill":
		tag := e["tagName"]
		if tag != "input" && tag != "textarea" {
			return fmt.Errorf("cannot fill %v", tag)
		}
		method = "Element.callFunction"
		p["functionName"] = tag.(string) + ".input"
		p["args"] = []string{a[2]}
	case "scroll":
		if e["tagName"] != "scroll-view" {
			return errors.New("expected scroll-view")
		}
		y, err := strconv.Atoi(a[2])
		if err != nil {
			return err
		}
		method = "Element.callFunction"
		p["functionName"] = "scroll-view.scrollTo"
		p["args"] = []int{0, y}
	}
	r, err := x.call(method, p)
	if err != nil {
		return err
	}
	if cmd == "snapshot" {
		x.emit(r)
	} else {
		x.emit(obj{"ok": true, "action": cmd})
	}
	return nil
}

type ImageResult struct{ Data string }

func SaveImage(path, s string, emit func(any)) error {
	n, err := writeImage(path, s)
	if err == nil {
		emit(obj{"file": path, "bytes": n})
	}
	return err
}

type CaptureResult struct {
	Raw    string
	Layout obj
}

func SaveCapture(rawPath, markedPath string, capture CaptureResult, emit func(any)) error {
	marked, err := annotatePNG(capture.Raw, capture.Layout)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(markedPath); !os.IsNotExist(err) {
		return errors.New("use a new annotation path")
	}
	n, err := writeImage(rawPath, capture.Raw)
	if err != nil {
		return err
	}
	m, err := writeImage(markedPath, marked)
	if err != nil {
		return fmt.Errorf("original saved, writing annotation: %w", err)
	}
	emit(obj{"file": rawPath, "bytes": n, "annotated": markedPath, "annotatedBytes": m})
	return nil
}

func writeImage(path, s string) (int, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	_, err = f.Write(b)
	ce := f.Close()
	if err != nil {
		return 0, err
	}
	if ce != nil {
		return 0, ce
	}
	return len(b), nil
}
