package automation

import (
	"testing"

	"minipilot/internal/snapshot"
)

func TestAcceptance(t *testing.T) {
	for _, s := range [][]string{{"assert"}, {"assert", "data", "count", "undefined"}, {"assert", "text", "#btn"}, {"assert", "no-errors", "x"}} {
		if Validate([][]string{{"click", "#add"}, s}, true) == nil {
			t.Fatal(s)
		}
	}
	x := &Client{}
	if x.check([]string{"assert", "no-errors"}) == nil {
		t.Fatal("inactive trace passed")
	}
	x.logs.reset(true)
	for i := 0; i <= capacity; i++ {
		x.logs.capture(cdp("Runtime", "consoleAPICalled", map[string]any{"type": "log"}))
	}
	if x.check([]string{"assert", "no-errors"}) == nil {
		t.Fatal("overflow passed")
	}
	data := map[string]any{"rows": []any{map[string]any{"value": nil}}}
	if _, ok := lookup(data, "rows.0.value"); !ok {
		t.Fatal("null was treated as missing")
	}
	if _, ok := lookup(data, "rows.1.value"); ok {
		t.Fatal("missing key")
	}
	if ok, err := snapshot.Text("<view> A <text>B &amp; C</text></view>", "A B & C"); err != nil || !ok {
		t.Fatal(ok, err)
	}
}
