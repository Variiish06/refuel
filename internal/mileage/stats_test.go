package mileage

import "testing"

func dated(id string, day string, odo, vol, price float64, station string, full bool) Dated {
	return Dated{Fill: Fill{ID: id, FilledAt: day + "T09:00:00Z", OdometerKm: odo, VolumeL: vol, TotalCost: vol * price,
		Full: full, StationID: station, Mode: "mixed", FuelGrade: "PETROL"}, Day: day, Month: day[:7], Price: price}
}

func engineOf(ds []Dated) []Fill {
	var out []Fill
	for _, d := range ds {
		out = append(out, d.Fill)
	}
	return out
}

func TestSummarizeAndBunks(t *testing.T) {
	fills := []Dated{
		dated("1", "2026-10-01", 10000, 30, 100, "A", true),
		dated("2", "2026-10-20", 10540, 30, 100, "A", true), // 18 (credited to A)
		dated("3", "2026-11-05", 10840, 10, 102, "B", false),
		dated("4", "2026-11-25", 11080, 20, 102, "B", true), // 540/30 = 18, credited to A? partial from B ≠ A → not credited
		dated("5", "2026-12-03", 11530, 30, 103, "B", true), // 15 → credited to B; baseline: 2 tanks → configured 18 → −16.7% drop
		dated("6", "2026-12-10", 11650, 10, 103, "A", false),
	}
	rs := Compute(engineOf(fills), baleno)
	s := Summarize(fills, rs, "2026-12", baleno)
	near(t, "last", s.LastKmpl, 15)
	if !s.LastDrop || s.LastFillID != "5" {
		t.Fatalf("last drop: %+v", s)
	}
	near(t, "avg5 distance-weighted", s.Avg5Kmpl, round2(1530.0/90))
	if s.MonthSpend != round2(30*103+10*103) || s.MonthFills != 2 || s.MonthLitres != 40 {
		t.Fatalf("month: %+v", s)
	}
	if s.PrevMonthSpend != round2(30*102) {
		t.Fatalf("prev month: %v", s.PrevMonthSpend)
	}
	near(t, "last odo", s.LastOdometer, 11650)
	near(t, "last price", s.LastPrice, 103)
	near(t, "cost/km", s.CostPerKm, round2((3000+1020+2040+3090)/1530.0))

	bs := Bunks(fills, rs, ptr(18))
	if len(bs) != 2 || bs[0].StationID != "A" || bs[1].StationID != "B" {
		t.Fatalf("rank: %+v", bs)
	}
	near(t, "A kmpl", bs[0].Kmpl, 18)
	near(t, "B kmpl", bs[1].Kmpl, 15)
	near(t, "B delta", bs[1].DeltaPct, -16.67)
	if bs[0].Tanks != 1 || bs[1].Tanks != 1 || bs[1].Drops != 1 || bs[0].Fills != 3 {
		t.Fatalf("counts: %+v %+v", bs[0], bs[1])
	}

	se := BuildSeries(fills, rs, []MonthlyExpense{{Month: "2026-11", Cost: 500}}, "2026-12", 3)
	if len(se.Kmpl) != 3 || len(se.Months) != 3 || se.Months[0].Month != "2026-10" || se.Months[1].Expenses != 500 || len(se.Rate) != 6 {
		t.Fatalf("series: %+v", se)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	s := Summarize(nil, nil, "2026-12", baleno)
	if s.LastKmpl != nil || s.Avg5Kmpl != nil || s.FillCount != 0 {
		t.Fatalf("%+v", s)
	}
	near(t, "configured baseline", s.Baseline, 18)
}
