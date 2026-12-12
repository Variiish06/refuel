package server

import (
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"refuel/internal/mileage"
	"refuel/internal/store"
)

func (s *Server) routes(r chi.Router) {
	r.Get("/me", s.me)
	r.Get("/settings", s.getSettings)
	r.Put("/settings", s.putSettings)

	r.Get("/vehicles", s.listVehicles)
	r.Post("/vehicles", s.saveVehicle)
	r.Get("/vehicles/{id}", s.getVehicle)
	r.Put("/vehicles/{id}", s.saveVehicle)
	r.Delete("/vehicles/{id}", s.deleteHandler("vehicles"))

	r.Get("/stations", s.listStations)
	r.Post("/stations", s.saveStation)
	r.Put("/stations/{id}", s.saveStation)
	r.Delete("/stations/{id}", s.deleteHandler("stations"))

	r.Get("/fillups", s.listFillups)
	r.Post("/fillups", s.saveFillup)
	r.Get("/fillups/{id}", s.getFillup)
	r.Put("/fillups/{id}", s.saveFillup)
	r.Delete("/fillups/{id}", s.deleteHandler("fillups"))

	r.Get("/expenses", s.listExpenses)
	r.Post("/expenses", s.saveExpense)
	r.Put("/expenses/{id}", s.saveExpense)
	r.Delete("/expenses/{id}", s.deleteHandler("expenses"))

	r.Get("/trash", s.listTrash)
	r.Post("/trash/{type}/{id}/restore", s.restore)

	s.extraRoutes(r)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"user": userOf(r)})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	log.Printf("error: %v", err)
	writeErr(w, http.StatusInternalServerError, "Couldn't save. Something went wrong on the server.")
}

// ---- settings ----

var settingDefaults = map[string]string{"currency": "INR", "unit": "km/L", "theme": "dark"}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	m, err := s.db.Settings()
	if err != nil {
		s.fail(w, err)
		return
	}
	for k, v := range settingDefaults {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := readJSON(r, &in); err != nil {
		writeFieldErr(w, err)
		return
	}
	allowed := map[string][]string{"theme": {"dark", "light", "system"}, "currency": {"INR"}, "unit": {"km/L"}}
	for k, v := range in {
		opts, ok := allowed[k]
		if !ok || !contains(opts, v) {
			writeFieldErr(w, fieldErr{k, "Unknown setting value."})
			return
		}
	}
	for k, v := range in {
		if err := s.db.SetSetting(k, v); err != nil {
			s.fail(w, err)
			return
		}
	}
	s.getSettings(w, r)
}

// ---- vehicles ----

func (s *Server) listVehicles(w http.ResponseWriter, r *http.Request) {
	vs, err := s.db.Vehicles(userOf(r), false)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, vs)
}

func (s *Server) getVehicle(w http.ResponseWriter, r *http.Request) {
	v, err := s.db.Vehicle(userOf(r), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) saveVehicle(w http.ResponseWriter, r *http.Request) {
	var v store.Vehicle
	if err := readJSON(r, &v); err != nil {
		writeFieldErr(w, err)
		return
	}
	v.ID = chi.URLParam(r, "id")
	v.Owner = userOf(r)
	v.Name = strings.TrimSpace(v.Name)
	v.Make, v.Model = strings.TrimSpace(v.Make), strings.TrimSpace(v.Model)
	v.FuelType = strings.ToLower(strings.TrimSpace(v.FuelType))
	if v.Type == "" {
		v.Type = "car"
	}
	if v.FuelType == "" {
		v.FuelType = "petrol"
	}
	switch {
	case v.Name == "" || len(v.Name) > 60:
		writeFieldErr(w, fieldErr{"name", "Give the vehicle a name (up to 60 characters)."})
		return
	case !contains([]string{"car", "bike", "scooter"}, v.Type):
		writeFieldErr(w, fieldErr{"type", "Type must be car, bike or scooter."})
		return
	case !contains([]string{"petrol", "diesel", "cng"}, v.FuelType):
		writeFieldErr(w, fieldErr{"fuel_type", "Fuel must be petrol, diesel or CNG."})
		return
	case v.Year != nil && (*v.Year < 1950 || *v.Year > time.Now().Year()+1):
		writeFieldErr(w, fieldErr{"year", "That year doesn't look right."})
		return
	}
	for name, p := range map[string]*float64{"tank_capacity_l": v.TankCapacityL, "baseline_kmpl_city": v.BaselineKmplCity,
		"baseline_kmpl_highway": v.BaselineKmplHighway, "baseline_kmpl_mixed": v.BaselineKmplMixed} {
		if p != nil && (*p <= 0 || *p > 200 || math.IsNaN(*p)) {
			writeFieldErr(w, fieldErr{name, "Enter a number between 0 and 200."})
			return
		}
	}
	code := http.StatusCreated
	if v.ID != "" {
		code = http.StatusOK
	}
	if err := s.db.SaveVehicle(&v); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, code, v)
}

// ---- stations ----

var brands = []string{"IOCL", "BPCL", "HPCL", "SHELL", "JIO_BP", "NAYARA", "OTHER"}

func (s *Server) listStations(w http.ResponseWriter, r *http.Request) {
	st, err := s.db.Stations()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) saveStation(w http.ResponseWriter, r *http.Request) {
	var st store.Station
	if err := readJSON(r, &st); err != nil {
		writeFieldErr(w, err)
		return
	}
	st.ID = chi.URLParam(r, "id")
	st.Name, st.Area = strings.TrimSpace(st.Name), strings.TrimSpace(st.Area)
	st.Brand = strings.ToUpper(strings.TrimSpace(st.Brand))
	if st.Brand == "" {
		st.Brand = "OTHER"
	}
	if st.Name == "" || len(st.Name) > 80 {
		writeFieldErr(w, fieldErr{"name", "Give the bunk a name (up to 80 characters)."})
		return
	}
	if !contains(brands, st.Brand) {
		writeFieldErr(w, fieldErr{"brand", "Unknown brand."})
		return
	}
	code := http.StatusCreated
	if st.ID != "" {
		code = http.StatusOK
	}
	if err := s.db.SaveStation(&st); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, code, st)
}

// ---- fill-ups ----

// FillupView is a stored fill-up plus everything derived on read.
type FillupView struct {
	store.Fillup
	mileage.Result
	ID           string `json:"-"` // shadows the embedded ids; Fillup.ID is the one serialised
	StationName  string `json:"station_name,omitempty"`
	StationBrand string `json:"station_brand,omitempty"`
	CreditName   string `json:"credit_station_name,omitempty"`
}

func toEngine(f store.Fillup) mileage.Fill {
	st := ""
	if f.StationID != nil {
		st = *f.StationID
	}
	return mileage.Fill{ID: f.ID, FilledAt: f.FilledAt, OdometerKm: f.OdometerKm, VolumeL: f.VolumeL,
		TotalCost: f.TotalCost, Full: f.FillType == "full", MissedPrevious: f.MissedPrevious, StationID: st,
		Mode: f.DrivingMode, FuelGrade: f.FuelGrade, Density: f.Density}
}

func engineVehicle(v store.Vehicle) mileage.Vehicle {
	return mileage.Vehicle{FuelType: v.FuelType, BaselineCity: v.BaselineKmplCity, BaselineHwy: v.BaselineKmplHighway, BaselineMixed: v.BaselineKmplMixed}
}

// vehicleLog loads a vehicle's whole history and computes it. Views are newest first.
type vehicleLog struct {
	vehicle store.Vehicle
	fills   []store.Fillup
	engine  []mileage.Fill
	results []mileage.Result
	views   []FillupView // newest first (by odometer, then time)
}

func (s *Server) loadLog(v store.Vehicle) (*vehicleLog, error) {
	fills, err := s.db.Fillups(v.ID)
	if err != nil {
		return nil, err
	}
	stations, err := s.db.Stations()
	if err != nil {
		return nil, err
	}
	stByID := map[string]store.Station{}
	for _, st := range stations {
		stByID[st.ID] = st
	}
	l := &vehicleLog{vehicle: v, fills: fills}
	for _, f := range fills {
		l.engine = append(l.engine, toEngine(f))
	}
	l.results = mileage.Compute(l.engine, engineVehicle(v))
	byID := map[string]store.Fillup{}
	for _, f := range fills {
		byID[f.ID] = f
	}
	for i := len(l.results) - 1; i >= 0; i-- {
		res := l.results[i]
		f := byID[res.ID]
		fv := FillupView{Fillup: f, Result: res, ID: f.ID}
		if f.StationID != nil {
			if st, ok := stByID[*f.StationID]; ok {
				fv.StationName, fv.StationBrand = st.Name, st.Brand
			}
		}
		if res.CreditStation != "" {
			fv.CreditName = stByID[res.CreditStation].Name
		}
		l.views = append(l.views, fv)
	}
	return l, nil
}

// vehicleFor resolves ?vehicle_id= (or a body field) to a vehicle, defaulting to primary.
func (s *Server) vehicleFor(r *http.Request, id string) (store.Vehicle, error) {
	if id == "" {
		id = r.URL.Query().Get("vehicle_id")
	}
	if id == "" {
		return s.db.PrimaryVehicle(userOf(r))
	}
	return s.db.Vehicle(userOf(r), id)
}

func (s *Server) listFillups(w http.ResponseWriter, r *http.Request) {
	v, err := s.vehicleFor(r, "")
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"vehicle": nil, "fillups": []FillupView{}})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	l, err := s.loadLog(v)
	if err != nil {
		s.fail(w, err)
		return
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	out := []FillupView{}
	for _, fv := range l.views {
		day := dayOf(fv.FilledAt)
		if (from != "" && day < from) || (to != "" && day > to) {
			continue
		}
		out = append(out, fv)
	}
	var lastOdo *float64
	if n := len(l.fills); n > 0 {
		m := 0.0
		for _, f := range l.fills {
			m = math.Max(m, f.OdometerKm)
		}
		lastOdo = &m
	}
	writeJSON(w, http.StatusOK, map[string]any{"vehicle": v, "fillups": out, "last_odometer_km": lastOdo})
}

func (s *Server) getFillup(w http.ResponseWriter, r *http.Request) {
	f, err := s.db.Fillup(userOf(r), chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	v, err := s.db.Vehicle(userOf(r), f.VehicleID)
	if err != nil {
		s.fail(w, err)
		return
	}
	l, err := s.loadLog(v)
	if err != nil {
		s.fail(w, err)
		return
	}
	for _, fv := range l.views {
		if fv.ID == f.ID {
			writeJSON(w, http.StatusOK, fv)
			return
		}
	}
	s.fail(w, store.ErrNotFound)
}

func (s *Server) saveFillup(w http.ResponseWriter, r *http.Request) {
	var f store.Fillup
	if err := readJSON(r, &f); err != nil {
		writeFieldErr(w, err)
		return
	}
	f.ID = chi.URLParam(r, "id")
	owner := userOf(r)
	if f.ID != "" {
		old, err := s.db.Fillup(owner, f.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		f.CreatedAt = old.CreatedAt
		if f.VehicleID == "" {
			f.VehicleID = old.VehicleID
		}
	}
	v, err := s.vehicleFor(r, f.VehicleID)
	if errors.Is(err, store.ErrNotFound) {
		writeFieldErr(w, fieldErr{"vehicle_id", "Add a vehicle first (Garage)."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	f.VehicleID = v.ID
	if err := s.validateFillup(&f); err != nil {
		writeFieldErr(w, err)
		return
	}
	code := http.StatusCreated
	if f.ID != "" {
		code = http.StatusOK
	}
	if err := s.db.SaveFillup(&f); err != nil {
		s.fail(w, err)
		return
	}
	l, err := s.loadLog(v)
	if err != nil {
		s.fail(w, err)
		return
	}
	for _, fv := range l.views {
		if fv.ID == f.ID {
			writeJSON(w, code, fv)
			return
		}
	}
	writeJSON(w, code, f)
}

func (s *Server) validateFillup(f *store.Fillup) error {
	t, ok := parseWhen(f.FilledAt)
	if !ok {
		return fieldErr{"filled_at", "Pick the date and time of the fill-up."}
	}
	if t.After(time.Now().Add(24 * time.Hour)) {
		return fieldErr{"filled_at", "That date is in the future."}
	}
	f.FilledAt = t.UTC().Format(time.RFC3339)
	if f.OdometerKm <= 0 || f.OdometerKm > 2_000_000 {
		return fieldErr{"odometer_km", "Enter the odometer reading in km."}
	}
	if f.VolumeL <= 0 || f.VolumeL > 500 {
		return fieldErr{"volume_l", "Enter the litres filled (0–500)."}
	}
	// Two of price/total are enough; derive the third.
	switch {
	case f.TotalCost <= 0 && f.PricePerL > 0:
		f.TotalCost = round2(f.VolumeL * f.PricePerL)
	case f.PricePerL <= 0 && f.TotalCost > 0:
		f.PricePerL = round2(f.TotalCost / f.VolumeL)
	}
	if f.PricePerL <= 0 || f.PricePerL > 1000 {
		return fieldErr{"price_per_l", "Enter the price per litre."}
	}
	if f.TotalCost <= 0 || f.TotalCost > 1_000_000 {
		return fieldErr{"total_cost", "Enter the total amount."}
	}
	if f.FillType == "" {
		f.FillType = "full"
	}
	if !contains([]string{"full", "partial"}, f.FillType) {
		return fieldErr{"fill_type", "Fill type must be full or partial."}
	}
	if f.DrivingMode == "" {
		f.DrivingMode = "mixed"
	}
	if !contains([]string{"city", "highway", "mixed"}, f.DrivingMode) {
		return fieldErr{"driving_mode", "Driving mode must be city, highway or mixed."}
	}
	if f.Density != nil && (*f.Density < 500 || *f.Density > 1000) {
		return fieldErr{"density", "Density is usually 720–845 kg/m³."}
	}
	f.FuelGrade = strings.ToUpper(strings.TrimSpace(f.FuelGrade))
	f.Notes = strings.TrimSpace(f.Notes)
	if len(f.Notes) > 500 {
		return fieldErr{"notes", "Keep notes under 500 characters."}
	}
	if f.StationID != nil && *f.StationID == "" {
		f.StationID = nil
	}
	if f.StationID != nil {
		if _, err := s.db.Station(*f.StationID); err != nil {
			return fieldErr{"station_id", "That bunk no longer exists."}
		}
	}
	if f.ReceiptID != nil && *f.ReceiptID == "" {
		f.ReceiptID = nil
	}
	if f.ReceiptID != nil && !s.receiptExists(*f.ReceiptID) {
		return fieldErr{"receipt_id", "That receipt photo is gone. Add it again."}
	}
	return nil
}

// ---- expenses ----

var expenseCats = []string{"service", "tyres", "insurance", "puc", "fastag", "repairs", "other"}

func (s *Server) listExpenses(w http.ResponseWriter, r *http.Request) {
	es, err := s.db.Expenses(userOf(r), r.URL.Query().Get("vehicle_id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, es)
}

func (s *Server) saveExpense(w http.ResponseWriter, r *http.Request) {
	var e store.Expense
	if err := readJSON(r, &e); err != nil {
		writeFieldErr(w, err)
		return
	}
	e.ID = chi.URLParam(r, "id")
	if e.ID != "" {
		old, err := s.db.Expense(userOf(r), e.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		if e.VehicleID == "" {
			e.VehicleID = old.VehicleID
		}
	}
	v, err := s.vehicleFor(r, e.VehicleID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFieldErr(w, fieldErr{"vehicle_id", "Add a vehicle first."})
			return
		}
		s.fail(w, err)
		return
	}
	e.VehicleID = v.ID
	if !contains(expenseCats, e.Category) {
		writeFieldErr(w, fieldErr{"category", "Pick a category."})
		return
	}
	if e.Cost < 0 || e.Cost > 10_000_000 {
		writeFieldErr(w, fieldErr{"cost", "Enter the amount."})
		return
	}
	if e.SpentOn == "" {
		e.SpentOn = time.Now().In(ist).Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", e.SpentOn); err != nil {
		writeFieldErr(w, fieldErr{"spent_on", "Pick a date."})
		return
	}
	if e.NextDueDate != nil && *e.NextDueDate == "" {
		e.NextDueDate = nil
	}
	if e.NextDueDate != nil {
		if _, err := time.Parse("2006-01-02", *e.NextDueDate); err != nil {
			writeFieldErr(w, fieldErr{"next_due_date", "Pick a due date."})
			return
		}
	}
	for name, p := range map[string]*float64{"odometer_km": e.OdometerKm, "next_due_km": e.NextDueKm} {
		if p != nil && (*p < 0 || *p > 2_000_000) {
			writeFieldErr(w, fieldErr{name, "Enter a km reading."})
			return
		}
	}
	if e.ReceiptID != nil && *e.ReceiptID == "" {
		e.ReceiptID = nil
	}
	if e.ReceiptID != nil && !s.receiptExists(*e.ReceiptID) {
		writeFieldErr(w, fieldErr{"receipt_id", "That receipt photo is gone."})
		return
	}
	e.Notes = strings.TrimSpace(e.Notes)
	code := http.StatusCreated
	if e.ID != "" {
		code = http.StatusOK
	}
	if err := s.db.SaveExpense(&e); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, code, e)
}

// ---- delete / trash ----

func (s *Server) deleteHandler(table string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.SoftDelete(table, userOf(r), chi.URLParam(r, "id")); err != nil {
			s.fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) listTrash(w http.ResponseWriter, r *http.Request) {
	items, err := s.db.Trash(userOf(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "purge_after_days": trashDays})
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request) {
	t := chi.URLParam(r, "type")
	if _, ok := map[string]bool{"vehicles": true, "fillups": true, "expenses": true, "stations": true}[t]; !ok {
		writeErr(w, http.StatusNotFound, "Unknown type.")
		return
	}
	if err := s.db.Restore(t, userOf(r), chi.URLParam(r, "id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- helpers ----

const trashDays = 30

var ist = func() *time.Location {
	l, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return time.FixedZone("IST", 5*3600+1800)
	}
	return l
}()

// parseWhen accepts RFC 3339, or a local (IST) "2006-01-02T15:04" from <input type=datetime-local>.
func parseWhen(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, ist); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// dayOf is the IST calendar day of an RFC 3339 timestamp.
func dayOf(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		if len(ts) >= 10 {
			return ts[:10]
		}
		return ts
	}
	return t.In(ist).Format("2006-01-02")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
