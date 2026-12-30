package automation

import (
	"errors"
	"fmt"
	"time"
)

// viewport checks intersection only. Nested clipping and overlays require a screenshot.
func (x *Client) viewport(p obj, reveal bool) error {
	info, err := x.call("App.callWxMethod", obj{"method": "getSystemInfoSync", "args": []any{}})
	if err != nil {
		return err
	}
	win, _ := info["result"].(map[string]any)
	w, _ := win["windowWidth"].(float64)
	h, _ := win["windowHeight"].(float64)
	if w <= 0 || h <= 0 {
		return errors.New("missing viewport size")
	}
	p["names"] = []string{"offsetWidth", "offsetHeight"}
	size, err := x.call("Element.getDOMProperties", p)
	if err != nil {
		return err
	}
	dims, _ := size["properties"].([]any)
	if len(dims) != 2 {
		return errors.New("missing element geometry")
	}
	width, wok := dims[0].(float64)
	height, hok := dims[1].(float64)
	if !wok || !hok {
		return errors.New("invalid element geometry")
	}
	for attempt := 0; attempt < 2; attempt++ {
		delete(p, "names")
		off, err := x.call("Element.getOffset", p)
		if err != nil {
			return err
		}
		left, lok := off["left"].(float64)
		top, tok := off["top"].(float64)
		if !lok || !tok {
			return errors.New("missing element position")
		}
		y := top
		intersects := width > 0 && height > 0 && left < w && left+width > 0 && y < h && y+height > 0
		if !reveal || intersects {
			x.emit(obj{"inViewport": intersects, "x": left, "y": y, "width": width, "height": height})
			return nil
		}
		if attempt == 1 {
			break
		}
		r, err := x.call("Page.getWindowProperties", obj{"pageId": p["pageId"], "names": []string{"document.body.scrollTop", "document.documentElement.scrollTop"}})
		if err != nil {
			return err
		}
		offsets, _ := r["properties"].([]any)
		scroll := -1.0
		for _, v := range offsets {
			if n, ok := v.(float64); ok {
				scroll = max(scroll, n)
			}
		}
		if scroll < 0 {
			return errors.New("missing scroll position")
		}
		_, err = x.call("App.callWxMethod", obj{"method": "pageScrollTo", "args": []obj{{"scrollTop": max(0, top+scroll-h/3), "duration": 0}}})
		if err != nil {
			return err
		}
		time.Sleep(max(0, min(100*time.Millisecond, time.Until(x.deadline))))
	}
	return fmt.Errorf("target outside viewport; check nested scroll-view")
}

var routes = map[string]string{"navigate": "navigateTo", "redirect": "redirectTo", "tab": "switchTab", "relaunch": "reLaunch"}

func (x *Client) navigate(a []string) error {
	method := "navigateBack"
	opts := obj{"delta": 1}
	if a[0] != "back" {
		method = routes[a[0]]
		opts = obj{"url": a[1]}
	}
	x.state = viewState{}
	_, err := x.call("App.callWxMethod", obj{"method": method, "args": []obj{opts}})
	if err != nil {
		return err
	}
	x.emit(obj{"action": a[0], "ok": true})
	return nil
}
