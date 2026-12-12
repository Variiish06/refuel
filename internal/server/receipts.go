package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"refuel/internal/imgproc"
	"refuel/internal/ocr"
	"refuel/internal/receipt"
	"refuel/internal/store"
)

const (
	maxUpload   = 12 << 20 // the browser sends ~300–600 KB; allow full-size camera JPEGs too
	storeLong   = 1600     // stored image: long side ≤ 1600 px (browser already resized)
	thumbLong   = 480
	ocrLong     = 2400 // OCR working size (upscaled)
	receiptDays = 7    // unattached receipts are deleted after this
)

type receiptUpload struct {
	ID      string         `json:"id"`
	Width   int            `json:"width"`
	Height  int            `json:"height"`
	Bytes   int            `json:"bytes"`
	OcrMS   int64          `json:"ocr_ms"`
	OcrConf float64        `json:"ocr_mean_conf"`
	OcrText string         `json:"ocr_text"`
	Parsed  receipt.Result `json:"parsed"`
	OcrErr  string         `json:"ocr_error,omitempty"`
}

func (s *Server) receiptDir() string { return filepath.Join(s.cfg.DataDir, "receipts") }

// uploadReceipt: store the photo + thumbnail, OCR it, parse it, return the fields.
// The photo is kept even if OCR fails, so it can still be attached to the fill-up.
func (s *Server) uploadReceipt(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+64<<10)
	file, _, err := r.FormFile("image")
	if err != nil {
		writeFieldErr(w, fieldErr{"image", "Choose a photo of the receipt (JPEG or PNG, up to 12 MB)."})
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		writeFieldErr(w, fieldErr{"image", "The photo didn't upload completely. Try again."})
		return
	}
	img, format, err := imgproc.Decode(raw)
	if err != nil {
		writeFieldErr(w, fieldErr{"image", "That doesn't look like a JPEG or PNG photo."})
		return
	}
	// Normalise what we keep: JPEG, long side ≤ 1600. Re-encoding also drops EXIF (GPS).
	stored := imgproc.Resize(img, storeLong)
	var full bytes.Buffer
	if format == "jpeg" && stored == img && len(raw) < 2<<20 && !hasEXIF(raw) {
		full.Write(raw) // already right-sized and clean: keep the browser's bytes
	} else if err := imgproc.EncodeJPEG(&full, stored, 82); err != nil {
		s.fail(w, err)
		return
	}
	var thumb bytes.Buffer
	if err := imgproc.EncodeJPEG(&thumb, imgproc.Resize(stored, thumbLong), 74); err != nil {
		s.fail(w, err)
		return
	}

	id := store.NewID()
	now := time.Now().In(ist)
	rel := filepath.Join(now.Format("2006"), now.Format("01"))
	dir := filepath.Join(s.receiptDir(), rel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.fail(w, err)
		return
	}
	fullRel, thumbRel := filepath.Join(rel, id+".jpg"), filepath.Join(rel, id+"_thumb.jpg")
	if err := writeFileAtomic(filepath.Join(s.receiptDir(), fullRel), full.Bytes()); err != nil {
		s.fail(w, err)
		return
	}
	if err := writeFileAtomic(filepath.Join(s.receiptDir(), thumbRel), thumb.Bytes()); err != nil {
		s.fail(w, err)
		return
	}
	b := stored.Bounds()
	up := receiptUpload{ID: id, Width: b.Dx(), Height: b.Dy(), Bytes: full.Len()}

	// OCR (child process, one at a time). The decoded image is dropped before it runs.
	prep := imgproc.PrepareOCR(stored, ocrLong)
	img, stored = nil, nil
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	out, err := ocr.Run(ctx, prep)
	prep = nil
	if err != nil {
		log.Printf("ocr %s: %v", id, err)
		up.OcrErr = "Couldn't read the text. Fill in the numbers, or paste the text."
		up.Parsed = receipt.ParseText("")
	} else {
		up.OcrMS, up.OcrConf, up.OcrText = out.Elapsed.Milliseconds(), round2(out.MeanConf), out.Text
		up.Parsed = receipt.Parse(out.Lines, time.Now())
	}
	fields, _ := json.Marshal(up.Parsed)
	ts := store.Now()
	_, err = s.db.Exec(`INSERT INTO receipts(id,path,thumb_path,width,height,bytes,ocr_text,ocr_fields,ocr_confidence,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, id, fullRel, thumbRel, up.Width, up.Height, up.Bytes, up.OcrText, string(fields), up.Parsed.Confidence, ts, ts)
	if err != nil {
		os.Remove(filepath.Join(s.receiptDir(), fullRel))
		os.Remove(filepath.Join(s.receiptDir(), thumbRel))
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, up)
}

func (s *Server) parseText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		writeFieldErr(w, err)
		return
	}
	if strings.TrimSpace(in.Text) == "" || len(in.Text) > 20000 {
		writeFieldErr(w, fieldErr{"text", "Paste the receipt text (up to 20,000 characters)."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"parsed": receipt.ParseText(in.Text)})
}

func (s *Server) receiptImage(thumb bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p, t string
		err := s.db.QueryRow(`SELECT path, thumb_path FROM receipts WHERE id=?`, chi.URLParam(r, "id")).Scan(&p, &t)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			s.fail(w, err)
			return
		}
		if thumb {
			p = t
		}
		full := filepath.Join(s.receiptDir(), filepath.Clean("/" + p)[1:])
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // ids never change content
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, full)
	}
}

// purgeReceipts deletes receipts not attached to any fill-up or expense after 7 days
// (both rows and files), and receipts whose only owners were purged from Trash.
func (s *Server) purgeReceipts() (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -receiptDays).Format(time.RFC3339)
	rows, err := s.db.Query(`SELECT id, path, thumb_path FROM receipts r WHERE created_at < ?
		AND NOT EXISTS (SELECT 1 FROM fillups f WHERE f.receipt_id = r.id)
		AND NOT EXISTS (SELECT 1 FROM expenses e WHERE e.receipt_id = r.id)`, cutoff)
	if err != nil {
		return 0, err
	}
	type rec struct{ id, p, t string }
	var del []rec
	for rows.Next() {
		var x rec
		if err := rows.Scan(&x.id, &x.p, &x.t); err == nil {
			del = append(del, x)
		}
	}
	rows.Close()
	for _, x := range del {
		if _, err := s.db.Exec(`DELETE FROM receipts WHERE id=?`, x.id); err != nil {
			return 0, err
		}
		os.Remove(filepath.Join(s.receiptDir(), x.p))
		os.Remove(filepath.Join(s.receiptDir(), x.t))
	}
	return len(del), nil
}

func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// hasEXIF reports an APP1 Exif segment near the start of a JPEG.
func hasEXIF(b []byte) bool {
	n := min(len(b), 64<<10)
	return bytes.Contains(b[:n], []byte("Exif\x00\x00"))
}
