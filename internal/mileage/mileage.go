// Package mileage turns raw fill-ups into tank-to-tank numbers. It is pure (no I/O)
// and is the only place distance, km/L, cost/km, baselines and alerts are computed.
//
// Ported from TrueTank's MileageEngine, FqiEngine.computeTrimmedMean and AnomalyEngine
// (github.com/OnlyNandan/TrueTank, android-app/.../domain/engine). Rules, in order:
//
//  1. Live fill-ups sorted by odometer, then time.
//  2. A partial adds its litres and cost to a pot; it gets no km/L.
//  3. A full after a full: km/L = (odo − last full odo) / (litres + pot litres),
//     cost/km = (cost + pot cost) / distance. The pot empties.
//  4. missed_previous breaks the chain: a full starts a new chain, a partial keeps it
//     broken until the next full.
//  5. A full whose odometer is not above the last full starts a new chain.
//  6. Baseline: trimmed mean of the last 15 full-tank km/L in the same driving mode if
//     there are 3+, else of all modes if 3+, else the vehicle's configured baseline.
//     Trim 10% at each end (at least 1) when there are 5+.
//  7. Bunk credit: a tank's km/L is credited to the previous full fill's bunk only if
//     every partial in between came from that same bunk.
//  8. Alerts: km/L 10%+ below baseline on a credited tank; density outside
//     720–775 (petrol) or 810–845 (diesel) kg/m³.
package mileage

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// Fill is one fill-up as stored.
type Fill struct {
	ID             string
	FilledAt       string // RFC 3339; sorts lexically
	OdometerKm     float64
	VolumeL        float64
	TotalCost      float64
	Full           bool
	MissedPrevious bool
	StationID      string // "" = unknown bunk
	Mode           string // city | highway | mixed
	FuelGrade      string
	Density        *float64
}

// Vehicle holds what the engine needs from a vehicle.
type Vehicle struct {
	FuelType      string
	BaselineCity  *float64
	BaselineHwy   *float64
	BaselineMixed *float64
}

// Result is the derived view of one fill-up. Nil pointers mean "not computable".
type Result struct {
	ID            string   `json:"-"`
	DistanceKm    *float64 `json:"distance_km"`
	Kmpl          *float64 `json:"kmpl"`
	CostPerKm     *float64 `json:"cost_per_km"`
	TankLitres    *float64 `json:"tank_litres"` // litres the km/L was computed over (incl. partials)
	TankCost      *float64 `json:"tank_cost"`
	CreditStation string   `json:"credit_station_id,omitempty"` // bunk the previous full came from
	Credited      bool     `json:"credited"`                    // rule 7 passed
	Baseline      *float64 `json:"baseline_kmpl"`
	DeltaPct      *float64 `json:"baseline_delta_pct"`
	DropAlert     bool     `json:"drop_alert"`
	DensityAlert  string   `json:"density_alert,omitempty"`
	ChainStart    bool     `json:"chain_start"` // a full that starts a new chain (no km/L by design)
}

const (
	DropTriggerPct = -10.0
	PetrolMin      = 720.0
	PetrolMax      = 775.0
	DieselMin      = 810.0
	DieselMax      = 845.0
	baselineWindow = 15
)

// SortFills orders fills by odometer, then time, then id (rule 1).
func SortFills(fills []Fill) {
	sort.SliceStable(fills, func(i, j int) bool {
		a, b := fills[i], fills[j]
		if a.OdometerKm != b.OdometerKm {
			return a.OdometerKm < b.OdometerKm
		}
		if a.FilledAt != b.FilledAt {
			return a.FilledAt < b.FilledAt
		}
		return a.ID < b.ID
	})
}

// Compute returns one Result per fill, in rule-1 order. The input slice is not modified.
func Compute(in []Fill, v Vehicle) []Result {
	fills := append([]Fill(nil), in...)
	SortFills(fills)
	out := make([]Result, 0, len(fills))

	var lastFull *Fill
	var pot []Fill
	broken := false
	var completed []completedTank // full tanks with a km/L, for baselines

	for i := range fills {
		f := fills[i]
		r := Result{ID: f.ID, DensityAlert: DensityAlert(gradeOrType(f.FuelGrade, v.FuelType), f.Density)}

		if f.MissedPrevious { // rule 4
			pot = nil
			if f.Full {
				lastFull = &fills[i]
				broken = false
				r.ChainStart = true
			} else {
				lastFull = nil
				broken = true
			}
			out = append(out, r)
			continue
		}
		if !f.Full { // rule 2
			pot = append(pot, f)
			out = append(out, r)
			continue
		}
		if lastFull == nil || broken || f.OdometerKm <= lastFull.OdometerKm { // rule 5
			pot = nil
			lastFull = &fills[i]
			broken = false
			r.ChainStart = true
			out = append(out, r)
			continue
		}

		// rule 3
		dist := f.OdometerKm - lastFull.OdometerKm
		litres, cost := f.VolumeL, f.TotalCost
		mixed := false
		for _, p := range pot {
			litres += p.VolumeL
			cost += p.TotalCost
			if p.StationID == "" || p.StationID != lastFull.StationID {
				mixed = true
			}
		}
		r.DistanceKm = ptr(round2(dist))
		r.TankLitres = ptr(round2(litres))
		r.TankCost = ptr(round2(cost))
		var kmpl float64
		if litres > 0 {
			kmpl = dist / litres
			r.Kmpl = ptr(round2(kmpl))
			r.CostPerKm = ptr(round2(cost / dist))
		}
		// rule 7
		r.CreditStation = lastFull.StationID
		r.Credited = lastFull.StationID != "" && !mixed

		// rule 6: baseline from tanks completed before this one
		if b := baselineFor(completed, f.Mode, v); b != nil {
			r.Baseline = ptr(round2(*b))
			if r.Kmpl != nil && *b > 0 {
				d := (kmpl - *b) / *b * 100
				r.DeltaPct = ptr(round2(d))
				r.DropAlert = r.Credited && d <= DropTriggerPct // rule 8
			}
		}
		if r.Kmpl != nil {
			completed = append(completed, completedTank{mode: f.Mode, kmpl: kmpl})
		}
		pot = nil
		lastFull = &fills[i]
		broken = false
		out = append(out, r)
	}
	return out
}

type completedTank struct {
	mode string
	kmpl float64
}

func baselineFor(done []completedTank, mode string, v Vehicle) *float64 {
	var same []float64
	for _, t := range done {
		if t.mode == mode {
			same = append(same, t.kmpl)
		}
	}
	if len(same) >= 3 {
		return TrimmedMean(lastN(same, baselineWindow))
	}
	var all []float64
	for _, t := range done {
		all = append(all, t.kmpl)
	}
	if len(all) >= 3 {
		return TrimmedMean(lastN(all, baselineWindow))
	}
	return VehicleBaseline(v, mode)
}

// Baseline is the baseline a new full tank in this mode would be compared with now.
func Baseline(in []Fill, results []Result, mode string, v Vehicle) *float64 {
	byID := map[string]Fill{}
	for _, f := range in {
		byID[f.ID] = f
	}
	var done []completedTank
	for _, r := range results {
		if r.Kmpl != nil {
			done = append(done, completedTank{mode: byID[r.ID].Mode, kmpl: *r.Kmpl})
		}
	}
	b := baselineFor(done, mode, v)
	if b != nil {
		b = ptr(round2(*b))
	}
	return b
}

// VehicleBaseline is the configured km/L for a mode, falling back to mixed.
func VehicleBaseline(v Vehicle, mode string) *float64 {
	var b *float64
	switch mode {
	case "city":
		b = v.BaselineCity
	case "highway":
		b = v.BaselineHwy
	default:
		b = v.BaselineMixed
	}
	if b == nil || *b <= 0 {
		b = v.BaselineMixed
	}
	if b == nil || *b <= 0 {
		return nil
	}
	return ptr(*b)
}

// TrimmedMean is FqiEngine.computeTrimmedMean: with 5+ values, drop floor(10%) (min 1)
// from each end, then average.
func TrimmedMean(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	trim := 0
	if len(s) >= 5 {
		trim = int(math.Floor(float64(len(s)) * 0.10))
		if trim < 1 {
			trim = 1
		}
	}
	if trim*2 < len(s) {
		s = s[trim : len(s)-trim]
	}
	sum := 0.0
	for _, x := range s {
		sum += x
	}
	m := sum / float64(len(s))
	return &m
}

// DensityAlert returns a message when a density reading is outside the BIS BS-VI range
// for the fuel, "" when it's fine, unknown, or CNG.
func DensityAlert(fuel string, density *float64) string {
	if density == nil || *density <= 0 {
		return ""
	}
	u := strings.ToUpper(fuel)
	if strings.Contains(u, "CNG") || strings.Contains(u, "ELECTRIC") {
		return ""
	}
	lo, hi, label := PetrolMin, PetrolMax, "petrol"
	if IsDiesel(u) {
		lo, hi, label = DieselMin, DieselMax, "diesel"
	}
	d := *density
	if d < lo || d > hi {
		return "Density " + fmt1(d) + " kg/m³ is outside the " + label + " range (" + fmt1(lo) + "–" + fmt1(hi) + ")."
	}
	return ""
}

func IsDiesel(fuel string) bool {
	u := strings.ToUpper(fuel)
	return strings.Contains(u, "DIESEL") || strings.Contains(u, "HSD")
}

// gradeOrType prefers the fill's grade when it names diesel/CNG, else the vehicle's fuel.
func gradeOrType(grade, fuelType string) string {
	g := strings.ToUpper(grade)
	if IsDiesel(g) || strings.Contains(g, "CNG") {
		return g
	}
	if fuelType != "" {
		return fuelType
	}
	return g
}

func lastN(v []float64, n int) []float64 {
	if len(v) > n {
		return v[len(v)-n:]
	}
	return v
}

func ptr(f float64) *float64 { return &f }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func fmt1(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
