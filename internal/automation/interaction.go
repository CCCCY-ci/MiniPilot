package automation

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
)

var interactionSizes = map[string]int{"tap": 3, "longpress": 2, "swipe": 3, "drag": 7, "style": 3, "value": 2, "attr": 3}

func validateInteraction(a []string) error {
	if len(a) != interactionSizes[a[0]] {
		return fmt.Errorf("wrong arguments for %s", a[0])
	}
	switch a[0] {
	case "tap", "drag":
		start, end := 1, 3
		if a[0] == "drag" {
			start, end = 2, 6
			ms, err := strconv.Atoi(a[6])
			if err != nil || ms < 100 || ms > 3000 {
				return errors.New("drag duration must be 100..3000 ms")
			}
		}
		for _, s := range a[start:end] {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 || n > 100000 {
				return errors.New("expected nonnegative integer CSS coordinates")
			}
		}
	case "swipe":
		switch a[2] {
		case "left", "right", "up", "down":
		default:
			return errors.New("expected left, right, up or down")
		}
	case "style", "attr":
		if a[2] == "" {
			return errors.New("empty property name")
		}
	}
	return nil
}

func (x *Client) inspect(a []string, p obj) error {
	key, method, field := "value", "getProperties", "properties"
	if a[0] == "style" {
		key, method, field = a[2], "getStyles", "styles"
	}
	if a[0] == "attr" {
		key, method, field = a[2], "getAttributes", "attributes"
	}
	p["names"] = []string{key}
	r, err := x.call("Element."+method, p)
	if err != nil {
		return err
	}
	values, _ := r[field].([]any)
	if len(values) != 1 {
		return errors.New("unexpected property response")
	}
	x.emit(obj{"name": key, "value": values[0]})
	return nil
}

func (x *Client) bounds() (float64, float64, error) {
	r, err := x.call("App.callWxMethod", obj{"method": "getSystemInfoSync", "args": []any{}})
	if err != nil {
		return 0, 0, err
	}
	win := fields(r["result"])
	w, _ := win["windowWidth"].(float64)
	h, _ := win["windowHeight"].(float64)
	if w <= 0 || h <= 0 {
		return 0, 0, errors.New("missing viewport dimensions")
	}
	return w, h, nil
}

func (x *Client) tapAt(a []string) error {
	px, _ := strconv.Atoi(a[1])
	py, _ := strconv.Atoi(a[2])
	w, h, err := x.bounds()
	if err != nil {
		return err
	}
	if float64(px) >= w || float64(py) >= h {
		return errors.New("point outside viewport")
	}
	if _, err = x.call("App.CDPEnable", obj{}); err != nil {
		return err
	}
	send := func(domain, method string, params obj) (obj, error) {
		return x.call("App.CDPCommand", obj{"domain": domain, "method": method, "params": params})
	}
	if _, err = send("DOM", "enable", obj{}); err != nil {
		return err
	}
	hit, err := send("DOM", "getNodeForLocation", obj{"x": px, "y": py})
	if err != nil {
		return err
	}
	node, ok := hit["nodeId"].(float64)
	if !ok || node <= 0 {
		return errors.New("no DOM node at this point")
	}
	if _, err = send("MDPElement", "enable", obj{}); err != nil {
		return err
	}
	if _, err = send("MDPElement", "tap", obj{"nodeId": node}); err != nil {
		return err
	}
	x.emit(obj{"ok": true, "action": "tap", "x": px, "y": py})
	return nil
}

type point struct{ x, y float64 }

func (x *Client) gesture(a []string, p obj) (err error) {
	w, h, err := x.bounds()
	if err != nil {
		return err
	}
	var start, end point
	duration := 550 * time.Millisecond
	if a[0] == "drag" {
		v := [5]int{}
		for i := range v {
			v[i], _ = strconv.Atoi(a[i+2])
		}
		start = point{float64(v[0]), float64(v[1])}
		end = point{float64(v[2]), float64(v[3])}
		duration = time.Duration(v[4]) * time.Millisecond
	} else {
		off, err := x.call("Element.getOffset", p)
		if err != nil {
			return err
		}
		p["names"] = []string{"offsetWidth", "offsetHeight"}
		size, err := x.call("Element.getDOMProperties", p)
		delete(p, "names")
		if err != nil {
			return err
		}
		dims, _ := size["properties"].([]any)
		if len(dims) != 2 {
			return errors.New("missing dimensions")
		}
		left, lok := off["left"].(float64)
		top, tok := off["top"].(float64)
		width, _ := dims[0].(float64)
		height, _ := dims[1].(float64)
		right, bottom := min(w, left+width), min(h, top+height)
		left, top = max(0, left), max(0, top)
		if !lok || !tok || right <= left || bottom <= top {
			return errors.New("target outside viewport")
		}
		start = point{(left + right) / 2, (top + bottom) / 2}
		end = start
		if a[0] == "swipe" {
			duration = 220 * time.Millisecond
			dx, dy := (right-left)*.35, (bottom-top)*.35
			switch a[2] {
			case "left":
				start.x += dx
				end.x -= dx
			case "right":
				start.x -= dx
				end.x += dx
			case "up":
				start.y += dy
				end.y -= dy
			case "down":
				start.y -= dy
				end.y += dy
			}
		}
	}
	for _, v := range []point{start, end} {
		if v.x < 0 || v.x >= w || v.y < 0 || v.y >= h {
			return errors.New("gesture outside viewport")
		}
	}
	if time.Until(x.deadline) < duration+300*time.Millisecond {
		return errors.New("insufficient time for gesture")
	}
	touch := func(phase string, pos point) error {
		t := obj{"identifier": 1, "clientX": pos.x, "clientY": pos.y, "pageX": pos.x, "pageY": pos.y}
		p["touches"] = []obj{t}
		if phase == "end" {
			p["touches"] = []obj{}
		}
		p["changedTouches"] = []obj{t}
		_, e := x.call("Element.touch"+phase, p)
		return e
	}
	if err = touch("start", start); err != nil {
		return err
	}
	pos := start
	defer func() {
		if x.broken {
			return
		}
		err = errors.Join(err, touch("end", pos))
		if err == nil {
			x.emit(obj{"action": a[0], "ok": true})
		}
	}()
	if a[0] == "longpress" {
		time.Sleep(duration)
		return nil
	}
	count := min(30, int(duration/(25*time.Millisecond)))
	t0 := time.Now()
	for i := 1; i <= count; {
		if time.Until(x.deadline) < 150*time.Millisecond {
			return errors.New("gesture interrupted by deadline")
		}
		time.Sleep(time.Until(t0.Add(duration * time.Duration(i) / time.Duration(count))))
		f := float64(i) / float64(count)
		pos = point{math.Round(start.x + (end.x-start.x)*f), math.Round(start.y + (end.y-start.y)*f)}
		if err = touch("move", pos); err != nil {
			return err
		}
		i = max(i+1, min(count, int(time.Since(t0)*time.Duration(count)/duration)))
	}
	return nil
}
