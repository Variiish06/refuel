package receipt

import (
	"math"
	"testing"
	"time"
)

// now is inside the fixtures' plausible date window (TrueTank receipts are dated Nov 2026).
var now = time.Date(2026, 12, 12, 12, 0, 0, 0, ist)

func L(text string, l, t, r, b float64) Line {
	return Line{Text: text, Left: l, Top: t, Right: r, Bottom: b}
}

func eq(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: nil, want %v", name, want)
	}
	if math.Abs(*got-want) > 0.01 {
		t.Fatalf("%s: %v, want %v", name, *got, want)
	}
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// TrueTank: "spatial row grouping stitches split thermal columns and parses Indian comma totals"
func TestIOCLSpatialRowsAndCommaTotal(t *testing.T) {
	r := Parse([]Line{
		L("INDIAN OIL CORPORATION LTD", 20, 10, 380, 30),
		L("COCO HEBBAL RING ROAD", 25, 36, 360, 56),
		L("DATE: 28/11/2026", 20, 70, 180, 88),
		L("TIME: 08:15:22", 220, 72, 380, 90),
		L("PRODUCT :", 20, 100, 130, 120),
		L("XP95", 240, 101, 320, 121),
		L("RATE/LTR", 20, 130, 140, 150),
		L("109.90", 250, 132, 340, 152),
		L("VOLUME(L)", 20, 160, 150, 180),
		L("13.19", 255, 161, 340, 181),
		L("TOTAL AMOUNT", 20, 190, 170, 210),
		L("1,450.00", 240, 192, 350, 212),
		L("DENSITY KG/M3", 20, 220, 180, 240),
		L("746.8", 255, 221, 340, 241),
	}, now)
	if str(r.Brand.Value) != "IOCL" || str(r.Grade.Value) != "XP95" {
		t.Fatalf("brand/grade: %s %s", str(r.Brand.Value), str(r.Grade.Value))
	}
	eq(t, "rate", r.Rate.Value, 109.90)
	eq(t, "volume", r.Volume.Value, 13.19)
	eq(t, "total", r.Total.Value, 1450.00)
	eq(t, "density", r.Density.Value, 746.8)
	if r.Confidence != TriadHigh || r.Volume.Confidence != High || r.Total.Confidence != High {
		t.Fatalf("confidence: %s %+v", r.Confidence, r.Volume)
	}
	if str(r.FilledAt.Value) != "2026-11-28T08:15" {
		t.Fatalf("date: %s (%s)", str(r.FilledAt.Value), r.DateRaw)
	}
	if len(r.Rows) != 8 || r.Rows[2] != "DATE: 28/11/2026  TIME: 08:15:22" {
		t.Fatalf("rows: %q", r.Rows)
	}
	if str(r.StationName.Value) != "INDIAN OIL CORPORATION LTD" {
		t.Fatalf("station: %s", str(r.StationName.Value))
	}
}

// TrueTank: "parses BPCL Speed high-value comma receipt and derives missing volume"
func TestBPCLDerivesVolume(t *testing.T) {
	r := Parse([]Line{
		L("BHARAT PETROLEUM CORP LTD", 10, 10, 350, 30),
		L("FUEL: SPEED", 10, 40, 180, 60),
		L("PRICE : 109.90", 10, 70, 200, 90),
		L("NET AMT : 4,396.00", 10, 100, 260, 120),
	}, now)
	if str(r.Brand.Value) != "BPCL" || str(r.Grade.Value) != "SPEED" {
		t.Fatal("brand/grade")
	}
	eq(t, "total", r.Total.Value, 4396)
	eq(t, "volume", r.Volume.Value, 40)
	if r.Confidence != TriadMedium || r.Derived != "volume" {
		t.Fatalf("%s %s", r.Confidence, r.Derived)
	}
	// The derived field is the weak one and says why; the read ones are medium.
	if r.Volume.Confidence != Low || r.Volume.Note == "" || r.Total.Confidence != Medium {
		t.Fatalf("field confidences: %+v %+v", r.Volume, r.Total)
	}
}

// TrueTank: "cross validation solver recovers dropped decimal in OCR rate"
func TestShellDroppedDecimal(t *testing.T) {
	r := Parse([]Line{
		L("SHELL V-POWER", 10, 10, 200, 30),
		L("QTY : 20.00 L", 10, 40, 200, 60),
		L("RATE : 9650", 10, 70, 200, 90),
		L("SALE : 1,930.00", 10, 100, 200, 120),
	}, now)
	if str(r.Brand.Value) != "SHELL" || str(r.Grade.Value) != "V-POWER" {
		t.Fatal("brand/grade")
	}
	eq(t, "total", r.Total.Value, 1930)
	eq(t, "rate derived", r.Rate.Value, 96.50) // 9650 is outside the rate range, so rate is derived

	s := SolveTriad(f(188.0), f(102.86), f(1933.77))
	if s.Confidence != TriadNeeds || s.Corrected != "volume" {
		t.Fatalf("%+v", s)
	}
	eq(t, "suggested", s.Suggested, 18.80)
}

// TrueTank: the HPCL receipt from the multi-snap test (receipt part).
func TestHPCLReceipt(t *testing.T) {
	r := Parse([]Line{
		L("HPCL COCO JAYANAGAR", 10, 10, 300, 30),
		L("MS PETROL", 10, 40, 200, 60),
		L("RATE 102.86", 10, 70, 200, 90),
		L("VOL 25.00", 10, 100, 200, 120),
		L("AMT 2,571.50", 10, 130, 200, 150),
	}, now)
	if str(r.Brand.Value) != "HPCL" || str(r.Grade.Value) != "PETROL" || str(r.StationName.Value) != "HPCL COCO JAYANAGAR" {
		t.Fatalf("%s %s %s", str(r.Brand.Value), str(r.Grade.Value), str(r.StationName.Value))
	}
	eq(t, "vol", r.Volume.Value, 25)
	eq(t, "rate", r.Rate.Value, 102.86)
	eq(t, "total", r.Total.Value, 2571.50)
	if r.Confidence != TriadHigh {
		t.Fatal(r.Confidence)
	}
}

func f(v float64) *float64 { return &v }

func TestSolveTriad(t *testing.T) {
	// all agree within ₹1.50
	if s := SolveTriad(f(13.19), f(109.90), f(1450)); s.Confidence != TriadHigh {
		t.Fatal(s.Confidence)
	}
	// one misread digit in the total (1,950.00 vs 1,450.00 → 2 digits apart? 1950.00 vs 1449.58)
	s := SolveTriad(f(13.19), f(109.90), f(1449.88))
	if s.Confidence != TriadHigh {
		t.Fatalf("within tolerance: %+v", s)
	}
	// dropped decimal in the rate, within range: 1028.6 → 102.86
	s = SolveTriad(f(25), f(1028.6), f(2571.5))
	if s.Corrected != "rate" {
		t.Fatalf("rate: %+v", s)
	}
	eq(t, "rate fixed", s.Rate, 102.86)
	// a single misread digit is tried on the rate first (TrueTank's order): 102.86 → 106.86
	s = SolveTriad(f(25), f(102.86), f(2671.5))
	if s.Corrected != "rate" {
		t.Fatalf("digit: %+v", s)
	}
	// a misplaced decimal in the total: 2,571.50 read as 25,715.0
	s = SolveTriad(f(25), f(102.86), f(25715))
	if s.Corrected != "total" {
		t.Fatalf("total: %+v", s)
	}
	eq(t, "total fixed", s.Total, 2571.5)
	// nothing fixes it: flag total, suggest V×R
	s = SolveTriad(f(25), f(102.86), f(9999))
	if s.Confidence != TriadNeeds || s.Corrected != "total" {
		t.Fatalf("%+v", s)
	}
	eq(t, "suggest", s.Suggested, 2571.5)
	eq(t, "kept total", s.Total, 9999)
	// two missing
	if s = SolveTriad(f(25), nil, nil); s.Confidence != TriadLow || s.Volume == nil || s.Total != nil {
		t.Fatalf("%+v", s)
	}
	// derive total, derive rate
	s = SolveTriad(f(25), f(102.86), nil)
	eq(t, "derived total", s.Total, 2571.5)
	s = SolveTriad(f(25), nil, f(2571.5))
	eq(t, "derived rate", s.Rate, 102.86)
}

func TestFieldConfidenceAndNotes(t *testing.T) {
	r := ParseText("BPCL\nVOL 25.00\nRATE 102.86\nAMOUNT 25,715.0")
	if r.Corrected != "total" || r.Total.Confidence != Low || r.Total.Note == "" || r.Volume.Confidence != Medium {
		t.Fatalf("%+v / %+v", r.Total, r.Volume)
	}
	eq(t, "total", r.Total.Value, 2571.5)
}

// iPhone Live Text paste: one value per line, labels and values on separate lines.
func TestPasteLiveTextSplitLines(t *testing.T) {
	r := ParseText(`Jio-bp
Mobility Station Whitefield
Date 05-12-26 Time 19:42
Product
Petrol
Rate (Rs/Ltr)
104.21
Volume (Ltr)
28.75
Amount (Rs)
2,996.04
Density
748.2 kg/m3`)
	if str(r.Brand.Value) != "JIO_BP" || str(r.Grade.Value) != "PETROL" {
		t.Fatalf("brand %s grade %s", str(r.Brand.Value), str(r.Grade.Value))
	}
	eq(t, "rate", r.Rate.Value, 104.21)
	eq(t, "vol", r.Volume.Value, 28.75)
	eq(t, "total", r.Total.Value, 2996.04)
	eq(t, "density", r.Density.Value, 748.2)
	if r.Confidence != TriadHigh {
		t.Fatalf("%s", r.Confidence)
	}
	if str(r.FilledAt.Value) != "2026-12-05T19:42" || r.FilledAt.Confidence != Medium {
		t.Fatalf("date %s %s", str(r.FilledAt.Value), r.FilledAt.Confidence)
	}
}

func TestOCRNoiseAndRanges(t *testing.T) {
	// "1O2.86" with a letter O, "Rs." prefixes, density outside 650–900 ignored.
	r := ParseText("NAYARA ENERGY\nRATE Rs. 1O2.86\nQTY 1O.00\nTOTAL ₹ 1,028.60\nDENSITY 950.0")
	if str(r.Brand.Value) != "NAYARA" {
		t.Fatal("brand")
	}
	eq(t, "rate", r.Rate.Value, 102.86)
	eq(t, "qty", r.Volume.Value, 10)
	if r.Density.Value != nil {
		t.Fatal("950 is outside 650–900")
	}
	if r.Confidence != TriadHigh {
		t.Fatal(r.Confidence)
	}
}

func TestDates(t *testing.T) {
	cases := map[string]string{
		"DATE 28/11/2026 08:15": "2026-11-28T08:15",
		"Dt: 03-12-26 18:05:44": "2026-12-03T18:05",
		"28.11.2026":            "2026-11-28T12:00",
	}
	for in, want := range cases {
		r := ParseText(in + "\nAMT 100")
		if got := str(r.FilledAt.Value); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
	// Implausible: 2 years old → low confidence with a note.
	r := ParseText("DATE 01/01/2024 10:00")
	if r.FilledAt.Confidence != Low || r.FilledAt.Note == "" {
		t.Fatalf("%+v", r.FilledAt)
	}
	// Invalid calendar date → no value.
	if r := ParseText("DATE 31/02/2026"); r.FilledAt.Value != nil {
		t.Fatal("31 Feb")
	}
}

func TestBrands(t *testing.T) {
	for in, want := range map[string]string{
		"IndianOil": "IOCL", "HINDUSTAN PETROLEUM CORP": "HPCL", "Reliance BP Mobility": "JIO_BP",
		"ESSAR OIL": "NAYARA", "SHELL INDIA": "SHELL", "Some Fuels": "",
	} {
		if got := detectBrand(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}

func TestEmpty(t *testing.T) {
	r := ParseText("")
	if r.Confidence != TriadLow || r.Volume.Value != nil || r.Rows == nil {
		t.Fatalf("%+v", r)
	}
}

// Tesseract output from testdata/receipt-iocl.png (rendered receipt, photo-like lighting).
func TestTesseractOutputWithEdgeNoise(t *testing.T) {
	r := ParseText(`| INDIAN OIL CORPORATION LTD
s COCO HEBBAL RING ROAD
| BENGALURU 560024
RECEIPT NO : 004512
DATE: 08/12/2026 TIME: 08:41:09
' NOZZLE NO : 3
| PRODUCT : XP95
| RATE/LTR : 110.62
| VOLUME(L) : 27.12
| AMOUNT : 3,000.01
| DENSITY : 748.3 KG/M3
VEHICLE NO: KA®3MX1234
THANK YOU. VISIT AGAIN ;`)
	eq(t, "vol", r.Volume.Value, 27.12)
	eq(t, "rate", r.Rate.Value, 110.62)
	eq(t, "total", r.Total.Value, 3000.01)
	eq(t, "density", r.Density.Value, 748.3)
	if r.Confidence != TriadHigh || str(r.StationName.Value) != "INDIAN OIL CORPORATION LTD" || str(r.FilledAt.Value) != "2026-12-08T08:41" {
		t.Fatalf("%s %q %s", r.Confidence, str(r.StationName.Value), str(r.FilledAt.Value))
	}
}
