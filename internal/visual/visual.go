package visual

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"strconv"
)

func loadPNG(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 8_000_000 {
		return nil, errors.New("PNG dimensions exceed limits")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, err := png.Decode(io.LimitReader(f, 32<<20))
	if err != nil {
		return nil, err
	}
	dst := image.NewNRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, image.Point{}, draw.Src)
	return dst, nil
}

// Mark differences on the current frame. The baseline stays immutable.
func markDiff(base, cur *image.NRGBA, top int) (int, image.Rectangle, error) {
	b := cur.Bounds()
	if base.Bounds() != b {
		return 0, image.Rectangle{}, fmt.Errorf("image sizes differ: %v vs %v", base.Bounds().Size(), b.Size())
	}
	if top < 0 || top >= b.Dy() {
		return 0, image.Rectangle{}, errors.New("invalid ignored top rows")
	}
	changed := 0
	var box image.Rectangle
	for y := top; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			a, c := base.NRGBAAt(x, y), cur.NRGBAAt(x, y)
			if a == c {
				continue
			}
			changed++
			box = box.Union(image.Rect(x, y, x+1, y+1))
			cur.SetNRGBA(x, y, color.NRGBA{255, 0, 90, 255})
		}
	}
	if changed > 0 {
		frame := box.Inset(-4).Intersect(image.Rect(0, top, b.Dx(), b.Dy()))
		ink := image.NewUniform(color.NRGBA{255, 0, 90, 255})
		l, t, r, d := frame.Min.X, frame.Min.Y, frame.Max.X, frame.Max.Y
		for _, line := range []image.Rectangle{image.Rect(l, t, r, t+2), image.Rect(l, d-2, r, d), image.Rect(l, t, l+2, d), image.Rect(r-2, t, r, d)} {
			draw.Draw(cur, line.Intersect(frame), ink, image.Point{}, draw.Src)
		}
	}
	return changed, box, nil
}

func Diff(a []string, emit func(any)) error {
	if len(a) < 4 || len(a) > 6 {
		return errors.New("diff BASE.png CURRENT.png MARKED.png [MAX_PERCENT [IGNORE_TOP_PX]]")
	}
	limit := 0.0
	top := 0
	if len(a) >= 5 {
		v, err := strconv.ParseFloat(a[4], 64)
		if err != nil || math.IsNaN(v) || v < 0 || v > 100 {
			return errors.New("MAX_PERCENT must be 0..100")
		}
		limit = v
	}
	if len(a) == 6 {
		n, err := strconv.Atoi(a[5])
		if err != nil {
			return err
		}
		top = n
	}
	base, err := loadPNG(a[1])
	if err != nil {
		return err
	}
	cur, err := loadPNG(a[2])
	if err != nil {
		return err
	}
	count, box, err := markDiff(base, cur, top)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(a[3], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = errors.Join(png.Encode(f, cur), f.Close()); err != nil {
		return err
	}
	percent := 100 * float64(count) / float64(cur.Bounds().Dx()*(cur.Bounds().Dy()-top))
	emit(map[string]any{"passed": percent <= limit, "percent": percent, "changedPixels": count, "maxPercent": limit, "ignoreTop": top, "file": a[3], "bounds": map[string]any{"x": box.Min.X, "y": box.Min.Y, "width": box.Dx(), "height": box.Dy()}})
	if percent > limit {
		return errors.New("visual difference exceeds tolerance")
	}
	return nil
}
