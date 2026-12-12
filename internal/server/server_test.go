package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func TestFuelioImportExportAndReminders(t *testing.T) {
	c := newTC(t)
	csv := `## Vehicle
"Name","Description","DistUnit","FuelUnit","ConsumptionUnit"
"Honda City ZX","i-VTEC","0","0","0"
## Log
"Data","Odo (km)","Fuel (litres)","Full","Price (optional)","l/100km (optional)","latitude (optional)","longitude (optional)","City (optional)","Notes (optional)","Missed","TankNumber","FuelType","VolumePrice"
"2026-10-15 09:30","42150","31.50","1","3240.09","16.2","","","Bengaluru","IOCL COCO Hebbal","0","1","Petrol","102.86"
"2026-10-02 18:10","41640","10.00","0","1028.60","","","","Bengaluru","Top-up","0","1","Petrol","102.86"
"2026-09-20 08:00","41200","30.00","1","3085.80","","","","","","0","1","Petrol","102.86"`
	var prev importResp
	if code := c.do("POST", "/api/import/fuelio", map[string]any{"csv": csv, "dry_run": true}, &prev); code != 200 || prev.Imported != 3 || !prev.CreatedVehicle {
		t.Fatalf("dry run %d %+v", code, prev)
	}
	var vs []store.Vehicle
	c.do("GET", "/api/vehicles", nil, &vs)
	if len(vs) != 0 {
		t.Fatal("dry run must not create anything")
	}
	var res importResp
	c.do("POST", "/api/import/fuelio", map[string]any{"csv": csv}, &res)
	if res.Imported != 3 || res.VehicleID == "" {
		t.Fatalf("%+v", res)
	}
	c.do("POST", "/api/import/fuelio", map[string]any{"csv": csv}, &res)
	if res.Imported != 0 || res.Duplicates != 3 {
		t.Fatalf("re-import: %+v", res)
	}
	var list struct{ Fillups []map[string]any }
	c.do("GET", "/api/fillups", nil, &list)
	if len(list.Fillups) != 3 || list.Fillups[0]["kmpl"].(float64) != round2(950/41.5) {
		t.Fatalf("%+v", list.Fillups[0])
	}

	req := httptest.NewRequest("GET", "/api/export/fuelio", nil)
	req.RemoteAddr = "127.0.0.1:1"
	req.Header.Set("X-Portal-User", "kunchu01")
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"Honda City ZX"`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"42150"`)) {
		t.Fatalf("export %d %s", rec.Code, rec.Body)
	}
	var all map[string]any
	if code := c.do("GET", "/api/export/json", nil, &all); code != 200 || len(all["fillups"].([]any)) != 3 {
		t.Fatalf("json export %d", code)
	}

	// Reminder: service due at 42,500 km → 350 km left from 42,150.
	if code := c.do("POST", "/api/expenses", map[string]any{"category": "service", "cost": 4500, "spent_on": "2026-10-16", "next_due_km": 42500}, nil); code != 201 {
		t.Fatalf("expense %d", code)
	}
	// Explicit "new" makes a second vehicle even when one exists.
	var res2 importResp
	c.do("POST", "/api/import/fuelio", map[string]any{"csv": csv, "vehicle_id": "new"}, &res2)
	if !res2.CreatedVehicle || res2.VehicleID == res.VehicleID || res2.Imported != 3 {
		t.Fatalf("new vehicle import: %+v", res2)
	}

	var rs []map[string]any
	c.do("GET", "/api/reminders?vehicle_id="+res.VehicleID, nil, &rs)
	if len(rs) != 1 || rs[0]["km_left"].(float64) != 350 {
		t.Fatalf("%+v", rs)
	}
}

func TestNtfyReminderOnceThenOverdue(t *testing.T) {
	var got []string
	ntfy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Path != "/general" {
			w.WriteHeader(403)
			return
		}
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Header.Get("Title")+" | "+string(b))
	}))
	defer ntfy.Close()
	c := newTC(t)
	c.srv.cfg.NtfyURL, c.srv.cfg.NtfyToken, c.srv.cfg.NtfyTopic = ntfy.URL, "tok", "general"
	c.do("POST", "/api/vehicles", map[string]any{"name": "Baleno"}, nil)
	due := time.Now().In(ist).AddDate(0, 0, 5).Format("2006-01-02")
	var e store.Expense
	c.do("POST", "/api/expenses", map[string]any{"category": "insurance", "cost": 14000, "spent_on": time.Now().In(ist).AddDate(-1, 0, 0).Format("2006-01-02"), "next_due_date": due}, &e)
	ctx := context.Background()
	c.srv.notifyReminders(ctx)
	c.srv.notifyReminders(ctx)
	if len(got) != 1 || !strings.Contains(got[0], "Baleno: Insurance renewal | due in 5 days") {
		t.Fatalf("%q", got)
	}
	// Now make it overdue: a second (and last) message.
	past := time.Now().In(ist).AddDate(0, 0, -2).Format("2006-01-02")
	c.do("PUT", "/api/expenses/"+e.ID, map[string]any{"category": "insurance", "cost": 14000, "spent_on": e.SpentOn, "next_due_date": past}, nil)
	c.srv.notifyReminders(ctx)
	c.srv.notifyReminders(ctx)
	if len(got) != 2 || !strings.Contains(got[1], "2 days overdue") {
		t.Fatalf("%q", got)
	}
}
