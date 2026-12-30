package cli

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestPlanMatrix(t *testing.T) {
	a := matrixDevice{Name: "A", Model: "a"}
	b := matrixDevice{Name: "B"}
	data := obj{"current": a, "devices": []matrixDevice{a, b}}
	plan, err := planMatrix(data, []string{"B", "A", "B"})
	if err != nil || plan.Original != a || plan.Rows[0].Device.Model != "B" || plan.Rows[2].Folder != "03" {
		t.Fatal(plan, err)
	}
	if _, err = planMatrix(data, []string{"A", "unknown"}); err == nil {
		t.Fatal("missing model accepted")
	}
	data["devices"] = []matrixDevice{b}
	if _, err = planMatrix(data, []string{"B"}); err == nil {
		t.Fatal("unrestorable device accepted")
	}
	data["devices"] = []matrixDevice{a, b, b}
	if _, err = planMatrix(data, []string{"B"}); err == nil {
		t.Fatal("ambiguous device accepted")
	}
}

func TestMatrixOutput(t *testing.T) {
	src := [][]string{{"screenshot", "../outside.png"}, {"annotate", "absolute.png", "#ok"}, {"assert", "page", "/example"}}
	out := matrixSteps(src, "01")
	if out[0][1] != filepath.Join("01", "001-screenshot.png") || out[1][1] != filepath.Join("01", "002-annotate.png") || src[0][1] != "../outside.png" || out[2][1] != "page" {
		t.Fatal(out)
	}
}

func TestMatrixCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	cancel()
	if _, _, e := matrixConnect(ctx, 9420, matrixDevice{Name: "test"}); e == nil {
		t.Fatal("cancel ignored")
	}
}

func TestCaptureDestinations(t *testing.T) {
	steps := [][]string{{"capture", "../raw.png", "../marked.png", "--inside", "#toolbar", "#button"}}
	pair := matrixSteps(steps, "01")[0]
	if filepath.Dir(pair[1]) != "01" || filepath.Dir(pair[2]) != "01" || pair[1] == pair[2] {
		t.Fatal(pair)
	}
	if _, err := mcpSteps(obj{"steps": steps}); err == nil {
		t.Fatal("file operation exposed via MCP")
	}
}
