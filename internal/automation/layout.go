package automation

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"minipilot/internal/snapshot"
)

// Coordinates use the simulator's CSS pixels, not screenshot pixels.
type layoutBox struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	W         float64 `json:"width"`
	H         float64 `json:"height"`
	Invisible bool    `json:"invisible,omitempty"`
}
type layoutIssue struct {
	Kind   string `json:"kind"`
	Target int    `json:"target"`
	Other  int    `json:"other,omitempty"`
}

type layoutFailure struct {
	msg    string
	result obj
}

func (f *layoutFailure) Error() string { return f.msg }

func ValidateLayout(args []string) error {
	if len(args) > 0 && args[0] == "--inside" {
		if len(args) < 3 {
			return errors.New("layout --inside requires a container and a child")
		}
		args = args[1:]
	}
	if len(args) < 1 || len(args) > 24 {
		return errors.New("layout expects 1..24 targets")
	}
	seen := map[string]bool{}
	for _, a := range args {
		if strings.TrimSpace(a) == "" || strings.HasPrefix(a, "--") || seen[a] {
			return errors.New("invalid or repeated layout target")
		}
		seen[a] = true
	}
	return nil
}

func layoutIssues(window layoutBox, boxes []layoutBox, inside bool) []layoutIssue {
	const eps = 1.0
	issues := []layoutIssue{}
	outside := func(b, p layoutBox) bool {
		return b.X < p.X-eps || b.Y < p.Y-eps || b.X+b.W > p.X+p.W+eps || b.Y+b.H > p.Y+p.H+eps
	}
	for i, b := range boxes {
		if b.W <= 0 || b.H <= 0 || b.Invisible {
			issues = append(issues, layoutIssue{"not-visible", i + 1, 0})
			continue
		}
		if outside(b, window) {
			issues = append(issues, layoutIssue{"outside-viewport", i + 1, 0})
		}
		if inside && i > 0 && outside(b, boxes[0]) {
			issues = append(issues, layoutIssue{"outside-container", i + 1, 1})
		}
		for j, p := range boxes[:i] {
			if inside && j == 0 || p.Invisible {
				continue
			}
			if min(p.X+p.W, b.X+b.W)-max(p.X, b.X) > eps && min(p.Y+p.H, b.Y+b.H)-max(p.Y, b.Y) > eps {
				issues = append(issues, layoutIssue{"overlap", i + 1, j + 1})
			}
		}
	}
	return issues
}

func (x *Client) measureBox(id any, e obj) (layoutBox, error) {
	var b layoutBox
	p := elementParams(id, e)
	pos, err := x.call("Element.getOffset", p)
	if err != nil {
		return b, err
	}
	p["names"] = []string{"offsetWidth", "offsetHeight"}
	size, err := x.call("Element.getDOMProperties", p)
	if err != nil {
		return b, err
	}
	dims, _ := size["properties"].([]any)
	if len(dims) != 2 {
		return b, errors.New("missing layout dimensions")
	}
	coords := []*float64{&b.X, &b.Y, &b.W, &b.H}
	for i, v := range []any{pos["left"], pos["top"], dims[0], dims[1]} {
		n, ok := v.(float64)
		if !ok {
			return b, errors.New("invalid layout geometry")
		}
		*coords[i] = n
	}
	p["names"] = []string{"display", "visibility", "opacity"}
	styles, err := x.call("Element.getStyles", p)
	if err != nil {
		return b, err
	}
	props, _ := styles["styles"].([]any)
	if len(props) != 3 || props[0] == nil || props[1] == nil {
		return b, errors.New("missing visibility styles")
	}
	alpha, err := strconv.ParseFloat(fmt.Sprint(props[2]), 64)
	if err != nil {
		return b, errors.New("missing opacity")
	}
	b.Invisible = props[0] == "none" || props[1] == "hidden" || props[1] == "collapse" || alpha == 0
	return b, nil
}

func (x *Client) layout(args []string, strict bool, output string, original ...string) error {
	inside := args[0] == "--inside"
	if inside {
		args = args[1:]
	}
	page, err := x.call("App.getCurrentPage", obj{})
	if err != nil {
		return err
	}
	id := page["pageId"]
	if id == nil {
		return errors.New("no current page")
	}
	response, err := x.call("App.callWxMethod", obj{"method": "getSystemInfoSync", "args": []any{}})
	if err != nil {
		return err
	}
	info := fields(response["result"])
	w, _ := info["windowWidth"].(float64)
	h, _ := info["windowHeight"].(float64)
	if w <= 0 || h <= 0 {
		return errors.New("missing viewport dimensions")
	}
	window := layoutBox{W: w, H: h}
	// Share one read-only tree among all named targets. Never replace snapshot refs.
	var nodes []snapshot.Node
	var els []element
	resolve := func(s string) (obj, error) {
		if !strings.HasPrefix(s, "@") {
			r, err := x.call("Page.getElements", obj{"pageId": id, "selector": s})
			if err != nil {
				return nil, err
			}
			list, _ := r["elements"].([]any)
			if len(list) != 1 {
				return nil, fmt.Errorf("expected one element, got %d", len(list))
			}
			return fields(list[0]), nil
		}
		role, label, named := strings.Cut(s[1:], ":")
		if !named {
			t, err := x.state.resolve(page, s)
			if err != nil {
				return nil, err
			}
			return x.find(id, t)
		}
		if role == "" || strings.TrimSpace(label) == "" {
			return nil, errors.New("expected @role:label")
		}
		if nodes == nil {
			var key string
			key, nodes, els, err = x.observe()
			if err != nil {
				return nil, err
			}
			if key != pageKey(page) {
				return nil, errors.New("page changed during layout")
			}
		}
		i, err := uniqueLabel(nodes, role, label)
		if err != nil {
			return nil, err
		}
		if i < 0 {
			return nil, errors.New("element not found")
		}
		return els[i].raw, nil
	}
	boxes := make([]layoutBox, len(args))
	ids := map[string]bool{}
	for i, s := range args {
		e, err := resolve(s)
		if err != nil {
			return fmt.Errorf("layout target %d: %w", i+1, err)
		}
		key := fmt.Sprint(e["elementId"])
		if e["elementId"] == nil || ids[key] {
			return fmt.Errorf("layout target %d missing or duplicated", i+1)
		}
		ids[key] = true
		boxes[i], err = x.measureBox(id, e)
		if err != nil {
			return fmt.Errorf("layout target %d: %w", i+1, err)
		}
	}
	last, err := x.call("App.getCurrentPage", obj{})
	if err != nil {
		return err
	}
	if pageKey(last) != pageKey(page) {
		return errors.New("page changed during layout")
	}
	issues := layoutIssues(window, boxes, inside)
	out := obj{"viewport": window, "boxes": boxes, "issues": issues, "ok": len(issues) == 0, "pageId": id}
	if frame, ok := screenFrame(info, window); ok {
		out["frame"] = frame
	}
	if output != "" {
		r, err := x.call("App.captureScreenshot", obj{})
		if err != nil {
			return err
		}
		raw, _ := r["data"].(string)
		check, err := x.call("App.getCurrentPage", obj{})
		if err != nil {
			return err
		}
		if pageKey(check) != pageKey(page) {
			return errors.New("page changed during screenshot")
		}
		if len(original) > 0 {
			result := CaptureResult{Raw: raw, Layout: out}
			if x.remote {
				x.emit(result)
				return nil
			}
			return SaveCapture(original[0], output, result, x.emit)
		}
		marked, err := annotatePNG(raw, out)
		if err != nil {
			return err
		}
		if x.remote {
			x.emit(ImageResult{marked})
			return nil
		}
		return SaveImage(output, marked, x.emit)
	}
	if strict && len(issues) > 0 {
		issue := issues[0]
		detail := ""
		if issue.Other != 0 {
			detail = fmt.Sprintf(" with target %d", issue.Other)
		}
		return &layoutFailure{fmt.Sprintf("assert layout failed: target %d %s%s (%d issues)", issue.Target, issue.Kind, detail, len(issues)), out}
	}
	if strict {
		out["assert"] = "layout"
	}
	x.emit(out)
	return nil
}
