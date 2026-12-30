package automation

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"minipilot/internal/snapshot"
)

func ValidateAssert(a []string) error {
	if len(a) > 1 {
		switch a[1] {
		case "layout":
			return ValidateLayout(a[2:])
		case "no-errors":
			if len(a) == 2 {
				return nil
			}
		case "page", "exists":
			if len(a) == 3 && strings.TrimSpace(a[2]) != "" {
				return nil
			}
		case "text":
			if len(a) == 4 && strings.TrimSpace(a[2]) != "" {
				return nil
			}
		case "data":
			if len(a) == 4 && json.Valid([]byte(a[3])) {
				for _, key := range strings.Split(a[2], ".") {
					if key == "" {
						return errors.New("invalid data path")
					}
				}
				return nil
			}
		}
	}
	return errors.New("expected assert page PATH | exists TARGET | text TARGET TEXT | data KEY JSON | no-errors")
}

func lookup(v any, path string) (any, bool) {
	for _, k := range strings.Split(path, ".") {
		switch m := v.(type) {
		case map[string]any:
			n, ok := m[k]
			if !ok {
				return nil, false
			}
			v = n
		case []any:
			i, err := strconv.Atoi(k)
			if err != nil || i < 0 || i >= len(m) {
				return nil, false
			}
			v = m[i]
		default:
			return nil, false
		}
	}
	return v, true
}

func (x *Client) check(a []string) error {
	if a[1] == "no-errors" {
		// Require a live connection and drain events preceding this reply.
		if x.inbox != nil {
			if _, err := x.call("App.getCurrentPage", obj{}); err != nil {
				return err
			}
		}
		r, err := x.logs.report("errors", false)
		if err != nil {
			return err
		}
		if r["evicted"].(int) > 0 {
			return errors.New("assert no-errors inconclusive: trace overflow")
		}
		if n := len(r["entries"].([]record)); n != 0 {
			return fmt.Errorf("assert no-errors failed: %d error records", n)
		}
		return nil
	}
	// Poll only observations. Leave the enclosing batch time to return a result.
	until := time.Now().Add(min(3*time.Second, time.Until(x.deadline)-150*time.Millisecond))
	for {
		ok, err := x.matches(a)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		if time.Until(until) < 100*time.Millisecond {
			return fmt.Errorf("assert %s failed: expectation not met", a[1])
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (x *Client) matches(a []string) (bool, error) {
	page, err := x.call("App.getCurrentPage", obj{})
	if err != nil {
		return false, err
	}
	id := page["pageId"]
	if id == nil {
		return false, nil
	}
	switch a[1] {
	case "page":
		path, _ := page["path"].(string)
		return strings.TrimPrefix(path, "/") == strings.TrimPrefix(a[2], "/"), nil
	case "data":
		r, err := x.call("Page.getData", obj{"pageId": id})
		if err != nil {
			return false, err
		}
		v, ok := lookup(r["data"], a[2])
		var expected any
		if err = json.Unmarshal([]byte(a[3]), &expected); err != nil {
			return false, err
		}
		return ok && reflect.DeepEqual(v, expected), nil
	}
	t, err := x.resolve(page, a[2])
	if err != nil {
		return false, err
	}
	el, err := x.find(id, t)
	if err != nil {
		if !x.broken && t.ID == "" && (strings.Contains(err.Error(), "no such element") || err.Error() == "element not found") {
			return false, nil
		}
		return false, err
	}
	if a[1] == "exists" {
		return true, nil
	}
	p := elementParams(id, el)
	p["type"] = "outer"
	r, err := x.call("Element.getWXML", p)
	if err != nil {
		return false, err
	}
	raw, _ := r["wxml"].(string)
	return snapshot.Text(raw, a[3])
}
