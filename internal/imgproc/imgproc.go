// Package imgproc does the little image work Refuel needs, in pure Go: decode, thumbnail,
// and OCR preparation (grayscale → upscale → background-normalised threshold).
package imgproc

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
)

const MaxPixels = 30_000_000 // refuse decompression bombs (a 1600 px upload is ~2 MP)

var ErrTooBig = errors.New("image too large")

// Decode reads a JPEG or PNG, refusing huge dimensions before allocating.
func Decode(b []byte) (image.Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, "", err
	}
	if cfg.Width*cfg.Height > MaxPixels || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", ErrTooBig
	}
	img, format, err := image.Decode(bytes.NewReader(b))
	return img, format, err
}

// EncodeJPEG writes img as JPEG.
func EncodeJPEG(w io.Writer, img image.Image, q int) error {
	return jpeg.Encode(w, img, &jpeg.Options{Quality: q})
}

// Resize scales img so its long side is at most max (area-average when shrinking).
func Resize(src image.Image, max int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	long := w
	if h > long {
		long = h
	}
	if long <= max {
		return src
	}
	s := float64(max) / float64(long)
	nw, nh := int(math.Round(float64(w)*s)), int(math.Round(float64(h)*s))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		y0 := b.Min.Y + y*h/nh
		y1 := b.Min.Y + (y+1)*h/nh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < nw; x++ {
			x0 := b.Min.X + x*w/nw
			x1 := b.Min.X + (x+1)*w/nw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, _ := src.At(xx, yy).RGBA()
					r += cr >> 8
					g += cg >> 8
					bl += cb >> 8
					n++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), 255})
		}
	}
	return dst
}

// Gray converts to 8-bit luma.
func Gray(src image.Image) *image.Gray {
	b := src.Bounds()
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	if yc, ok := src.(*image.YCbCr); ok { // JPEG: the Y plane already is the luma
		for y := 0; y < b.Dy(); y++ {
			off := yc.YOffset(b.Min.X, b.Min.Y+y)
			copy(g.Pix[y*g.Stride:y*g.Stride+b.Dx()], yc.Y[off:off+b.Dx()])
		}
		return g
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, gg, bl, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			// Rec. 601 luma
			g.Pix[y*g.Stride+x] = uint8((299*(r>>8) + 587*(gg>>8) + 114*(bl>>8)) / 1000)
		}
	}
	return g
}

// scaleGray resizes a gray image with bilinear sampling (for upscaling).
func scaleGray(src *image.Gray, nw, nh int) *image.Gray {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewGray(image.Rect(0, 0, nw, nh))
	sx := float64(w) / float64(nw)
	sy := float64(h) / float64(nh)
	for y := 0; y < nh; y++ {
		fy := (float64(y)+0.5)*sy - 0.5
		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		y0c, y1c := clamp(y0, h-1), clamp(y0+1, h-1)
		for x := 0; x < nw; x++ {
			fx := (float64(x)+0.5)*sx - 0.5
			x0 := int(math.Floor(fx))
			tx := fx - float64(x0)
			x0c, x1c := clamp(x0, w-1), clamp(x0+1, w-1)
			a := float64(src.Pix[y0c*src.Stride+x0c])
			b := float64(src.Pix[y0c*src.Stride+x1c])
			c := float64(src.Pix[y1c*src.Stride+x0c])
			d := float64(src.Pix[y1c*src.Stride+x1c])
			v := a*(1-tx)*(1-ty) + b*tx*(1-ty) + c*(1-tx)*ty + d*tx*ty
			dst.Pix[y*dst.Stride+x] = uint8(v + 0.5)
		}
	}
	return dst
}

func clamp(v, hi int) int {
	if v < 0 {
		return 0
	}
	if v > hi {
		return hi
	}
	return v
}

// PrepareOCR: grayscale, scale so the long side is `target` px (thermal receipt text is
// small; tesseract wants ~30 px capitals), then threshold against a blurred background
// estimate so shadows and uneven phone lighting don't black out half the receipt.
func PrepareOCR(src image.Image, target int) *image.Gray {
	g := Gray(src)
	w, h := g.Rect.Dx(), g.Rect.Dy()
	long := w
	if h > long {
		long = h
	}
	if long != target && long > 0 {
		s := float64(target) / float64(long)
		g = scaleGray(g, max(1, int(float64(w)*s)), max(1, int(float64(h)*s)))
		w, h = g.Rect.Dx(), g.Rect.Dy()
	}
	// Background: block means on a coarse grid (cell = 1/40 of the long side), blurred,
	// then bilinear-sampled per pixel. Memory: a few KB instead of an integral image.
	cell := max(8, max(w, h)/40)
	gw, gh := (w+cell-1)/cell, (h+cell-1)/cell
	grid := image.NewGray(image.Rect(0, 0, gw, gh))
	for cy := 0; cy < gh; cy++ {
		for cx := 0; cx < gw; cx++ {
			var sum, n int
			for y := cy * cell; y < min(h, (cy+1)*cell); y++ {
				row := g.Pix[y*g.Stride:]
				for x := cx * cell; x < min(w, (cx+1)*cell); x++ {
					sum += int(row[x])
					n++
				}
			}
			grid.Pix[cy*grid.Stride+cx] = uint8(sum / max(1, n))
		}
	}
	grid = boxBlur(grid, 2)
	bg := scaleGray(grid, w, h)
	out := image.NewGray(image.Rect(0, 0, w, h))
	for i, p := range g.Pix[:w*h] {
		b := int(bg.Pix[i])
		// Ink is noticeably darker than the local paper. 0.82 keeps thin thermal strokes.
		if int(p)*100 < b*82 {
			out.Pix[i] = 0
		} else {
			out.Pix[i] = 255
		}
	}
	return out
}

func boxBlur(g *image.Gray, r int) *image.Gray {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	out := image.NewGray(g.Rect)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum, n int
			for yy := max(0, y-r); yy <= min(h-1, y+r); yy++ {
				for xx := max(0, x-r); xx <= min(w-1, x+r); xx++ {
					sum += int(g.Pix[yy*g.Stride+xx])
					n++
				}
			}
			out.Pix[y*out.Stride+x] = uint8(sum / n)
		}
	}
	return out
}
