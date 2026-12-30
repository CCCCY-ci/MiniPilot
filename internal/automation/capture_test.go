package automation

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCapturePair(t *testing.T) {
	dir := t.TempDir()
	raw, marked := filepath.Join(dir, "original.png"), filepath.Join(dir, "marked.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 100, 200))); err != nil {
		t.Fatal(err)
	}
	c := CaptureResult{Raw: base64.StdEncoding.EncodeToString(buf.Bytes()), Layout: obj{"frame": frameInfo{100, 200, 20, "windowTop"}, "viewport": layoutBox{W: 100, H: 160}, "boxes": []layoutBox{{X: 20, Y: 20, W: 40, H: 30}}}}
	if err := SaveCapture(raw, marked, c, func(any) {}); err != nil {
		t.Fatal(err)
	}
	orig, err := os.ReadFile(raw)
	if err != nil || !bytes.Equal(orig, buf.Bytes()) {
		t.Fatal("original changed")
	}
	imageBytes, err := os.ReadFile(marked)
	if err != nil || bytes.Equal(orig, imageBytes) {
		t.Fatal("overlay missing")
	}
	if err := SaveCapture(raw, marked, c, func(any) {}); err == nil {
		t.Fatal("overwrote existing outputs")
	}
	if err := SaveCapture(filepath.Join(dir, "missing.png"), marked, c, func(any) {}); err == nil {
		t.Fatal("accepted existing annotation")
	}
}

func TestCaptureCommand(t *testing.T) {
	for _, step := range [][]string{{"capture", "a.png", "b.png"}, {"capture", "a.png", "./a.png", "#x"}, {"capture", "x.png", "b.jpg", "#x"}} {
		if Validate([][]string{step}, true) == nil {
			t.Fatal(step)
		}
	}
	steps := [][]string{{"capture", "../raw.png", "../marked.png", "--inside", "#toolbar", "#button"}}
	if err := Validate(steps, true); err != nil {
		t.Fatal(err)
	}
}
