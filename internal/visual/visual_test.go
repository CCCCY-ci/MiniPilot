package visual

import (
	"image"
	"image/color"
	"testing"
)

func TestMarkDiff(t *testing.T) {
	bounds := image.Rect(0, 0, 20, 30)
	a, b := image.NewNRGBA(bounds), image.NewNRGBA(bounds)
	if n, _, err := markDiff(a, b, 0); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	b.Set(0, 0, color.White)
	b.Set(5, 5, color.White)
	b.Set(12, 9, color.White)
	n, r, err := markDiff(a, b, 2)
	if n != 2 || r != image.Rect(5, 5, 13, 10) || err != nil {
		t.Fatal(n, r, err)
	}
	if a.NRGBAAt(5, 5).A != 0 || b.NRGBAAt(0, 0).G != 255 {
		t.Fatal("modified baseline or ignored area")
	}
	if _, _, err := markDiff(a, b, 30); err == nil {
		t.Fatal("empty crop")
	}
	if _, _, err := markDiff(a, image.NewNRGBA(image.Rect(0, 0, 5, 5)), 0); err == nil {
		t.Fatal("size mismatch")
	}
}
