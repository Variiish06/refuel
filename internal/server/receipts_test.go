package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"refuel/internal/store"
)

func TestReceiptUploadStoresImageAndThumb(t *testing.T) {
	c := newTC(t)
	img := image.NewRGBA(image.Rect(0, 0, 2000, 1000)) // larger than 1600: gets resized
	for i := range img.Pix {
		img.Pix[i] = 230
	}
	img.Set(10, 10, color.Black)
	var jb bytes.Buffer
	jpeg.Encode(&jb, img, nil)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("image", "r.jpg")
	fw.Write(jb.Bytes())
	mw.Close()
	req := httptest.NewRequest("POST", "/api/receipts", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Portal-User", "kunchu01")
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var up receiptUpload
	json.Unmarshal(rec.Body.Bytes(), &up)
	if up.Width != 1600 || up.Height != 800 || up.ID == "" {
		t.Fatalf("%+v", up)
	}
	var p, th string
	c.srv.db.QueryRow(`SELECT path, thumb_path FROM receipts WHERE id=?`, up.ID).Scan(&p, &th)
	now := time.Now().In(ist)
	if filepath.Dir(p) != filepath.Join(now.Format("2006"), now.Format("01")) || filepath.Base(th) != up.ID+"_thumb.jpg" {
		t.Fatalf("paths %s %s", p, th)
	}
	for _, f := range []string{p, th} {
		if _, err := os.Stat(filepath.Join(c.srv.receiptDir(), f)); err != nil {
			t.Fatal(err)
		}
	}
	if code := c.do("GET", "/api/receipts/"+up.ID+"/thumb", nil, nil); code != 200 {
		t.Fatalf("thumb %d", code)
	}

	// Attach to a fill-up; then an unattached old receipt is purged, an attached one isn't.
	var v store.Vehicle
	c.do("POST", "/api/vehicles", map[string]any{"name": "Bike", "type": "bike"}, &v)
	if code := c.do("POST", "/api/fillups", map[string]any{"filled_at": "2026-12-01T10:00", "odometer_km": 500, "volume_l": 5, "price_per_l": 100, "receipt_id": up.ID}, nil); code != 201 {
		t.Fatalf("fillup with receipt %d", code)
	}
	c.srv.db.Exec(`INSERT INTO receipts(id,path,thumb_path,created_at,updated_at) VALUES ('old','x.jpg','x_t.jpg','2020-01-01T00:00:00Z','2020-01-01T00:00:00Z')`)
	c.srv.db.Exec(`UPDATE receipts SET created_at='2020-01-01T00:00:00Z' WHERE id=?`, up.ID)
	n, err := c.srv.purgeReceipts()
	if err != nil || n != 1 {
		t.Fatalf("purge %d %v", n, err)
	}
	if !c.srv.receiptExists(up.ID) {
		t.Fatal("attached receipt purged")
	}
}

func TestParseTextEndpoint(t *testing.T) {
	c := newTC(t)
	var out struct {
		Parsed struct {
			Confidence string `json:"confidence"`
			Volume     struct {
				Value *float64 `json:"value"`
			} `json:"volume_l"`
		} `json:"parsed"`
	}
	code := c.do("POST", "/api/receipts/parse-text", map[string]any{"text": "VOL 25.00\nRATE 102.86\nAMT 2,571.50"}, &out)
	if code != 200 || out.Parsed.Confidence != "high" || *out.Parsed.Volume.Value != 25 {
		t.Fatalf("%d %+v", code, out)
	}
}

func TestTrashPurgeAndBackup(t *testing.T) {
	c := newTC(t)
	var v store.Vehicle
	c.do("POST", "/api/vehicles", map[string]any{"name": "Car"}, &v)
	var f map[string]any
	c.do("POST", "/api/fillups", map[string]any{"filled_at": "2026-12-01T10:00", "odometer_km": 500, "volume_l": 5, "price_per_l": 100}, &f)
	c.do("DELETE", "/api/fillups/"+f["id"].(string), nil, nil)
	c.srv.db.Exec(`UPDATE fillups SET deleted_at='2020-01-01T00:00:00Z'`)
	if n, err := c.srv.purgeTrash(); err != nil || n != 1 {
		t.Fatalf("purge %d %v", n, err)
	}
	if err := c.srv.dailyBackup(); err != nil {
		t.Fatal(err)
	}
	m, _ := filepath.Glob(filepath.Join(c.srv.cfg.DataDir, "backups", "refuel-*.db"))
	if len(m) != 1 {
		t.Fatalf("backups %v", m)
	}
}
