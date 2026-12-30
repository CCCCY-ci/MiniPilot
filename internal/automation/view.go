package automation

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"minipilot/internal/snapshot"
)

type target struct{ Selector, ID, Scope, Role, Label string }
type viewState struct {
	page   string
	refs   map[string]target
	nodes  []snapshot.Node
	prefix string
	seq    int
}

func pageKey(p obj) string { return fmt.Sprintf("%v:%v", p["pageId"], p["path"]) }

// Resolve reusable labels against a fresh tree without changing snapshot refs.
func (x *Client) resolve(p obj, s string) (target, error) {
	role, label, named := strings.Cut(s, ":")
	if !named || !strings.HasPrefix(role, "@") {
		return x.state.resolve(p, s)
	}
	role = role[1:]
	if role == "" || strings.TrimSpace(label) == "" {
		return target{}, errors.New("expected @role:label")
	}
	key, nodes, els, err := x.observe()
	if err != nil {
		return target{}, err
	}
	if key != pageKey(p) {
		return target{}, errors.New("page changed during label lookup")
	}
	i, err := uniqueLabel(nodes, role, label)
	if err != nil || i < 0 {
		return target{Role: role, Label: label}, err
	}
	return target{Role: role, Label: label, ID: fmt.Sprint(els[i].raw["elementId"]), Scope: els[i].parent}, nil
}

func uniqueLabel(nodes []snapshot.Node, role, label string) (int, error) {
	match := -1
	for i, n := range nodes {
		if n.Hidden || n.Role != role || n.Label != label {
			continue
		}
		if match >= 0 {
			return -1, errors.New("multiple matching labels; use a selector or snapshot ref")
		}
		match = i
	}
	return match, nil
}

func (v *viewState) resolve(p obj, s string) (target, error) {
	if !strings.HasPrefix(s, "@") {
		return target{Selector: s}, nil
	}
	if t, ok := v.refs[s]; ok && v.page == pageKey(p) {
		return t, nil
	}
	return target{}, errors.New("stale reference: take a new snapshot")
}

var errTreeChanged = errors.New("inconsistent tree; retry snapshot or specify selector")

func (x *Client) observe() (string, []snapshot.Node, []element, error) {
	// A render can land between getElements and getWXML. Retry only reads.
	for attempt := 0; ; attempt++ {
		key, nodes, els, err := x.observeOnce()
		if err != errTreeChanged || attempt >= 2 || time.Until(x.deadline) < 150*time.Millisecond {
			return key, nodes, els, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (x *Client) observeOnce() (string, []snapshot.Node, []element, error) {
	p, err := x.call("App.getCurrentPage", obj{})
	if err != nil {
		return "", nil, nil, err
	}
	if p["pageId"] == nil {
		return "", nil, nil, errors.New("no current page")
	}
	els, err := x.elements(p["pageId"], nil)
	if err != nil {
		return "", nil, nil, err
	}
	if len(els) == 0 || len(els) > snapshot.MaxNodes {
		return "", nil, nil, errors.New("empty or oversized page; try snapshot SELECTOR")
	}
	nodes := make([]snapshot.Node, 0, len(els))
	// Each outer WXML covers a preorder range. Query only top-level siblings.
	for roots := 0; len(nodes) < len(els); roots++ {
		if roots >= 32 {
			return "", nil, nil, errors.New("too many roots; try snapshot SELECTOR")
		}
		el := els[len(nodes)].raw
		params := obj{"pageId": p["pageId"], "type": "outer"}
		for _, k := range []string{"elementId", "nodeId", "videoId"} {
			if el[k] != nil {
				params[k] = el[k]
			}
		}
		r, err := x.call("Element.getWXML", params)
		if err != nil {
			return "", nil, nil, err
		}
		raw, _ := r["wxml"].(string)
		sub, err := snapshot.Parse(raw)
		if err != nil {
			return "", nil, nil, err
		}
		nodes = append(nodes, sub...)
	}
	if len(nodes) != len(els) {
		return "", nil, nil, errTreeChanged
	}
	for i, n := range nodes {
		el := els[i].raw
		if el["tagName"] != n.Role || el["elementId"] == nil {
			return "", nil, nil, errTreeChanged
		}
	}
	return pageKey(p), nodes, els, nil
}

func (x *Client) snapshot(diff bool) error {
	key, nodes, els, err := x.observe()
	if err != nil {
		return err
	}
	x.emitSnapshot(key, nodes, els, diff)
	return nil
}

func (x *Client) emitSnapshot(key string, nodes []snapshot.Node, els []element, diff bool) {
	ids := make([]string, len(nodes))
	for i, el := range els {
		ids[i] = fmt.Sprint(el.raw["elementId"])
	}
	x.emit(x.state.update(key, nodes, ids, diff, els...))
}

func (v *viewState) update(page string, nodes []snapshot.Node, ids []string, diff bool, els ...element) obj {
	if v.prefix == "" {
		var b [6]byte
		rand.Read(b[:])
		v.prefix = hex.EncodeToString(b[:])
	}
	diff = diff && page == v.page
	counts := map[string]int{}
	for _, n := range nodes {
		if n.Selector != "" {
			counts[n.Selector]++
		}
	}
	project := func(i int, n snapshot.Node) (snapshot.Node, target, bool) {
		scope := ""
		if i < len(els) {
			scope = els[i].parent
		}
		if (n.Selector != "" && counts[n.Selector] == 1) || (n.Selector == "" && (n.Role != "view" || n.Label != "")) {
			t := target{Selector: n.Selector, ID: ids[i]}
			if scope != "" || n.Selector == "" {
				t = target{ID: ids[i], Scope: scope, Role: n.Role, Label: n.Label}
				n.Selector = ""
			}
			return n, t, true
		}
		return n, target{}, false
	}
	// Compare the newly read nodes and live element identities first.
	// Unchanged lists can keep the existing reference map and baseline.
	if diff {
		j := 0
		for i, n := range nodes {
			if n.Hidden {
				continue
			}
			n, t, hasRef := project(i, n)
			if !hasRef && n.Role == "view" && n.Label == "" {
				continue
			}
			if j >= len(v.nodes) {
				j = -1
				break
			}
			if hasRef {
				n.Ref = v.nodes[j].Ref
				if prev, ok := v.refs[n.Ref]; !ok || prev != t {
					j = -1
					break
				}
			}
			if n != v.nodes[j] {
				j = -1
				break
			}
			j++
		}
		if j == len(v.nodes) {
			return obj{"page": page, "changes": []obj{}, "length": j}
		}
	}
	old := map[target]string{}
	if page == v.page {
		old = make(map[target]string, len(v.refs))
		for ref, t := range v.refs {
			old[t] = ref
		}
	}
	refs := make(map[string]target, len(v.refs))
	visible := make([]snapshot.Node, 0, len(nodes))
	for i, n := range nodes {
		if n.Hidden {
			continue
		}
		n, t, hasRef := project(i, n)
		if hasRef {
			n.Ref = old[t]
			if n.Ref == "" {
				v.seq++
				n.Ref = fmt.Sprintf("@e%d-%s", v.seq, v.prefix)
			}
			refs[n.Ref] = t
		}
		if n.Role == "view" && n.Label == "" && n.Ref == "" {
			continue
		}
		visible = append(visible, n)
	}
	out := obj{"page": page, "nodes": visible}
	if diff {
		changes := []obj{}
		for i, n := range visible {
			if i >= len(v.nodes) || n != v.nodes[i] {
				changes = append(changes, obj{"index": i, "node": n})
			}
		}
		out = obj{"page": page, "changes": changes, "length": len(visible)}
	}
	v.nodes = visible
	v.refs = refs
	v.page = page
	return out
}
