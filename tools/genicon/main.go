// genicon draws Refuel's app icons (pure Go, no ImageMagick): an amber→orange rounded
// square (full-bleed for iOS, which rounds it itself) with a dark fuel drop.
// Usage: go run ./tools/genicon web/public
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	out := os.Args[1]
	for _, sz := range []int{180, 192, 512} {
		write(filepath.Join(out, "icon-"+itoa(sz)+".png"), render(sz, false))
	}
	write(filepath.Join(out, "icon-maskable-512.png"), render(512, true))
}

func itoa(n int) string { return string([]byte{byte('0' + n/100), byte('0' + n/10%10), byte('0' + n%10)}) }

func write(p string, img image.Image) {
	f, err := os.Create(p)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

// drop is the signed inside test for a teardrop in unit coords (0..1), point up.
func inDrop(x, y, scale float64) bool {
	cx, cy := 0.5, 0.58
	r := 0.2 * scale
	tipY := cy - r*2.15
	dx, dy := x-cx, y-cy
	if dx*dx+dy*dy <= r*r {
		return true
	}
	d := cy - tipY
	ty := tipY + d - r*r/d // where the sides touch the circle
	if y < tipY || y > ty {
		return false
	}
	half := (y - tipY) * r / math.Sqrt(d*d-r*r)
	return math.Abs(dx) <= half
}

func render(sz int, maskable bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	a := [3]float64{0xf5, 0xb9, 0x4f}
	b := [3]float64{0xfb, 0x7a, 0x2c}
	scale := 1.0
	if maskable {
		scale = 0.8
	}
	const ss = 4
	for py := 0; py < sz; py++ {
		for px := 0; px < sz; px++ {
			t := (float64(px) + float64(py)) / float64(2*sz)
			var bg [3]float64
			for i := range bg {
				bg[i] = a[i] + (b[i]-a[i])*t
			}
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) / float64(sz)
					y := (float64(py) + (float64(sy)+0.5)/ss) / float64(sz)
					if inDrop(x, y, scale) {
						hits++
					}
				}
			}
			cov := float64(hits) / (ss * ss)
			ink := [3]float64{0x14, 0x12, 0x10}
			var c [3]uint8
			for i := range c {
				c[i] = uint8(bg[i]*(1-cov) + ink[i]*cov)
			}
			img.SetNRGBA(px, py, color.NRGBA{c[0], c[1], c[2], 255})
		}
	}
	return img
}
