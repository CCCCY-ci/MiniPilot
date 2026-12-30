package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"minipilot/internal/automation"
)

func TestOutputPlan(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	steps := [][]string{{"click", "#submit"}, {"capture", a, b, "#title"}}
	if err := checkOutputs(steps, "", ""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{a, b, filepath.Join(dir, "missing", "c.png")} {
		if checkOutputs(append(steps, []string{"annotate", path, "#title"}), "", "") == nil {
			t.Fatal(path)
		}
	}
	if runtime.GOOS == "windows" && checkOutputs(steps, "", filepath.Join(dir, "A.png")) == nil {
		t.Fatal("case alias")
	}
	if checkOutputs(steps, a, "") == nil || checkOutputs(nil, b, b) == nil {
		t.Fatal("shared destination")
	}
	if err := os.WriteFile(b, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if checkOutputs(steps, "", "") == nil {
		t.Fatal("existing file")
	}
}

func TestStrictBatchInput(t *testing.T) {
	for _, s := range []string{`null`, `[null]`, `[["fill","#a",null]]`, `[["fill","#a",42]]`, "[[\"fill\",\"#a\",\"\xff\"]]"} {
		if _, err := automation.DecodeSteps([]byte(s)); err == nil {
			t.Fatal(s)
		}
	}
	if _, err := mcpSteps(obj{"steps": [][]any{{"fill", "#a", nil}}}); err == nil {
		t.Fatal("MCP accepted null")
	}
	p := filepath.Join(t.TempDir(), "batch.json")
	if err := os.WriteFile(p, []byte("\ufeff"+`[["fill","#a",""]]`), 0600); err != nil {
		t.Fatal(err)
	}
	steps, err := automation.ReadBatch(p)
	if err != nil || steps[0][2] != "" {
		t.Fatal(err)
	}
}
