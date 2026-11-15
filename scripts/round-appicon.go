// 将满幅方形 appicon 裁成 macOS 风格圆角（透明四角），保证各系统/程序坞/访达一致圆角。
// 用法：go run ./scripts/round-appicon.go
package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	srcPath := filepath.Join(root, "build", "icons", "appicon-fullbleed.png")
	if _, err := os.Stat(srcPath); err != None {
		srcPath = filepath.Join(root, "build", "icons", "tnexus-icon-tn-01-fullbleed.png")
	}
	if _, err := os.Stat(srcPath); err != nil {
		srcPath = filepath.Join(root, "build", "appicon.png")
	}
	dstPath := filepath.Join(root, "build", "appicon.png")

	f, err := os.Open(srcPath)
	if err != nil {
		fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		fatal(err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w != h {
		fatal(fmt.Errorf("icon must be square, got %dx%d", w, h))
	}

	// macOS Big Sur+ 图标连续圆角约等于边长的 22.37%
	radius := float64(w) * 0.2237
	out := image.NewRGBA(b)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			pr, pg, pb, pa := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			cover := squircleCoverage(float64(x)+0.5, float64(y)+0.5, float64(w), radius)
			alpha := uint8(float64(pa>>8)*cover + 0.5)
			out.Pix[(y-b.Min.Y)*out.Stride+(x-b.Min.X)*4+0] = uint8(pr >> 8)
			out.Pix[(y-b.Min.Y)*out.Stride+(x-b.Min.X)*4+1] = uint8(pg >> 8)
			out.Pix[(y-b.Min.Y)*out.Stride+(x-b.Min.X)*4+2] = uint8(pb >> 8)
			out.Pix[(y-b.Min.Y)*out.Stride+(x-b.Min.X)*4+3] = alpha
		}
	}

	tmp := dstPath + ".tmp"
	wf, err := os.Create(tmp)
	if err != nil {
		fatal(err)
	}
	if err := png.Encode(wf, out); err != nil {
		_ = wf.Close()
		fatal(err)
	}
	_ = wf.Close()
	if err := os.Rename(tmp, dstPath); err != nil {
		fatal(err)
	}

	roundedCopy := filepath.Join(root, "build", "icons", "appicon-rounded.png")
	_ = copyFile(dstPath, roundedCopy)
	fmt.Printf("ok: %s → rounded (r=%.1f) → %s\n", srcPath, radius, dstPath)
}

func squircleCoverage(px, py, size, radius float64) float64 {
	const samples = 4
	var sum float64
	step := 1.0 / samples
	for sy := 0; sy < samples; sy++ {
		for sx := 0; sx < samples; sx++ {
			x := px - 0.5 + (float64(sx)+0.5)*step
			y := py - 0.5 + (float64(sy)+0.5)*step
			if insideContinuousCorner(x, y, size, radius) {
				sum++
			}
		}
	}
	return sum / float64(samples*samples)
}

func insideContinuousCorner(x, y, size, radius float64) bool {
	if x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	if x >= radius && x < size-radius {
		return true
	}
	if y >= radius && y < size-radius {
		return true
	}
	cx, cy := x, y
	switch {
	case x < radius && y < radius:
		cx, cy = radius, radius
	case x >= size-radius && y < radius:
		cx, cy = size-radius, radius
	case x < radius && y >= size-radius:
		cx, cy = radius, size-radius
	case x >= size-radius && y >= size-radius:
		cx, cy = size-radius, size-radius
	default:
		return true
	}
	dx := math.Abs(x-cx) / radius
	dy := math.Abs(y-cy) / radius
	const n = 5.0
	return math.Pow(dx, n)+math.Pow(dy, n) <= 1.0
}

func copyFile(src, dst string) error {
	in, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, in, 0644)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
