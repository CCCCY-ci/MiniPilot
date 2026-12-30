package automation

import "testing"

func TestNavigationValidation(t *testing.T) {
	for _, s := range [][]string{{"tab", "/tab?id=3"}, {"redirect", "https://host"}, {"relaunch", "//host"}, {"pages", "more"}} {
		if Validate([][]string{s}, true) == nil {
			t.Fatal(s)
		}
	}
	if err := Validate([][]string{{"system"}, {"pages"}, {"tab", "/home"}, {"redirect", "/path?id=42"}, {"relaunch", "/home"}}, true); err != nil {
		t.Fatal(err)
	}
}
