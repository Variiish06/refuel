package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"refuel/internal/mileage"
	"refuel/internal/store"
)

func dated(f store.Fillup) mileage.Dated {
	day := dayOf(f.FilledAt)
	return mileage.Dated{Fill: toEngine(f), Day: day, Month: day[:7], Price: f.PricePerL}
}

func (l *vehicleLog) dated() []mileage.Dated {
	out := make([]mileage.Dated, 0, len(l.fills))
	for _, f := range l.fills {
		out = append(out, dated(f))
	}
	return out
}

func currentMonth() string { return time.Now().In(ist).Format("2006-01") }

// statsLog resolves the vehicle and loads its log; writes the "no vehicle" answer itself.
func (s *Server) statsLog(w http.ResponseWriter, r *http.Request) (*vehicleLog, bool) {
	v, err := s.vehicleFor(r, "")
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"vehicle": nil})
		return nil, false
	}
	if err != nil {
		s.fail(w, err)
		return nil, false
	}
	l, err := s.loadLog(v)
	if err != nil {
		s.fail(w, err)
		return nil, false
	}
	return l, true
}

type alert struct {
	Kind    string   `json:"kind"` // drop | density
	FillID  string   `json:"fill_id"`
	Day     string   `json:"day"`
	Message string   `json:"message"`
	Station string   `json:"station,omitempty"`
	Delta   *float64 `json:"delta_pct,omitempty"`
}

func (s *Server) statsSummary(w http.ResponseWriter, r *http.Request) {
	l, ok := s.statsLog(w, r)
	if !ok {
		return
	}
	sum := mileage.Summarize(l.dated(), l.results, currentMonth(), engineVehicle(l.vehicle))
	// Alerts from the last 60 days, newest first.
	cutoff := time.Now().In(ist).AddDate(0, 0, -60).Format("2006-01-02")
	alerts := []alert{}
	for _, fv := range l.views {
		day := dayOf(fv.FilledAt)
		if day < cutoff {
			continue
		}
		if fv.DropAlert {
			alerts = append(alerts, alert{Kind: "drop", FillID: fv.Fillup.ID, Day: day, Station: fv.CreditName, Delta: fv.DeltaPct,
				Message: "km/L dropped " + strconv.FormatFloat(-*fv.DeltaPct, 'f', 0, 64) + "% below your usual"})
		}
		if fv.DensityAlert != "" {
			alerts = append(alerts, alert{Kind: "density", FillID: fv.Fillup.ID, Day: day, Station: fv.StationName, Message: fv.DensityAlert})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"vehicle": l.vehicle, "summary": sum, "alerts": alerts})
}

func (s *Server) statsSeries(w http.ResponseWriter, r *http.Request) {
	l, ok := s.statsLog(w, r)
	if !ok {
		return
	}
	months := 12
	if n, err := strconv.Atoi(r.URL.Query().Get("months")); err == nil && n >= 1 && n <= 60 {
		months = n
	}
	exps, err := s.db.Expenses(userOf(r), l.vehicle.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	var me []mileage.MonthlyExpense
	for _, e := range exps {
		if len(e.SpentOn) >= 7 {
			me = append(me, mileage.MonthlyExpense{Month: e.SpentOn[:7], Cost: e.Cost})
		}
	}
	writeJSON(w, http.StatusOK, mileage.BuildSeries(l.dated(), l.results, me, currentMonth(), months))
}

type bunkView struct {
	mileage.BunkStat
	Name  string `json:"name"`
	Brand string `json:"brand"`
	Area  string `json:"area"`
}

func (s *Server) statsBunks(w http.ResponseWriter, r *http.Request) {
	l, ok := s.statsLog(w, r)
	if !ok {
		return
	}
	stations, err := s.db.Stations()
	if err != nil {
		s.fail(w, err)
		return
	}
	byID := map[string]store.Station{}
	for _, st := range stations {
		byID[st.ID] = st
	}
	base := mileage.Baseline(l.engine, l.results, "mixed", engineVehicle(l.vehicle))
	out := []bunkView{}
	for _, b := range mileage.Bunks(l.dated(), l.results, base) {
		st, ok := byID[b.StationID]
		if !ok {
			continue // deleted bunk
		}
		out = append(out, bunkView{BunkStat: b, Name: st.Name, Brand: st.Brand, Area: st.Area})
	}
	writeJSON(w, http.StatusOK, map[string]any{"baseline_kmpl": base, "bunks": out})
}
