package automation

import (
	"testing"

	"minipilot/internal/snapshot"
)

func TestRefs(t *testing.T) {
	var v viewState
	p := obj{"pageId": 2, "path": "a"}
	update := func(id, label string) obj {
		return v.update(pageKey(p), []snapshot.Node{{Selector: "#btn", Role: "button", Label: label}}, []string{id}, true)
	}
	update("1", "one")
	ref := v.nodes[0].Ref
	if ref == "" || len(update("1", "one")["changes"].([]obj)) != 0 {
		t.Fatal("expected stable ref")
	}
	if len(update("1", "two")["changes"].([]obj)) != 1 || v.nodes[0].Ref != ref {
		t.Fatal("wrong diff")
	}
	if _, err := v.resolve(obj{"pageId": 3}, ref); err == nil {
		t.Fatal("accepted old page")
	}
	update("2", "two")
	if _, err := v.resolve(p, ref); err == nil {
		t.Fatal("accepted replaced element")
	}
	v.update(pageKey(p), []snapshot.Node{{Selector: "#x", Role: "button"}, {Selector: "#x", Role: "button"}}, []string{"3", "4"}, false)
	if len(v.refs) != 0 {
		t.Fatal("ambiguous selector")
	}
}
