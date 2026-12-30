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

func TestFrameGeometry(t *testing.T) {
	info := obj{"screenWidth": 390.0, "screenHeight": 844.0, "statusBarHeight": 47.0, "safeArea": map[string]any{"bottom": 810.0}, "system": "iOS 10"}
	for h, top := range map[float64]float64{671: 90, 753: 91, 844: 0} {
		f, ok := screenFrame(info, layoutBox{W: 390, H: h})
		if !ok || f.Top != top {
			t.Fatal(f, h)
		}
	}
	if _, ok := screenFrame(info, layoutBox{W: 390, H: 716}); ok {
		t.Fatal("guessed nonstandard chrome")
	}
	info["system"] = "Android"
	if _, ok := screenFrame(info, layoutBox{W: 390, H: 753}); ok {
		t.Fatal("guessed Android navigation")
	}
	info["windowTop"] = 65.0
	if f, ok := screenFrame(info, layoutBox{W: 390, H: 753}); !ok || f.Top != 65 {
		t.Fatal(f)
	}
}

func TestOverlayPixels(t *testing.T) {
	data := obj{"frame": frameInfo{100, 200, 20, "windowTop"}, "viewport": layoutBox{W: 100, H: 160}, "boxes": []layoutBox{{X: 20, Y: 20, W: 50, H: 60}, {X: 10, Y: 210, W: 10, H: 10}}, "issues": []layoutIssue{{"outside-viewport", 2, 0}}, "pageId": 7}
	for _, scale := range []int{1, 2, 3} {
		var src bytes.Buffer
		if err := png.Encode(&src, image.NewNRGBA(image.Rect(0, 0, 100*scale, 200*scale))); err != nil {
			t.Fatal(err)
		}
		raw := base64.StdEncoding.EncodeToString(src.Bytes())
		marked, err := annotatePNG(raw, data)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := base64.StdEncoding.DecodeString(marked)
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		_, _, blue, a := img.At(40*scale, 40*scale).RGBA()
		if blue == 0 || a == 0 {
			t.Fatal("incorrect top edge")
		}
		red, _, _, _ := img.At(24, 180*scale-32).RGBA()
		if red == 0 {
			t.Fatal("missing below-viewport marker")
		}
		if _, _, _, a := img.At(40*scale, 20*scale).RGBA(); a != 0 {
			t.Fatal("ignored top offset")
		}
		dir := filepath.Join(t.TempDir(), "evidence")
		e := &Evidence{Screenshot: raw, Layout: data, Page: obj{"pageId": 7}}
		if err := e.Save(dir); err != nil || e.Annotated != "annotated.png" {
			t.Fatal(e.Annotated, err)
		}
		original, err := os.ReadFile(filepath.Join(dir, "screenshot.png"))
		if err != nil || !bytes.Equal(original, src.Bytes()) {
			t.Fatal("changed original")
		}
		stale := &Evidence{Screenshot: raw, Layout: data, Page: obj{"pageId": 8}}
		if err := stale.Save(dir + "2"); err != nil || stale.Annotated != "" || stale.Screenshot == "" {
			t.Fatal("stale overlay")
		}
		data["frame"] = frameInfo{100, 220, 20, "windowTop"}
		if _, err := annotatePNG(raw, data); err == nil {
			t.Fatal("aspect mismatch")
		}
		data["frame"] = frameInfo{100, 200, 20, "windowTop"}
	}
}

func TestAnnotateSyntax(t *testing.T) {
	if Validate([][]string{{"annotate", "a.png", "--inside", "#box", "#label"}}, true) != nil {
		t.Fatal("valid command rejected")
	}
	for _, a := range [][]string{{"annotate"}, {"annotate", "a.jpg", "#x"}, {"annotate", "a.png", "--inside", "#box"}} {
		if Validate([][]string{a}, true) == nil {
			t.Fatal(a)
		}
	}
}
