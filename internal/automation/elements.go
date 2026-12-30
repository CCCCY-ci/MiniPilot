package automation

import (
	"errors"
	"fmt"
	"strings"

	"minipilot/internal/snapshot"
)

type element struct {
	raw    obj
	parent string
}

func elementParams(pageID any, e obj) obj {
	p := obj{"pageId": pageID}
	for _, k := range []string{"elementId", "nodeId", "videoId"} {
		if e[k] != nil {
			p[k] = e[k]
		}
	}
	return p
}

func (x *Client) elements(pageID any, only *target) ([]element, error) {
	var all []element
	components := 0
	var walk func(obj, string, int) error
	walk = func(parent obj, scope string, depth int) error {
		method := "Page.getElements"
		if parent != nil {
			method = "Element.getElements"
			components++
		}
		if depth > 12 || components > 64 {
			return errors.New("component query budget exceeded")
		}
		p := elementParams(pageID, parent)
		p["selector"] = "*"
		list, err := x.call(method, p)
		if err != nil {
			return err
		}
		els, ok := list["elements"].([]any)
		if !ok {
			return errors.New("invalid element list")
		}
		for _, item := range els {
			e, ok := item.(map[string]any)
			// The runtime enumerates control-flow placeholders that outer WXML omits.
			switch e["tagName"] {
			case "wx:if", "wx:for", "virtual":
				continue
			}
			if !ok || e["elementId"] == nil || len(all) >= snapshot.MaxNodes {
				return errors.New("invalid or oversized element list")
			}
			all = append(all, element{e, scope})
			if e["tagName"] == "component" {
				next := scope + "/" + fmt.Sprint(e["elementId"])
				if only != nil && only.Scope != next && !strings.HasPrefix(only.Scope, next+"/") {
					continue
				}
				if err := walk(e, next, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err := walk(nil, "", 0)
	return all, err
}

// Never substitute another element at the same list position.
func (x *Client) find(pageID any, t target) (obj, error) {
	if t.Role != "" && t.ID == "" {
		return nil, errors.New("element not found")
	}
	if t.Selector != "" {
		e, err := x.call("Page.getElement", obj{"pageId": pageID, "selector": t.Selector})
		if err != nil {
			return nil, err
		}
		if e["elementId"] == nil {
			return nil, errors.New("element not found")
		}
		if t.ID == "" || t.ID == fmt.Sprint(e["elementId"]) {
			return e, nil
		}
	} else {
		all, err := x.elements(pageID, &t)
		if err != nil {
			return nil, err
		}
		for _, el := range all {
			e := el.raw
			if el.parent != t.Scope || fmt.Sprint(e["elementId"]) != t.ID || e["tagName"] != t.Role {
				continue
			}
			p := elementParams(pageID, e)
			p["type"] = "outer"
			r, err := x.call("Element.getWXML", p)
			if err != nil {
				return nil, err
			}
			raw, _ := r["wxml"].(string)
			nodes, err := snapshot.Parse(raw)
			if err != nil {
				return nil, err
			}
			n := nodes[0]
			if n.Role == t.Role && n.Label == t.Label && !n.Hidden {
				return e, nil
			}
			break
		}
	}
	return nil, errors.New("stale reference: element changed; take a new snapshot")
}
