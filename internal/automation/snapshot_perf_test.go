package automation

import (
	"reflect"
	"strconv"
	"testing"

	"minipilot/internal/snapshot"
)

func TestDiffMatchesFullRebuild(t *testing.T) {
	nodes := []snapshot.Node{{Role: "view"}, {Role: "button", Selector: "#ok", Label: "确认"}, {Role: "button", Label: "同名"}, {Role: "button", Label: "同名"}, {Role: "text", Hidden: true}}
	ids := []string{"1", "2", "3", "4", "5"}
	els := make([]element, len(nodes))
	var v viewState
	v.update("p", nodes, ids, false, els...)
	compare := func() {
		t.Helper()
		before := v
		got := v.update("p", nodes, ids, true, els...)
		expected := before
		expected.update("p", nodes, ids, false, els...)
		if !reflect.DeepEqual(v, expected) {
			t.Fatal("fast path disagrees with full rebuild", got)
		}
		if len(got["changes"].([]obj)) == 0 && !reflect.DeepEqual(before.nodes, v.nodes) {
			t.Fatal("missed update")
		}
	}
	compare()
	ids[2], ids[3] = ids[3], ids[2]
	compare()
	els[1].parent = "/component-2"
	compare()
	nodes[4].Selector = "#ok"
	compare()
	nodes[4].Hidden = false
	compare()
	nodes[3].Disabled = true
	compare()
	compare()
}

func TestStableSnapshotValidation(t *testing.T) {
	if Validate([][]string{{"snapshot", "--stable"}, {"snapshot", "--stable", "--diff"}}, true) != nil {
		t.Fatal("stable snapshot rejected")
	}
	if Validate([][]string{{"snapshot", "--stable", "--bogus"}}, true) == nil {
		t.Fatal("invalid option accepted")
	}
}

func BenchmarkUnchangedList(b *testing.B) {
	nodes := make([]snapshot.Node, 2000)
	ids := make([]string, len(nodes))
	for i := range nodes {
		ids[i] = strconv.Itoa(i)
		nodes[i] = snapshot.Node{Role: "button", Label: "Item " + ids[i]}
	}
	var v viewState
	v.update("p", nodes, ids, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.update("p", nodes, ids, true)
	}
}
