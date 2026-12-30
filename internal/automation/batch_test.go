package automation

import "testing"

func TestValidation(t *testing.T) {
	for _, bad := range [][]string{{"open", "."}, {"run", "a"}, {"click"}, {"scroll", "#x", "bad"}, {"console", "--follow"}, {"trace", "other"}, {"navigate", "//example.org"}, {}} {
		if Validate([][]string{{"page"}, bad}, true) == nil {
			t.Fatal(bad)
		}
	}
}
