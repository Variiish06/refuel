// Package ocr runs tesseract as a child process per request (no idle OCR process):
// PNG on stdin, TSV on stdout, page segmentation mode 6 (a single uniform block of text).
package ocr

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"refuel/internal/receipt"
)

// One OCR at a time: each tesseract run takes ~60–120 MB at 2400 px.
var sem = make(chan struct{}, 1)

var ErrUnavailable = errors.New("tesseract is not installed")

type Output struct {
	Lines    []receipt.Line
	Text     string
	MeanConf float64 // 0–100, mean word confidence
	Elapsed  time.Duration
}

// Available reports whether the tesseract binary is on PATH.
func Available() bool {
	_, err := exec.LookPath("tesseract")
	return err == nil
}

// Run OCRs a prepared (binarised) image.
func Run(ctx context.Context, img *image.Gray) (Output, error) {
	if !Available() {
		return Output{}, ErrUnavailable
	}
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return Output{}, ctx.Err()
	}
	defer func() { <-sem }()

	start := time.Now()
	var in bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&in, img); err != nil {
		return Output{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "--psm", "6", "-l", "eng",
		"-c", "preserve_interword_spaces=1", "tsv")
	cmd.Stdin = &in
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return Output{}, fmt.Errorf("tesseract: %v %s", err, msg)
	}
	o := ParseTSV(out.String())
	o.Elapsed = time.Since(start)
	return o, nil
}

// ParseTSV groups tesseract's word rows (level 5) into lines by (block, par, line) and
// keeps each line's bounding box, so receipt.ReconstructRows can merge split columns.
func ParseTSV(tsv string) Output {
	type key struct{ b, p, l int }
	type acc struct {
		words                    []string
		left, top, right, bottom float64
	}
	var order []key
	lines := map[key]*acc{}
	var confSum float64
	var confN int
	sc := bufio.NewScanner(strings.NewReader(tsv))
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	first := true
	for sc.Scan() {
		if first { // header
			first = false
			continue
		}
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 12 || f[0] != "5" {
			continue
		}
		text := strings.TrimSpace(f[11])
		if text == "" {
			continue
		}
		atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
		k := key{atoi(f[2]), atoi(f[3]), atoi(f[4])}
		l, t, w, h := float64(atoi(f[6])), float64(atoi(f[7])), float64(atoi(f[8])), float64(atoi(f[9]))
		if c, err := strconv.ParseFloat(f[10], 64); err == nil && c >= 0 {
			confSum += c
			confN++
		}
		a := lines[k]
		if a == nil {
			a = &acc{left: l, top: t, right: l + w, bottom: t + h}
			lines[k] = a
			order = append(order, k)
		}
		a.words = append(a.words, text)
		a.left = min(a.left, l)
		a.top = min(a.top, t)
		a.right = max(a.right, l+w)
		a.bottom = max(a.bottom, t+h)
	}
	var o Output
	var texts []string
	for _, k := range order {
		a := lines[k]
		s := strings.Join(a.words, " ")
		o.Lines = append(o.Lines, receipt.Line{Text: s, Left: a.left, Top: a.top, Right: a.right, Bottom: a.bottom})
		texts = append(texts, s)
	}
	o.Text = strings.Join(texts, "\n")
	if confN > 0 {
		o.MeanConf = confSum / float64(confN)
	}
	return o
}
