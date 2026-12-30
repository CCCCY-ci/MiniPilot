package report

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportFailure(t *testing.T) {
	steps := [][]string{{"fill", "#name", "PRIVATE"}, {"assert", "text", "#x", "SECRET"}, {"click", "#add"}}
	for _, ext := range []string{".json", ".md"} {
		path := filepath.Join(t.TempDir(), "result"+ext)
		r, err := Begin(path, steps)
		if err != nil {
			t.Fatal(err)
		}
		r.Passed(steps[0])
		if err = r.Finish(errors.New("PRIVATE")); err != nil {
			t.Fatal(err)
		}
		if _, err = Begin(path, steps); err == nil {
			t.Fatal("overwrote report")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if strings.Contains(s, "PRIVATE") || strings.Contains(s, "SECRET") || !strings.Contains(s, "skipped") || !strings.Contains(s, "failed") || !strings.Contains(s, "passed") {
			t.Fatal(s)
		}
	}
}
