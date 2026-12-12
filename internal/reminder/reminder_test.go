package reminder

import "testing"

func s(v string) *string   { return &v }
func f(v float64) *float64 { return &v }

func TestDue(t *testing.T) {
	exps := []Expense{
		{ID: "old-service", VehicleID: "v", Category: "service", SpentOn: "2026-01-01", NextDueDate: s("2026-12-15")},
		{ID: "new-service", VehicleID: "v", Category: "service", SpentOn: "2026-06-01", NextDueDate: s("2027-06-01"), NextDueKm: f(20400)},
		{ID: "ins", VehicleID: "v", Category: "insurance", SpentOn: "2025-12-20", NextDueDate: s("2026-12-20")},
		{ID: "puc", VehicleID: "v", Category: "puc", SpentOn: "2026-06-01", NextDueDate: s("2026-12-01")},
		{ID: "tyres", VehicleID: "v", Category: "tyres", SpentOn: "2026-01-01", NextDueKm: f(40000)},
		{ID: "none", VehicleID: "v", Category: "fastag", SpentOn: "2026-12-01"},
	}
	got := Due(exps, map[string]float64{"v": 20000}, "2026-12-12")
	ids := []string{}
	for _, r := range got {
		ids = append(ids, r.ExpenseID)
	}
	// puc overdue (−11 d), insurance in 8 d, service in 400 km (≈11 d); old service superseded; tyres far.
	want := []string{"puc", "ins", "new-service"}
	if len(ids) != len(want) {
		t.Fatalf("%v", ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("%v, want %v", ids, want)
		}
	}
	if !got[0].Overdue || *got[0].DaysLeft != -11 || got[0].Title != "PUC renewal" {
		t.Fatalf("%+v", got[0])
	}
	if *got[2].KmLeft != 400 || got[2].Overdue {
		t.Fatalf("%+v", got[2])
	}
}

func TestKmOverdueAndNoOdometer(t *testing.T) {
	exps := []Expense{{ID: "a", VehicleID: "v", Category: "service", SpentOn: "2026-01-01", NextDueKm: f(10000)}}
	if got := Due(exps, map[string]float64{"v": 10250}, "2026-12-12"); len(got) != 1 || !got[0].Overdue || *got[0].KmLeft != -250 {
		t.Fatalf("%+v", got)
	}
	if got := Due(exps, map[string]float64{}, "2026-12-12"); len(got) != 0 {
		t.Fatal("no odometer, no km reminder")
	}
}
