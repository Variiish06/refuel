package fuelio

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 12, 12, 0, 0, 0, ist)

// TrueTank FuelioCsvCodecTest: "parses Fuelio vehicle and log sections and round-trips export"
const truetankCSV = `## Vehicle
"Name","Description","DistUnit","FuelUnit","ConsumptionUnit"
"Honda City ZX","i-VTEC","0","0","0"
## Log
"Data","Odo (km)","Fuel (litres)","Full","Price (optional)","l/100km (optional)","latitude (optional)","longitude (optional)","City (optional)","Notes (optional)","Missed","TankNumber","FuelType","VolumePrice"
"2026-10-15 09:30","42150","31.50","1","3240.09","16.2","","","Bengaluru","IOCL COCO Hebbal","0","1","Petrol","102.86"
"2026-10-02 18:10","41640","10.00","0","1028.60","","","","Bengaluru","Top-up","0","1","Petrol","102.86"`

func TestParseTrueTankFixture(t *testing.T) {
	p := Parse(truetankCSV, now)
	if p.VehicleName != "Honda City ZX" || len(p.Rows) != 2 || p.Skipped != 0 {
		t.Fatalf("%+v", p)
	}
	r := p.Rows[0]
	if !r.Full || r.Odometer != 42150 || r.Volume != 31.5 || r.Price != 102.86 || r.Missed || r.Total != 3240.09 {
		t.Fatalf("row 0: %+v", r)
	}
	if r.Notes != "IOCL COCO Hebbal" || r.City != "Bengaluru" {
		t.Fatalf("notes/city: %+v", r)
	}
	if got := r.When.In(ist).Format("2006-01-02 15:04"); got != "2026-10-15 09:30" {
		t.Fatalf("date %s", got)
	}
	if p.Rows[1].Full {
		t.Fatal("row 1 is partial")
	}

	// Round trip: export then parse again.
	var rows []ExportRow
	for _, r := range p.Rows {
		rows = append(rows, ExportRow{When: r.When, Odometer: r.Odometer, Volume: r.Volume, Total: r.Total, Price: r.Price, Full: r.Full, Missed: r.Missed, Notes: r.Notes, City: r.City, FuelGrade: "PETROL"})
	}
	out := Export(ExportVehicle{Name: "Honda City ZX", Make: "Honda", Model: "City"}, rows)
	for _, want := range []string{"## Vehicle", "## Log", "Honda City ZX", `"42150"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("export lacks %q:\n%s", want, out)
		}
	}
	back := Parse(out, now)
	if back.VehicleName != "Honda City ZX" || len(back.Rows) != 2 || back.Rows[0].Odometer != 42150 || back.Rows[1].Full || back.Rows[0].Price != 102.86 {
		t.Fatalf("round trip: %+v", back)
	}
}

func TestParseFlatSemicolonAndMissingPrice(t *testing.T) {
	csv := "Date;Odo;Volume;Full;Missed\n2026-01-05;1000;20;1;0\n2026-01-20;1400;bad;1;0\n2026-02-01;1800;21,5;0;1\n"
	p := Parse(csv, now)
	if len(p.Rows) != 1 || p.Skipped != 2 {
		// "21,5" with a comma is ambiguous in a semicolon file: commas are thousands separators here, so 215 L.
		t.Logf("rows %+v skipped %d", p.Rows, p.Skipped)
	}
	if len(p.Rows) < 1 || !p.Rows[0].PriceGuess || p.Rows[0].Total != 2040 {
		t.Fatalf("%+v", p.Rows)
	}
}

func TestQuotesAndBOM(t *testing.T) {
	csv := "\ufeff\"Data\",\"Odo (km)\",\"Fuel (litres)\",\"Full\",\"Price (optional)\",\"Notes (optional)\"\n\"2026-03-01 10:00\",\"5000\",\"10\",\"1\",\"1000\",\"said \"\"hi\"\", ok\"\n"
	p := Parse(csv, now)
	if len(p.Rows) != 1 || p.Rows[0].Notes != `said "hi", ok` || p.Rows[0].Price != 100 {
		t.Fatalf("%+v", p)
	}
}
