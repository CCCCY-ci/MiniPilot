package automation

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
)

type frameInfo struct {
	Width  float64 `json:"screenWidth"`
	Height float64 `json:"screenHeight"`
	Top    float64 `json:"top"`
	Source string  `json:"source"`
}

// Do not treat DPR as the IDE's screenshot zoom. Infer standard iOS chrome
// only when the reported screen, viewport and safe area agree.
func screenFrame(info obj, win layoutBox) (frameInfo, bool) {
	var f frameInfo
	f.Width, _ = info["screenWidth"].(float64)
	f.Height, _ = info["screenHeight"].(float64)
	if win.W != f.Width || win.H > f.Height || win.H <= 0 || win.W <= 0 {
		return f, false
	}
	gap := f.Height - win.H
	if t, ok := info["windowTop"].(float64); ok && t >= 0 && t <= gap {
		f.Top, f.Source = t, "windowTop"
		return f, true
	}
	if gap == 0 {
		f.Source = "fullscreen"
		return f, true
	}
	status, ok := info["statusBarHeight"].(float64)
	system, _ := info["system"].(string)
	if !ok || status <= 0 || !strings.HasPrefix(strings.ToLower(system), "ios") {
		return f, false
	}
	bottom, _ := fields(info["safeArea"])["bottom"].(float64)
	if math.Abs(gap-status-44) <= 2 {
		f.Top, f.Source = gap, "ios-navigation"
		return f, true
	}
	if bottom > 0 && bottom <= f.Height && math.Abs(gap-(status+44+49+f.Height-bottom)) <= 2 {
		f.Top, f.Source = gap-49-(f.Height-bottom), "ios-tab"
		return f, true
	}
	return f, false
}

type overlayData struct {
	Frame  frameInfo     `json:"frame"`
	View   layoutBox     `json:"viewport"`
	Boxes  []layoutBox   `json:"boxes"`
	Issues []layoutIssue `json:"issues"`
}

func annotatePNG(raw string, layout obj) (string, error) {
	// Evidence can arrive as typed objects or JSON from a local daemon.
	var data overlayData
	encoded, err := json.Marshal(layout)
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(encoded, &data); err != nil {
		return "", err
	}
	f := data.Frame
	if f.Width <= 0 || f.Height <= 0 || f.Top < 0 || data.View.W != f.Width || data.View.H <= 0 || f.Top+data.View.H > f.Height+0.01 || len(data.Boxes) == 0 || len(data.Boxes) > 24 {
		return "", errors.New("unknown screenshot geometry; use screenshot and layout separately")
	}
	if len(raw) > 44<<20 {
		return "", errors.New("screenshot too large")
	}
	src, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return "", err
	}
	w, h := cfg.Width, cfg.Height
	if w < 64 || h < 64 || w > 8192 || h > 8192 || w*h > 8000000 {
		return "", errors.New("unsupported screenshot size")
	}
	sx, sy := float64(w)/f.Width, float64(h)/f.Height
	if math.Abs(sx/sy-1) > .01 {
		return "", errors.New("screenshot aspect ratio differs from screen")
	}
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return "", err
	}
	dst := image.NewNRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, image.Point{}, draw.Src)
	top := int(math.Round(f.Top * sy))
	bottom := int(math.Round((f.Top + data.View.H) * sy))
	view := image.Rect(0, top, w, bottom)
	flagged := map[int]bool{}
	for _, issue := range data.Issues {
		flagged[issue.Target] = true
		if issue.Kind == "overlap" {
			flagged[issue.Other] = true
		}
	}
	off := map[string]int{}
	for i, b := range data.Boxes {
		ink := color.NRGBA{0, 111, 156, 255}
		if flagged[i+1] {
			ink = color.NRGBA{202, 35, 66, 255}
		}
		box := image.Rect(int(math.Round(b.X*sx)), int(math.Round((b.Y+f.Top)*sy)), int(math.Round((b.X+b.W)*sx)), int(math.Round((b.Y+f.Top+b.H)*sy)))
		rect := box.Intersect(view)
		label := strconv.Itoa(i + 1)
		x, y := rect.Min.X, rect.Min.Y
		if rect.Empty() {
			dir := "!"
			switch {
			case box.Min.Y >= bottom:
				dir = "v"
			case box.Max.Y <= top:
				dir = "^"
			case box.Min.X >= w:
				dir = ">"
			case box.Max.X <= 0:
				dir = "<"
			}
			label += dir
			cols := max(1, (w-48)/46)
			row := off[dir] / cols
			x = 24 + off[dir]%cols*46
			y = top + 8 + row*25
			if dir == "v" {
				y = bottom - 32 - row*25
			}
			if dir == "<" || dir == ">" {
				x = 4
				y = top + 36 + off[dir]*25
				if dir == ">" {
					x = w - 46
				}
			}
			off[dir]++
		} else {
			l, t, r, d := rect.Min.X, rect.Min.Y, rect.Max.X, rect.Max.Y
			for _, line := range []image.Rectangle{image.Rect(l, t, r, t+2), image.Rect(l, d-2, r, d), image.Rect(l, t, l+2, d), image.Rect(r-2, t, r, d)} {
				draw.Draw(dst, line.Intersect(rect), image.NewUniform(ink), image.Point{}, draw.Src)
			}
			if x >= 24 {
				x -= 22
			} else if y >= top+22 {
				y -= 22
			}
		}
		badge(dst, x, y, label, ink)
	}
	var out bytes.Buffer
	if err = png.Encode(&out, dst); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// Small bitmap labels keep the CLI independent of system fonts.
var digits = map[byte][7]byte{
	'0': {14, 17, 19, 21, 25, 17, 14}, '1': {4, 12, 4, 4, 4, 4, 14}, '2': {14, 17, 1, 2, 4, 8, 31},
	'3': {30, 1, 1, 14, 1, 1, 30}, '4': {2, 6, 10, 18, 31, 2, 2}, '5': {31, 16, 16, 30, 1, 1, 30},
	'6': {14, 16, 16, 30, 17, 17, 14}, '7': {31, 1, 2, 4, 8, 8, 8}, '8': {14, 17, 17, 14, 17, 17, 14},
	'9': {14, 17, 17, 15, 1, 1, 14}, 'v': {4, 4, 4, 4, 21, 14, 4}, '^': {4, 14, 21, 4, 4, 4, 4},
	'<': {0, 4, 8, 31, 8, 4, 0}, '>': {0, 4, 2, 31, 2, 4, 0}, '!': {4, 4, 4, 4, 4, 0, 4},
}

func badge(dst *image.NRGBA, x, y int, s string, ink color.NRGBA) {
	width := len(s)*12 + 6
	x = max(0, min(x, dst.Bounds().Dx()-width))
	y = max(0, min(y, dst.Bounds().Dy()-20))
	draw.Draw(dst, image.Rect(x, y, x+width, y+20), image.NewUniform(ink), image.Point{}, draw.Src)
	for i := range s {
		for j, row := range digits[s[i]] {
			for k := 0; k < 5; k++ {
				if row&(16>>k) != 0 {
					px, py := x+4+12*i+2*k, y+3+2*j
					draw.Draw(dst, image.Rect(px, py, px+2, py+2), image.White, image.Point{}, draw.Src)
				}
			}
		}
	}
}
