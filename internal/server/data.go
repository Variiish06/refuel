package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"refuel/internal/fuelio"
	"refuel/internal/reminder"
	"refuel/internal/store"
)

// ---- reminders ----

func (s *Server) dueReminders(owner, vehicleID string) ([]reminder.Reminder, error) {
	exps, err := s.db.Expenses(owner, vehicleID)
	if err != nil {
		return nil, err
	}
	vs, err := s.db.Vehicles(owner, false)
	if err != nil {
		return nil, err
	}
	odo := map[string]float64{}
	for _, v := range vs {
		var m *float64
		s.db.QueryRow(`SELECT MAX(odometer_km) FROM fillups WHERE vehicle_id=? AND deleted_at IS NULL`, v.ID).Scan(&m)
		if m != nil {
			odo[v.ID] = *m
		}
		// An expense's own odometer counts too (e.g. a service logged after the last fill).
	}
	in := make([]reminder.Expense, 0, len(exps))
	for _, e := range exps {
		if e.OdometerKm != nil && *e.OdometerKm > odo[e.VehicleID] {
			odo[e.VehicleID] = *e.OdometerKm
		}
		in = append(in, reminder.Expense{ID: e.ID, VehicleID: e.VehicleID, Category: e.Category, SpentOn: e.SpentOn,
			CreatedAt: e.CreatedAt, NextDueDate: e.NextDueDate, NextDueKm: e.NextDueKm, Notes: e.Notes})
	}
	return reminder.Due(in, odo, time.Now().In(ist).Format("2006-01-02")), nil
}

func (s *Server) listReminders(w http.ResponseWriter, r *http.Request) {
	rs, err := s.dueReminders(userOf(r), r.URL.Query().Get("vehicle_id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rs)
}

// notifyReminders sends one ntfy message when a reminder enters the window and one more
// when it becomes overdue. Needs REFUEL_NTFY_TOKEN; silently does nothing without it.
func (s *Server) notifyReminders(ctx context.Context) {
	if s.cfg.NtfyToken == "" {
		return
	}
	owners := []string{}
	rows, err := s.db.Query(`SELECT DISTINCT owner FROM vehicles WHERE deleted_at IS NULL`)
	if err != nil {
		return
	}
	for rows.Next() {
		var o string
		rows.Scan(&o)
		owners = append(owners, o)
	}
	rows.Close()
	settings, _ := s.db.Settings()
	for _, owner := range owners {
		rs, err := s.dueReminders(owner, "")
		if err != nil {
			continue
		}
		vs, _ := s.db.Vehicles(owner, false)
		names := map[string]string{}
		for _, v := range vs {
			names[v.ID] = v.Name
		}
		for _, r := range rs {
			state := "soon"
			if r.Overdue {
				state = "overdue"
			}
			key := "notified:" + r.ExpenseID
			mark := state + "|" + deref(r.DueDate) + "|" + fmt.Sprint(derefF(r.DueKm))
			if settings[key] == mark {
				continue
			}
			title := names[r.VehicleID] + ": " + r.Title
			body := describe(r)
			prio := "3"
			if r.Overdue {
				prio = "4"
			}
			if err := s.ntfy(ctx, title, body, prio); err != nil {
				log.Printf("ntfy: %v", err)
				return // try again next round
			}
			s.db.SetSetting(key, mark)
		}
	}
}

func describe(r reminder.Reminder) string {
	var parts []string
	if r.DaysLeft != nil {
		d := *r.DaysLeft
		switch {
		case d < 0:
			parts = append(parts, fmt.Sprintf("%d day%s overdue", -d, plural(-d)))
		case d == 0:
			parts = append(parts, "due today")
		default:
			parts = append(parts, fmt.Sprintf("due in %d day%s", d, plural(d)))
		}
	}
	if r.KmLeft != nil {
		k := int(*r.KmLeft)
		if k < 0 {
			parts = append(parts, fmt.Sprintf("%d km over", -k))
		} else {
			parts = append(parts, fmt.Sprintf("in %d km", k))
		}
	}
	return strings.Join(parts, " · ")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (s *Server) ntfy(ctx context.Context, title, body, prio string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(s.cfg.NtfyURL, "/")+"/"+s.cfg.NtfyTopic, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.NtfyToken)
	req.Header.Set("Title", title)
	req.Header.Set("Priority", prio)
	req.Header.Set("Tags", "fuelpump")
	req.Header.Set("Click", "http://refuel.exp.lab/garage")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefF(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// ---- Fuelio import / export ----

type importReq struct {
	CSV       string `json:"csv"`
	VehicleID string `json:"vehicle_id"`
	DryRun    bool   `json:"dry_run"`
}

type importResp struct {
	VehicleName    string       `json:"vehicle_name"`
	VehicleID      string       `json:"vehicle_id"`
	CreatedVehicle bool         `json:"created_vehicle"`
	Rows           int          `json:"rows"`
	Imported       int          `json:"imported"`
	Duplicates     int          `json:"duplicates"`
	Skipped        int          `json:"skipped"`
	PriceGuessed   int          `json:"price_guessed"`
	First          string       `json:"first_date,omitempty"`
	Last           string       `json:"last_date,omitempty"`
	Sample         []fuelio.Row `json:"sample"`
}

// importFuelio: dry_run returns a preview; otherwise adds the rows to the vehicle
// (creating one from the CSV's name if there is no vehicle), skipping duplicates
// (same odometer and litres as an existing fill-up).
func (s *Server) importFuelio(w http.ResponseWriter, r *http.Request) {
	var in importReq
	if err := readJSON(r, &in); err != nil {
		writeFieldErr(w, err)
		return
	}
	p := fuelio.Parse(in.CSV, time.Now())
	if len(p.Rows) == 0 {
		writeFieldErr(w, fieldErr{"csv", "No fill-ups found. Export a CSV from Fuelio (Settings → Backup → Export CSV)."})
		return
	}
	owner := userOf(r)
	out := importResp{VehicleName: p.VehicleName, Rows: len(p.Rows), Skipped: p.Skipped}
	for _, row := range p.Rows {
		if row.PriceGuess {
			out.PriceGuessed++
		}
		d := row.When.In(ist).Format("2006-01-02")
		if out.First == "" || d < out.First {
			out.First = d
		}
		if d > out.Last {
			out.Last = d
		}
	}
	out.Sample = p.Rows[:min(5, len(p.Rows))]

	// vehicle_id "new" creates a vehicle named from the CSV; "" means the primary one
	// (or a new one when there is none yet).
	v, err := store.Vehicle{}, store.ErrNotFound
	if in.VehicleID != "new" {
		v, err = s.vehicleFor(r, in.VehicleID)
	}
	switch {
	case err == nil:
		out.VehicleID = v.ID
	case errors.Is(err, store.ErrNotFound) && (in.VehicleID == "" || in.VehicleID == "new"):
		out.CreatedVehicle = true
		if !in.DryRun {
			name := strings.TrimSpace(p.VehicleName)
			if name == "" {
				name = "My vehicle"
			}
			v = store.Vehicle{Name: name, Type: "car", FuelType: fuelOf(p.Rows), Owner: owner}
			if err := s.db.SaveVehicle(&v); err != nil {
				s.fail(w, err)
				return
			}
			out.VehicleID = v.ID
		}
	default:
		s.fail(w, err)
		return
	}
	var existing []store.Fillup
	if out.VehicleID != "" {
		if existing, err = s.db.Fillups(out.VehicleID); err != nil {
			s.fail(w, err)
			return
		}
	}
	isDup := func(row fuelio.Row) bool {
		for _, f := range existing {
			if math.Abs(f.OdometerKm-row.Odometer) < 0.5 && math.Abs(f.VolumeL-row.Volume) < 0.01 {
				return true
			}
		}
		return false
	}
	tx, err := s.db.Begin()
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback()
	now := store.Now()
	for _, row := range p.Rows {
		if isDup(row) {
			out.Duplicates++
			continue
		}
		out.Imported++
		if in.DryRun {
			continue
		}
		ft := "full"
		if !row.Full {
			ft = "partial"
		}
		notes := strings.TrimSpace(row.Notes)
		if row.City != "" && !strings.Contains(notes, row.City) {
			notes = strings.TrimSpace(notes + " · " + row.City)
			notes = strings.TrimPrefix(notes, "· ")
		}
		notes = strings.TrimSpace(strings.TrimSpace(notes) + " (Fuelio)")
		_, err := tx.Exec(`INSERT INTO fillups(id,vehicle_id,filled_at,odometer_km,volume_l,price_per_l,total_cost,fill_type,
			missed_previous,fuel_grade,driving_mode,notes,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,'mixed',?,?,?)`,
			store.NewID(), out.VehicleID, row.When.UTC().Format(time.RFC3339), row.Odometer, row.Volume, row.Price, row.Total,
			ft, row.Missed, gradeOf(row.FuelType), notes, now, now)
		if err != nil {
			s.fail(w, err)
			return
		}
		existing = append(existing, store.Fillup{OdometerKm: row.Odometer, VolumeL: row.Volume}) // dup within the file
	}
	if !in.DryRun {
		if err := tx.Commit(); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func gradeOf(fuelType string) string {
	u := strings.ToUpper(strings.TrimSpace(fuelType))
	switch {
	case strings.Contains(u, "DIESEL"):
		return "DIESEL"
	case strings.Contains(u, "CNG") || strings.Contains(u, "LPG"):
		return "CNG"
	case u == "" || strings.Contains(u, "PETROL") || strings.Contains(u, "GASOLINE") || u == "1" || u == "100":
		return "PETROL"
	}
	return u
}

func fuelOf(rows []fuelio.Row) string {
	for _, r := range rows {
		switch gradeOf(r.FuelType) {
		case "DIESEL":
			return "diesel"
		case "CNG":
			return "cng"
		}
	}
	return "petrol"
}

func (s *Server) exportFuelio(w http.ResponseWriter, r *http.Request) {
	l, ok := s.statsLog(w, r)
	if !ok {
		return
	}
	rows := make([]fuelio.ExportRow, 0, len(l.views))
	for _, fv := range l.views { // newest first
		t, _ := time.Parse(time.RFC3339, fv.FilledAt)
		city := fv.StationName
		rows = append(rows, fuelio.ExportRow{When: t, Odometer: fv.OdometerKm, Volume: fv.VolumeL, Total: fv.TotalCost,
			Price: fv.PricePerL, Full: fv.FillType == "full", Missed: fv.MissedPrevious, Kmpl: fv.Kmpl, Notes: fv.Notes,
			City: city, FuelGrade: fv.FuelGrade})
	}
	csv := fuelio.Export(fuelio.ExportVehicle{Name: l.vehicle.Name, Make: l.vehicle.Make, Model: l.vehicle.Model}, rows)
	name := "refuel-" + slug(l.vehicle.Name) + "-fuelio-" + time.Now().In(ist).Format("2006-01-02") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(csv))
}

// exportJSON: everything live, plus derived numbers for fill-ups, as one file.
func (s *Server) exportJSON(w http.ResponseWriter, r *http.Request) {
	owner := userOf(r)
	vs, err := s.db.Vehicles(owner, false)
	if err != nil {
		s.fail(w, err)
		return
	}
	stations, _ := s.db.Stations()
	exps, _ := s.db.Expenses(owner, "")
	settings, _ := s.db.Settings()
	for k := range settings {
		if strings.HasPrefix(k, "notified:") {
			delete(settings, k)
		}
	}
	fills := []FillupView{}
	for _, v := range vs {
		l, err := s.loadLog(v)
		if err != nil {
			s.fail(w, err)
			return
		}
		fills = append(fills, l.views...)
	}
	type rec struct {
		ID, Path, Thumb, Created, Conf string
		W, H, Bytes                    int
	}
	receipts := []map[string]any{}
	rows, err := s.db.Query(`SELECT id,path,thumb_path,width,height,bytes,ocr_confidence,created_at FROM receipts`)
	if err == nil {
		for rows.Next() {
			var x rec
			rows.Scan(&x.ID, &x.Path, &x.Thumb, &x.W, &x.H, &x.Bytes, &x.Conf, &x.Created)
			receipts = append(receipts, map[string]any{"id": x.ID, "path": x.Path, "thumb_path": x.Thumb, "width": x.W,
				"height": x.H, "bytes": x.Bytes, "ocr_confidence": x.Conf, "created_at": x.Created})
		}
		rows.Close()
	}
	name := "refuel-export-" + time.Now().In(ist).Format("2006-01-02") + ".json"
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	writeJSON(w, http.StatusOK, map[string]any{
		"app": "refuel", "version": 1, "exported_at": store.Now(), "user": owner,
		"vehicles": vs, "stations": stations, "fillups": fills, "expenses": exps, "receipts": receipts, "settings": settings,
		"note": "Receipt images live in the refuel-data volume under receipts/<path>.",
	})
}

func slug(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
