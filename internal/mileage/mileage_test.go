package mileage

import (
	"fmt"
	"math"
	"testing"
)

func f64(v float64) *float64 { return &v }

// TrueTank's MileageEngineTest vehicle: Baleno, baselines 16 / 20 / 18.
var baleno = Vehicle{FuelType: "petrol", BaselineCity: f64(16), BaselineHwy: f64(20), BaselineMixed: f64(18)}

// fill mirrors TrueTank's test helper: price 102.86, loggedAt derived from odometer.
func fill(id string, odo, vol float64, station string, full bool, missed bool) Fill {
	return Fill{
		ID: id, OdometerKm: odo, VolumeL: vol, TotalCost: vol * 102.86, Full: full,
		MissedPrevious: missed, StationID: station, Mode: "mixed", FuelGrade: "PETROL",
		FilledAt: fmt.Sprintf("2026-01-01T00:00:%02dZ", int(odo)%60),
	}
}

func byID(rs []Result) map[string]Result {
	m := map[string]Result{}
	for _, r := range rs {
		m[r.ID] = r
	}
	return m
}

func near(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %v", name, want)
	}
	if math.Abs(*got-want) > 0.01 {
		t.Fatalf("%s: got %v, want %v", name, *got, want)
	}
}

func isNil(t *testing.T, name string, got *float64) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s: got %v, want nil", name, *got)
	}
}

// TrueTank: "full to full attributes mileage to previous station A when refilling at station B"
func TestFullToFull(t *testing.T) {
	r := byID(Compute([]Fill{
		fill("1", 10000, 30, "station-A", true, false),
		fill("2", 10540, 30, "station-B", true, false),
	}, baleno))
	isNil(t, "first km/L", r["1"].Kmpl)
	if !r["1"].ChainStart {
		t.Fatal("first full should start a chain")
	}
	near(t, "distance", r["2"].DistanceKm, 540)
	near(t, "km/L", r["2"].Kmpl, 18)
	near(t, "cost/km", r["2"].CostPerKm, 30*102.86/540)
	if r["2"].CreditStation != "station-A" || !r["2"].Credited {
		t.Fatalf("credit: %+v", r["2"])
	}
	near(t, "delta vs configured mixed baseline", r["2"].DeltaPct, 0)
}

// TrueTank: "partial fill at same station accumulates volume and stays FQI eligible"
func TestPartialSameStation(t *testing.T) {
	r := byID(Compute([]Fill{
		fill("1", 10000, 28, "station-A", true, false),
		fill("2", 10200, 10, "station-A", false, false),
		fill("3", 10540, 20, "station-B", true, false),
	}, baleno))
	isNil(t, "partial km/L", r["2"].Kmpl)
	near(t, "km/L over pot", r["3"].Kmpl, 18) // 540 / (10 + 20)
	near(t, "tank litres", r["3"].TankLitres, 30)
	near(t, "cost/km includes pot", r["3"].CostPerKm, 30*102.86/540)
	if !r["3"].Credited || r["3"].CreditStation != "station-A" {
		t.Fatalf("should be credited to A: %+v", r["3"])
	}
}

// TrueTank: "partial fill from different station computes personal mileage but blocks attribution"
func TestMixedBunkPartials(t *testing.T) {
	r := byID(Compute([]Fill{
		fill("1", 10000, 28, "station-A", true, false),
		fill("2", 10250, 10, "station-C", false, false),
		fill("3", 10540, 20, "station-B", true, false),
	}, baleno))
	near(t, "km/L", r["3"].Kmpl, 18)
	if r["3"].CreditStation != "station-A" || r["3"].Credited {
		t.Fatalf("mixed partials must block credit: %+v", r["3"])
	}
	// An unknown-bunk partial also blocks credit.
	r = byID(Compute([]Fill{
		fill("1", 10000, 28, "station-A", true, false),
		fill("2", 10250, 10, "", false, false),
		fill("3", 10540, 20, "station-A", true, false),
	}, baleno))
	if r["3"].Credited {
		t.Fatal("unknown-bunk partial must block credit")
	}
}

// TrueTank: "missed previous resets odometer chain cleanly without corrupting subsequent tanks"
func TestMissedPrevious(t *testing.T) {
	r := byID(Compute([]Fill{
		fill("1", 10000, 28, "station-A", true, false),
		fill("2", 11200, 25, "station-B", true, true),
		fill("3", 11600, 20, "station-C", true, false),
	}, baleno))
	isNil(t, "missed full km/L", r["2"].Kmpl)
	if r["2"].Credited || !r["2"].ChainStart {
		t.Fatalf("missed full starts a chain, uncredited: %+v", r["2"])
	}
	near(t, "distance", r["3"].DistanceKm, 400)
	near(t, "km/L", r["3"].Kmpl, 20)
	if r["3"].CreditStation != "station-B" || !r["3"].Credited {
		t.Fatalf("credit to B: %+v", r["3"])
	}
}

// A missed partial keeps the chain broken until the next full, and its litres never
// leak into a later tank.
func TestMissedPartialKeepsChainBroken(t *testing.T) {
	r := byID(Compute([]Fill{
		fill("1", 10000, 30, "A", true, false),
		fill("2", 10300, 10, "A", false, true), // missed partial: chain broken
		fill("3", 10450, 5, "A", false, false), // still broken
		fill("4", 10700, 30, "A", true, false), // new chain starts here, no km/L
		fill("5", 11240, 30, "A", true, false),
	}, baleno))
	isNil(t, "full after broken chain", r["4"].Kmpl)
	if !r["4"].ChainStart {
		t.Fatal("full after a broken chain starts a new chain")
	}
	near(t, "next tank", r["5"].Kmpl, 18)
	near(t, "next tank litres (no leaked partials)", r["5"].TankLitres, 30)
}

func TestOdometerBackwardsStartsNewChain(t *testing.T) {
	fills := []Fill{
		fill("1", 10000, 30, "A", true, false),
		fill("2", 10540, 30, "A", true, false),
		fill("3", 10540, 20, "A", true, false), // same odometer: not above the last full
	}
	fills[2].FilledAt = "2026-02-01T00:00:00Z"
	r := byID(Compute(fills, baleno))
	isNil(t, "same-odo full", r["3"].Kmpl)
	if !r["3"].ChainStart {
		t.Fatal("same-odometer full must start a new chain")
	}
	// A typo'd odometer that sorts earlier simply lands earlier: sort is by odometer.
	r = byID(Compute([]Fill{
		fill("1", 10000, 30, "A", true, false),
		fill("2", 9500, 30, "A", true, false),
		fill("3", 10540, 30, "A", true, false),
	}, baleno))
	isNil(t, "lowest odo", r["2"].Kmpl)
	near(t, "10000 after 9500", r["1"].Kmpl, round2(500.0/30))
	near(t, "10540 after 10000", r["3"].Kmpl, 18)
}

func TestSortByOdometerThenTime(t *testing.T) {
	fills := []Fill{
		{ID: "b", OdometerKm: 200, FilledAt: "2026-01-02T00:00:00Z"},
		{ID: "a", OdometerKm: 100, FilledAt: "2026-01-05T00:00:00Z"},
		{ID: "c", OdometerKm: 200, FilledAt: "2026-01-01T00:00:00Z"},
	}
	SortFills(fills)
	if fills[0].ID != "a" || fills[1].ID != "c" || fills[2].ID != "b" {
		t.Fatalf("order: %v %v %v", fills[0].ID, fills[1].ID, fills[2].ID)
	}
}

// TrueTank FqiEngine.computeTrimmedMean.
func TestTrimmedMean(t *testing.T) {
	near(t, "<5 untrimmed", TrimmedMean([]float64{10, 20, 30, 40}), 25)
	// 5 values: trim max(1, floor(0.5)) = 1 each end -> mean(12,14,16)
	near(t, "5 trims 1", TrimmedMean([]float64{40, 12, 14, 16, 2}), 14)
	// 15 values: floor(1.5) = 1 each end
	vals := []float64{100, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 1}
	near(t, "15 trims 1", TrimmedMean(vals), 15)
	// 20 values: trim 2 each end
	v20 := make([]float64, 0, 20)
	for i := 1; i <= 20; i++ {
		v20 = append(v20, float64(i))
	}
	near(t, "20 trims 2", TrimmedMean(v20), 10.5)
	if TrimmedMean(nil) != nil {
		t.Fatal("empty → nil")
	}
}

// Baseline: same mode if 3+, else all modes if 3+, else the vehicle's configured value.
func TestBaselineFallbacks(t *testing.T) {
	odo := 10000.0
	var fills []Fill
	add := func(id string, dist, litres float64, mode string) {
		odo += dist
		f := fill(id, odo, litres, "A", true, false)
		f.Mode = mode
		fills = append(fills, f)
	}
	f0 := fill("0", odo, 30, "A", true, false)
	fills = append(fills, f0)
	add("1", 300, 20, "city")    // 15
	add("2", 320, 20, "city")    // 16
	add("3", 600, 30, "highway") // 20  -> baseline for this one: city configured 16? no: mode highway → configured 20
	add("4", 340, 20, "city")    // 17  -> only 2 city tanks before → all modes 3? no, only 3 tanks total before (15,16,20) → mean 17
	add("5", 360, 20, "city")    // 18  -> 3 city (15,16,17) → 16
	r := byID(Compute(fills, baleno))
	near(t, "1 configured city", r["1"].Baseline, 16)
	near(t, "3 configured highway", r["3"].Baseline, 20)
	near(t, "4 all-modes mean", r["4"].Baseline, 17)
	near(t, "5 same-mode mean", r["5"].Baseline, 16)
	near(t, "5 delta", r["5"].DeltaPct, 12.5)

	// No configured baseline and fewer than 3 tanks: nil.
	r = byID(Compute(fills[:3], Vehicle{FuelType: "petrol"}))
	if r["2"].Baseline != nil {
		t.Fatal("no baseline expected")
	}
	// Baseline() for the next tank uses everything so far.
	rs := Compute(fills, baleno)
	near(t, "next city baseline", Baseline(fills, rs, "city", baleno), 16.5) // mean(15,16,17,18)
}

// Baseline window: only the last 15 same-mode tanks count.
func TestBaselineWindow15(t *testing.T) {
	odo := 0.0
	fills := []Fill{fill("s", odo, 10, "A", true, false)}
	for i := 0; i < 20; i++ {
		kmpl := 30.0
		if i >= 5 {
			kmpl = 10
		}
		odo += kmpl * 10
		fills = append(fills, fill(fmt.Sprintf("t%02d", i), odo, 10, "A", true, false))
	}
	rs := Compute(fills, baleno)
	near(t, "window", Baseline(fills, rs, "mixed", baleno), 10)
}

func TestDropAlertOnlyWhenCredited(t *testing.T) {
	// configured mixed baseline 18; 15 km/L is −16.7%.
	r := byID(Compute([]Fill{
		fill("1", 10000, 30, "A", true, false),
		fill("2", 10450, 30, "B", true, false),
	}, baleno))
	near(t, "delta", r["2"].DeltaPct, -16.67)
	if !r["2"].DropAlert {
		t.Fatal("drop alert expected on credited tank")
	}
	// Same drop, unknown previous bunk → not credited → no alert.
	r = byID(Compute([]Fill{
		fill("1", 10000, 30, "", true, false),
		fill("2", 10450, 30, "B", true, false),
	}, baleno))
	if r["2"].DropAlert {
		t.Fatal("no alert without a credited bunk")
	}
	// −9% is under the trigger.
	r = byID(Compute([]Fill{
		fill("1", 10000, 30, "A", true, false),
		fill("2", 10491.4, 30, "A", true, false),
	}, baleno))
	if r["2"].DropAlert {
		t.Fatalf("−9%% must not alert: %v", *r["2"].DeltaPct)
	}
}

// TrueTank AnomalyEngineTest: BIS BS-VI density ranges.
func TestDensity(t *testing.T) {
	cases := []struct {
		fuel string
		d    float64
		bad  bool
	}{
		{"XP95", 748.5, false},
		{"PETROL", 705, true},
		{"DIESEL", 828, false},
		{"HSD", 856, true},
		{"CNG", 700, false},
		{"petrol", 720, false},
		{"petrol", 775, false},
		{"diesel", 809.9, true},
	}
	for _, c := range cases {
		got := DensityAlert(c.fuel, &c.d) != ""
		if got != c.bad {
			t.Errorf("%s %v: alert=%v want %v", c.fuel, c.d, got, c.bad)
		}
	}
	if DensityAlert("petrol", nil) != "" {
		t.Fatal("nil density → no alert")
	}
	// Fill-level: a diesel grade on the fill wins over the vehicle's petrol fuel type.
	d := 830.0
	f := fill("1", 100, 10, "A", true, false)
	f.FuelGrade, f.Density = "DIESEL", &d
	if r := Compute([]Fill{f}, baleno); r[0].DensityAlert != "" {
		t.Fatalf("diesel grade in range: %q", r[0].DensityAlert)
	}
	f.FuelGrade = "XP95"
	if r := Compute([]Fill{f}, baleno); r[0].DensityAlert == "" {
		t.Fatal("830 on petrol must alert")
	}
}
