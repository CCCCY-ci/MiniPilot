package automation

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLayoutIssues(t *testing.T) {
	win := layoutBox{W: 100, H: 80}
	parent := layoutBox{X: 10, Y: 10, W: 70, H: 40}
	a := layoutBox{X: 10, Y: 10, W: 30, H: 20}
	b := layoutBox{X: 39, Y: 10, W: 30, H: 20}
	if issues := layoutIssues(win, []layoutBox{parent, a, b}, true); len(issues) != 0 {
		t.Fatal(issues)
	}
	b.X = 38
	c := layoutBox{X: 79, Y: 20, W: 25, H: 10}
	d := layoutBox{W: 30, H: 20, Invisible: true}
	got := layoutIssues(win, []layoutBox{parent, a, b, c, d, {}}, true)
	want := []layoutIssue{{"overlap", 3, 2}, {"outside-viewport", 4, 0}, {"outside-container", 4, 1}, {"not-visible", 5, 0}, {"not-visible", 6, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestLayoutCommands(t *testing.T) {
	for _, a := range [][]string{{"layout"}, {"assert", "layout", "--inside", ".box"}, {"layout", "x", "x"}, {"layout", "--foo"}, {"assert", "layout", " "}, append([]string{"layout"}, strings.Fields(strings.Repeat("a ", 25))...)} {
		if Validate([][]string{a}, true) == nil {
			t.Fatal(a)
		}
	}
	if err := Validate([][]string{{"layout", "#one"}, {"assert", "layout", "--inside", "#one", "@text:标题"}}, true); err != nil {
		t.Fatal(err)
	}
}

func TestLayoutEvidence(t *testing.T) {
	x := &Client{broken: true}
	e := x.Capture(3, "assert", errors.Join(&layoutFailure{"failed", obj{"ok": false}}, errors.New("cleanup")))
	if e.Layout["ok"] != false || x.Capture(4, "assert", nil).Layout != nil {
		t.Fatal(e)
	}
}
