package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"refuel/internal/store"
)

type tc struct {
	t   *testing.T
	srv *Server
}

func newTC(t *testing.T) *tc {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &tc{t: t, srv: New(Config{DataDir: db.Dir}, db)}
}

func (c *tc) do(method, path string, body any, out any) int {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Portal-User", "kunchu01")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if out != nil && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

func TestAuthHeader(t *testing.T) {
	c := newTC(t)
	for _, tt := range []struct {
		remote, user string
		want         int
	}{
		{"127.0.0.1:1", "kunchu01", 200},
		{"127.0.0.1:1", "", 401},
		{"100.101.1.2:1", "kunchu01", 401}, // header from a non-loopback peer is ignored
		{"[::1]:1", "kunchu01", 200},
	} {
		req := httptest.NewRequest("GET", "/api/me", nil)
		req.RemoteAddr = tt.remote
		if tt.user != "" {
			req.Header.Set("X-Portal-User", tt.user)
		}
		rec := httptest.NewRecorder()
		c.srv.ServeHTTP(rec, req)
		if rec.Code != tt.want {
			t.Errorf("%s %q: %d, want %d", tt.remote, tt.user, rec.Code, tt.want)
		}
	}
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.RemoteAddr = "100.1.1.1:1"
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("healthz %d", rec.Code)
	}
}

func TestFillupFlow(t *testing.T) {
	c := newTC(t)
	var v store.Vehicle
	if code := c.do("POST", "/api/vehicles", map[string]any{"name": "Baleno", "baseline_kmpl_mixed": 18}, &v); code != 201 {
		t.Fatalf("vehicle %d", code)
	}
	if !v.IsPrimary {
		t.Fatal("first vehicle is primary")
	}
	var st store.Station
	c.do("POST", "/api/stations", map[string]any{"name": "IOCL Hebbal", "brand": "IOCL"}, &st)

	var fv map[string]any
	code := c.do("POST", "/api/fillups", map[string]any{"filled_at": "2026-11-01T09:00", "odometer_km": 10000,
		"volume_l": 30, "price_per_l": 102.86, "station_id": st.ID}, &fv)
	if code != 201 {
		t.Fatalf("fillup 1: %d %v", code, fv)
	}
	if fv["total_cost"].(float64) != 3085.8 {
		t.Fatalf("derived total: %v", fv["total_cost"])
	}
	code = c.do("POST", "/api/fillups", map[string]any{"filled_at": "2026-11-15T09:00", "odometer_km": 10540,
		"volume_l": 30, "total_cost": 3085.8, "station_id": st.ID}, &fv)
	if code != 201 || fv["kmpl"].(float64) != 18 || fv["credit_station_name"] != "IOCL Hebbal" {
		t.Fatalf("fillup 2: %d %v", code, fv)
	}
	var list struct {
		Fillups []map[string]any `json:"fillups"`
		LastOdo float64          `json:"last_odometer_km"`
	}
	c.do("GET", "/api/fillups", nil, &list)
	if len(list.Fillups) != 2 || list.LastOdo != 10540 || list.Fillups[0]["odometer_km"].(float64) != 10540 {
		t.Fatalf("list: %+v", list)
	}
	c.do("GET", "/api/fillups?from=2026-11-10", nil, &list)
	if len(list.Fillups) != 1 {
		t.Fatalf("from filter: %d", len(list.Fillups))
	}

	// validation
	var e apiError
	if code := c.do("POST", "/api/fillups", map[string]any{"filled_at": "2026-11-15T09:00", "odometer_km": 1, "volume_l": 0}, &e); code != 400 || e.Field != "volume_l" {
		t.Fatalf("validation: %d %+v", code, e)
	}

	// delete → trash → restore
	id := list.Fillups[0]["id"].(string)
	if code := c.do("DELETE", "/api/fillups/"+id, nil, nil); code != 204 {
		t.Fatalf("delete %d", code)
	}
	var trash struct{ Items []store.TrashItem }
	c.do("GET", "/api/trash", nil, &trash)
	if len(trash.Items) != 1 || trash.Items[0].ID != id {
		t.Fatalf("trash: %+v", trash)
	}
	if code := c.do("POST", "/api/trash/fillups/"+id+"/restore", nil, nil); code != 204 {
		t.Fatalf("restore %d", code)
	}
	c.do("GET", "/api/fillups", nil, &list)
	if len(list.Fillups) != 2 {
		t.Fatal("restored fill-up missing")
	}
}
