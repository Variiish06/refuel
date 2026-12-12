// Package reminder decides which expense due dates / due km are coming up.
package reminder

import (
	"math"
	"sort"
	"time"
)

const (
	WindowDays = 14
	WindowKm   = 500
)

type Expense struct {
	ID          string
	VehicleID   string
	Category    string
	SpentOn     string // YYYY-MM-DD
	CreatedAt   string
	NextDueDate *string // YYYY-MM-DD
	NextDueKm   *float64
	Notes       string
}

type Reminder struct {
	ExpenseID string   `json:"expense_id"`
	VehicleID string   `json:"vehicle_id"`
	Category  string   `json:"category"`
	Title     string   `json:"title"`
	DueDate   *string  `json:"due_date"`
	DueKm     *float64 `json:"due_km"`
	DaysLeft  *int     `json:"days_left"`
	KmLeft    *float64 `json:"km_left"`
	Overdue   bool     `json:"overdue"`
}

var titles = map[string]string{
	"service": "Service due", "tyres": "Tyres due", "insurance": "Insurance renewal", "puc": "PUC renewal",
	"fastag": "FASTag recharge", "repairs": "Repair follow-up", "other": "Reminder",
}

// Due returns reminders due within 14 days or 500 km (or overdue), most urgent first.
// Only the newest expense of each (vehicle, category) counts: logging the next service
// replaces the old service's due date. odo maps vehicle id → latest odometer.
// today is the IST date (YYYY-MM-DD).
func Due(exps []Expense, odo map[string]float64, today string) []Reminder {
	latest := map[[2]string]Expense{}
	for _, e := range exps {
		k := [2]string{e.VehicleID, e.Category}
		cur, ok := latest[k]
		if !ok || e.SpentOn > cur.SpentOn || (e.SpentOn == cur.SpentOn && e.CreatedAt > cur.CreatedAt) {
			latest[k] = e
		}
	}
	t0, err := time.Parse("2006-01-02", today)
	if err != nil {
		return nil
	}
	out := []Reminder{}
	for _, e := range latest {
		if e.NextDueDate == nil && e.NextDueKm == nil {
			continue
		}
		r := Reminder{ExpenseID: e.ID, VehicleID: e.VehicleID, Category: e.Category, Title: titles[e.Category], DueDate: e.NextDueDate, DueKm: e.NextDueKm}
		if r.Title == "" {
			r.Title = "Reminder"
		}
		if e.Category == "other" && e.Notes != "" {
			r.Title = e.Notes
			if len(r.Title) > 40 {
				r.Title = r.Title[:40] + "…"
			}
		}
		soon := false
		if e.NextDueDate != nil {
			if d, err := time.Parse("2006-01-02", *e.NextDueDate); err == nil {
				days := int(math.Round(d.Sub(t0).Hours() / 24))
				r.DaysLeft = &days
				if days <= WindowDays {
					soon = true
				}
				if days < 0 {
					r.Overdue = true
				}
			}
		}
		if e.NextDueKm != nil {
			if cur, ok := odo[e.VehicleID]; ok && cur > 0 {
				left := math.Round(*e.NextDueKm - cur)
				r.KmLeft = &left
				if left <= WindowKm {
					soon = true
				}
				if left < 0 {
					r.Overdue = true
				}
			}
		}
		if soon {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return urgency(out[i]) < urgency(out[j]) })
	return out
}

// urgency: smaller = sooner. 500 km counts like 14 days.
func urgency(r Reminder) float64 {
	u := math.Inf(1)
	if r.DaysLeft != nil {
		u = float64(*r.DaysLeft)
	}
	if r.KmLeft != nil {
		u = math.Min(u, *r.KmLeft*WindowDays/WindowKm)
	}
	return u
}
