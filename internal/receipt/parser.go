// Package receipt reads Indian fuel receipts (IOCL, BPCL, HPCL, Shell, Jio-bp, Nayara) from
// OCR lines or pasted text. Ported from TrueTank's ReceiptParser
// (android-app/.../domain/ocr/ReceiptParser.kt): spatial row rebuild, labelled-number
// extraction with Indian comma totals, brand/grade/date/density, and the 2-of-3
// litres × rate = total solver with single-field recovery.
//
// One entry point for both paths: Parse(lines) (OCR, with boxes) and ParseText(text).
package receipt

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Line is one OCR text line with its bounding box (pixels). For pasted text, boxes are
// synthetic (one row per line).
type Line struct {
	Text                     string
	Left, Top, Right, Bottom float64
}

func (l Line) centerY() float64 { return (l.Top + l.Bottom) / 2 }
func (l Line) height() float64  { return l.Bottom - l.Top }

type Confidence string

const (
	High   Confidence = "high"
	Medium Confidence = "medium"
	Low    Confidence = "low"
)

// Field is one parsed value and how sure the parser is. Note explains weak fields.
type Field[T any] struct {
	Value      *T         `json:"value"`
	Confidence Confidence `json:"confidence"`
	Note       string     `json:"note,omitempty"`
}

// Overall confidence of the litres/rate/total triad (TrueTank's ParseConfidence).
const (
	TriadHigh   = "high"               // all three present and |V×R − T| ≤ ₹1.50
	TriadNeeds  = "needs_confirmation" // a field was corrected or disagrees
	TriadMedium = "medium"             // one missing, derived from the other two
	TriadLow    = "low"                // fewer than two found
)

type Result struct {
	Volume      Field[float64] `json:"volume_l"`
	Rate        Field[float64] `json:"price_per_l"`
	Total       Field[float64] `json:"total_cost"`
	Density     Field[float64] `json:"density"`
	FilledAt    Field[string]  `json:"filled_at"` // "2006-01-02T15:04" IST wall clock
	Brand       Field[string]  `json:"brand"`     // IOCL | BPCL | HPCL | SHELL | JIO_BP | NAYARA
	StationName Field[string]  `json:"station_name"`
	Grade       Field[string]  `json:"fuel_grade"`
	Confidence  string         `json:"confidence"`
	Derived     string         `json:"derived_field,omitempty"`   // volume | rate | total
	Corrected   string         `json:"corrected_field,omitempty"` // volume | rate | total
	Suggested   *float64       `json:"suggested_value,omitempty"`
	DeltaINR    *float64       `json:"delta_inr,omitempty"`
	DateRaw     string         `json:"date_raw,omitempty"`
	Rows        []string       `json:"rows"`
}

const ToleranceINR = 1.50

// Value ranges (TrueTank's, density narrowed to the spec's 650–900).
const (
	volMin, volMax     = 0.2, 500.0
	rateMin, rateMax   = 40.0, 250.0
	totalMin, totalMax = 20.0, 100000.0
	densMin, densMax   = 650.0, 900.0
)

var (
	volumeLabel  = regexp.MustCompile(`(?i)\b(VOL(?:UME)?|QTY|QUANTITY|LITRE?S?|LTRS?|DELIVERED)\b`)
	rateLabel    = regexp.MustCompile(`(?i)\b(RATE(?:\s*/\s*L(?:TR)?)?|PRICE|RS\s*/\s*L(?:TR)?|UNIT\s*PRICE)\b`)
	totalLabel   = regexp.MustCompile(`(?i)\b(NET\s*AMT|AMOUNT|AMT|SALE|TOTAL)\b`)
	densityLabel = regexp.MustCompile(`(?i)\b(DENS(?:ITY)?|KG\s*/\s*M3)\b`)
	densityValue = regexp.MustCompile(`(\d{3}(?:\.\d{1,2})?)`)
	numberToken  = regexp.MustCompile(`\d{1,3}(?:,\d{2,3})+(?:\.\d{1,3})?|\d+(?:\.\d{1,3})?`)
	dateRe       = regexp.MustCompile(`\b(\d{1,2})[/.-](\d{1,2})[/.-](\d{2,4})\b`)
	timeRe       = regexp.MustCompile(`\b(\d{1,2}):(\d{2})(?::(\d{2}))?\b`)
	// OCR noise inside numbers: "1O2.86", "l02.86", "S0.00".
	digitish = regexp.MustCompile(`\b[0-9OoIlS,.]*[0-9][0-9OoIlS,.]*\b`)
)

// ReconstructRows groups lines into rows by vertical centre (|Δy| < 0.6 × avg height)
// and joins each row left to right (TrueTank reconstructRows).
func ReconstructRows(lines []Line) []string {
	var ls []Line
	for _, l := range lines {
		if strings.TrimSpace(l.Text) != "" {
			ls = append(ls, l)
		}
	}
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].centerY() < ls[j].centerY() })
	var rows [][]Line
	for _, l := range ls {
		if len(rows) == 0 {
			rows = append(rows, []Line{l})
			continue
		}
		cur := rows[len(rows)-1]
		var sy, sh float64
		for _, c := range cur {
			sy += c.centerY()
			sh += c.height()
		}
		avgY := sy / float64(len(cur))
		avgH := math.Max(1, (sh/float64(len(cur))+l.height())/2)
		if math.Abs(l.centerY()-avgY) < 0.6*avgH {
			rows[len(rows)-1] = append(cur, l)
		} else {
			rows = append(rows, []Line{l})
		}
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		sort.SliceStable(row, func(i, j int) bool { return row[i].Left < row[j].Left })
		parts := make([]string, len(row))
		for i, c := range row {
			parts[i] = strings.TrimSpace(c.Text)
		}
		out = append(out, strings.Join(parts, "  "))
	}
	return out
}

// ParseText parses pasted text (e.g. iPhone Live Text): one row per line.
func ParseText(text string) Result {
	var lines []Line
	y := 0.0
	for _, s := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		lines = append(lines, Line{Text: s, Left: 0, Top: y, Right: 100, Bottom: y + 10})
		y += 20
	}
	return Parse(lines, time.Now())
}

// Parse runs the full receipt parse. now bounds plausible dates.
func Parse(lines []Line, now time.Time) Result {
	rows := ReconstructRows(lines)
	for i := range rows {
		rows[i] = cleanRow(rows[i])
	}
	joined := strings.Join(rows, "\n")
	r := Result{Rows: rows}
	if r.Rows == nil {
		r.Rows = []string{}
	}

	if b := detectBrand(joined); b != "" {
		r.Brand = Field[string]{Value: &b, Confidence: Medium}
	} else {
		r.Brand.Confidence = Low
	}
	if n := stationName(rows, r.Brand.Value); n != "" {
		r.StationName = Field[string]{Value: &n, Confidence: Medium}
	} else {
		r.StationName.Confidence = Low
	}
	if g := fuelGrade(joined); g != "" {
		r.Grade = Field[string]{Value: &g, Confidence: Medium}
	} else {
		r.Grade.Confidence = Low
	}
	r.FilledAt, r.DateRaw = dateTime(joined, now)
	if d := extractDensity(rows); d != nil {
		r.Density = Field[float64]{Value: d, Confidence: Medium}
	} else {
		r.Density.Confidence = Low
	}

	vol := labeledNumber(rows, volumeLabel, volMin, volMax, true)
	rate := labeledNumber(rows, rateLabel, rateMin, rateMax, false)
	total := labeledNumber(rows, totalLabel, totalMin, totalMax, false)
	applyTriad(&r, SolveTriad(vol, rate, total), vol, rate, total)
	return r
}

// cleanRow fixes common OCR confusions inside number-like tokens and drops "Rs."/"₹".
func cleanRow(s string) string {
	s = strings.NewReplacer("₹", " ", "Rs.", " ", "RS.", " ", "INR", " ").Replace(s)
	// Receipt edges and shadows come out as stray marks at the ends of rows.
	s = strings.Trim(s, " |'`\";~_")
	return digitish.ReplaceAllStringFunc(s, func(tok string) string {
		if !strings.ContainsAny(tok, "OoIlS") {
			return tok
		}
		// Only when the token is mostly digits already (avoid touching words like "SO").
		d := 0
		for _, c := range tok {
			if c >= '0' && c <= '9' {
				d++
			}
		}
		if d*2 < len(tok) {
			return tok
		}
		return strings.NewReplacer("O", "0", "o", "0", "I", "1", "l", "1", "S", "5").Replace(tok)
	})
}

func ParseIndianNumber(tok string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(tok, ",", "")), 64)
	return f, err == nil
}

func numbersIn(s string, lo, hi float64) []float64 {
	s = dateRe.ReplaceAllString(s, " ")
	s = timeRe.ReplaceAllString(s, " ")
	var out []float64
	for _, m := range numberToken.FindAllString(s, -1) {
		if v, ok := ParseIndianNumber(m); ok && v >= lo && v <= hi {
			out = append(out, v)
		}
	}
	return out
}

// labeledNumber: the last in-range number after the label on its row, else any on the
// row, else the first in-range number on the next row (TrueTank extractLabeledNumber).
// notAfterSlash skips label matches preceded by "/" (so RATE/LTR isn't a volume label).
func labeledNumber(rows []string, label *regexp.Regexp, lo, hi float64, notAfterSlash bool) *float64 {
	for i, row := range rows {
		var loc []int
		for _, m := range label.FindAllStringIndex(row, -1) {
			if notAfterSlash && m[0] > 0 && strings.TrimRight(row[:m[0]], " ")[len(strings.TrimRight(row[:m[0]], " "))-1:] == "/" {
				continue
			}
			loc = m
			break
		}
		if loc == nil {
			continue
		}
		if c := numbersIn(row[loc[1]:], lo, hi); len(c) > 0 {
			return &c[len(c)-1]
		}
		if c := numbersIn(row, lo, hi); len(c) > 0 {
			return &c[len(c)-1]
		}
		if i+1 < len(rows) {
			if c := numbersIn(rows[i+1], lo, hi); len(c) > 0 {
				return &c[0]
			}
		}
	}
	return nil
}

func extractDensity(rows []string) *float64 {
	for _, row := range rows {
		if !densityLabel.MatchString(row) {
			continue
		}
		clean := strings.NewReplacer("KG/M3", " ", "kg/m3", " ", "Kg/M3", " ").Replace(row)
		for _, m := range densityValue.FindAllString(clean, -1) {
			if v, ok := ParseIndianNumber(m); ok && v >= densMin && v <= densMax {
				v = round2(v)
				return &v
			}
		}
	}
	return nil
}

func detectBrand(text string) string {
	u := strings.ToUpper(text)
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(u, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("INDIAN OIL", "INDIANOIL", "IOCL", "XP95", "XP100"):
		return "IOCL"
	case has("BHARAT PETROLEUM", "BPCL", "PURE FOR SURE"):
		return "BPCL"
	case has("HINDUSTAN PETROLEUM", "HPCL", "HP PETROL"):
		return "HPCL"
	case has("SHELL", "V-POWER"):
		return "SHELL"
	case has("JIO-BP", "JIO BP", "JIOBP", "RELIANCE"):
		return "JIO_BP"
	case has("NAYARA", "ESSAR"):
		return "NAYARA"
	}
	return ""
}

var stationWords = []string{"COCO", "FUEL", "PETROL", "FILLING", "SERVICE", "STATION", "INDIAN OIL", "BHARAT", "HINDUSTAN", "SHELL", "JIO", "NAYARA", "AUTOMOBILES", "AGENCIES", "ENTERPRISES"}

func stationName(rows []string, brand *string) string {
	for i, row := range rows {
		if i >= 4 {
			break
		}
		u := strings.ToUpper(row)
		for _, w := range stationWords {
			if strings.Contains(u, w) {
				n := strings.TrimSpace(row)
				if len(n) > 80 {
					n = n[:80]
				}
				return n
			}
		}
	}
	if brand != nil {
		return *brand
	}
	return ""
}

var grades = []struct {
	re    *regexp.Regexp
	grade string
}{
	{regexp.MustCompile(`\bXP\s*100\b`), "XP100"},
	{regexp.MustCompile(`\bXP\s*95\b`), "XP95"},
	{regexp.MustCompile(`\bSPEED\s*97\b`), "SPEED97"},
	{regexp.MustCompile(`\bSPEED\b`), "SPEED"},
	{regexp.MustCompile(`\bV[-\s]?POWER\b`), "V-POWER"},
	{regexp.MustCompile(`\bPOWER\s*95\b`), "POWER95"},
	{regexp.MustCompile(`\bPOWER\b`), "POWER"},
	{regexp.MustCompile(`\bCNG\b`), "CNG"},
	{regexp.MustCompile(`\b(DIESEL|HSD)\b`), "DIESEL"},
	{regexp.MustCompile(`\b(PETROL|MS|MOTOR\s+SPIRIT|UNLEADED)\b`), "PETROL"},
}

func fuelGrade(text string) string {
	u := strings.ToUpper(text)
	for _, g := range grades {
		if g.re.MatchString(u) {
			return g.grade
		}
	}
	return ""
}

var ist = func() *time.Location {
	l, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return time.FixedZone("IST", 19800)
	}
	return l
}()

// dateTime finds DD/MM/YYYY or DD-MM-YY (+ optional HH:MM[:SS]) as IST wall clock.
func dateTime(text string, now time.Time) (Field[string], string) {
	m := dateRe.FindStringSubmatch(text)
	if m == nil {
		return Field[string]{Confidence: Low}, ""
	}
	d, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	y, _ := strconv.Atoi(m[3])
	if y < 100 {
		y += 2000
	}
	if d < 1 || d > 31 || mo < 1 || mo > 12 {
		return Field[string]{Confidence: Low}, m[0]
	}
	hh, mm := 12, 0
	raw := m[0]
	conf := Medium
	if tm := timeRe.FindStringSubmatch(text); tm != nil {
		h, _ := strconv.Atoi(tm[1])
		mi, _ := strconv.Atoi(tm[2])
		if h < 24 && mi < 60 {
			hh, mm = h, mi
			raw += " " + tm[0]
		}
	} else {
		conf = Low
	}
	t := time.Date(y, time.Month(mo), d, hh, mm, 0, 0, ist)
	if t.Day() != d { // e.g. 31/02
		return Field[string]{Confidence: Low}, raw
	}
	note := ""
	nowIST := now.In(ist)
	if t.After(nowIST.Add(24*time.Hour)) || t.Before(nowIST.AddDate(-1, 0, 0)) {
		conf, note = Low, "The date on the receipt looks off. Check it."
	} else if conf == Low {
		note = "No time on the receipt; set to noon."
	}
	v := t.Format("2006-01-02T15:04")
	return Field[string]{Value: &v, Confidence: conf, Note: note}, raw
}

// ---- 2-of-3 solver (TrueTank solveTriad) ----

type Triad struct {
	Volume, Rate, Total *float64
	Confidence          string
	Derived, Corrected  string
	Suggested, Delta    *float64
}

func SolveTriad(volume, rate, total *float64) Triad {
	p := func(v float64) *float64 { v = round2(v); return &v }
	if volume != nil && rate != nil && total != nil {
		v, r, t := *volume, *rate, *total
		delta := math.Abs(v*r - t)
		if delta <= ToleranceINR {
			return Triad{Volume: p(v), Rate: p(r), Total: p(t), Confidence: TriadHigh, Delta: p(delta)}
		}
		if v > 0 {
			if rr, ok := tryRecover(r, t/v, rateMin, rateMax); ok && math.Abs(v*rr-t) <= ToleranceINR {
				return Triad{Volume: p(v), Rate: p(rr), Total: p(t), Confidence: TriadNeeds, Corrected: "rate", Suggested: p(rr), Delta: p(math.Abs(v*rr - t))}
			}
		}
		if r > 0 {
			if vv, ok := tryRecover(v, t/r, volMin, volMax); ok && math.Abs(vv*r-t) <= ToleranceINR {
				return Triad{Volume: p(vv), Rate: p(r), Total: p(t), Confidence: TriadNeeds, Corrected: "volume", Suggested: p(vv), Delta: p(math.Abs(vv*r - t))}
			}
		}
		if tt, ok := tryRecover(t, v*r, totalMin, totalMax); ok && math.Abs(v*r-tt) <= ToleranceINR {
			return Triad{Volume: p(v), Rate: p(r), Total: p(tt), Confidence: TriadNeeds, Corrected: "total", Suggested: p(tt), Delta: p(math.Abs(v*r - tt))}
		}
		// Nothing fixes it: flag the total with V × R as the suggestion.
		return Triad{Volume: p(v), Rate: p(r), Total: p(t), Confidence: TriadNeeds, Corrected: "total", Suggested: p(v * r), Delta: p(delta)}
	}
	switch {
	case volume != nil && rate != nil && *volume > 0 && *rate > 0:
		return Triad{Volume: p(*volume), Rate: p(*rate), Total: p(*volume * *rate), Confidence: TriadMedium, Derived: "total", Delta: p(0)}
	case total != nil && rate != nil && *rate > 0:
		return Triad{Volume: p(*total / *rate), Rate: p(*rate), Total: p(*total), Confidence: TriadMedium, Derived: "volume", Delta: p(0)}
	case total != nil && volume != nil && *volume > 0:
		return Triad{Volume: p(*volume), Rate: p(*total / *volume), Total: p(*total), Confidence: TriadMedium, Derived: "rate", Delta: p(0)}
	}
	t := Triad{Confidence: TriadLow}
	if volume != nil {
		t.Volume = p(*volume)
	}
	if rate != nil {
		t.Rate = p(*rate)
	}
	if total != nil {
		t.Total = p(*total)
	}
	return t
}

// tryRecover fixes a dropped decimal point (9650 → 96.50) or one or two misread digits.
func tryRecover(raw, expected, lo, hi float64) (float64, bool) {
	if expected < lo || expected > hi || math.IsNaN(expected) || math.IsInf(expected, 0) {
		return 0, false
	}
	for _, div := range []float64{10, 100, 1000} {
		s := raw / div
		if s >= lo && s <= hi && math.Abs(s-expected) <= 0.15 {
			return s, true
		}
	}
	rs := strconv.FormatFloat(raw, 'f', 2, 64)
	es := strconv.FormatFloat(expected, 'f', 2, 64)
	if len(rs) == len(es) {
		diffs := 0
		for i := range rs {
			if rs[i] != es[i] {
				diffs++
			}
		}
		if diffs <= 2 {
			return expected, true
		}
	}
	return 0, false
}

// applyTriad turns the solver result into per-field values, confidences and notes.
func applyTriad(r *Result, t Triad, rawV, rawR, rawT *float64) {
	r.Confidence = t.Confidence
	r.Derived, r.Corrected, r.Suggested, r.DeltaINR = t.Derived, t.Corrected, t.Suggested, t.Delta
	set := func(f *Field[float64], v *float64, name string, raw *float64) {
		f.Value = v
		switch {
		case v == nil:
			f.Confidence = Low
		case t.Confidence == TriadHigh:
			f.Confidence = High
		case t.Derived == name:
			f.Confidence, f.Note = Low, "Not on the receipt; worked out from the other two."
		case t.Corrected == name:
			f.Confidence = Low
			if raw != nil && math.Abs(*raw-*v) > 0.005 {
				f.Note = "Read as " + trimNum(*raw) + "; corrected so litres × rate = total."
			} else if t.Suggested != nil {
				f.Note = "Litres × rate gives " + trimNum(*t.Suggested) + ". One of the three is off."
			}
		case t.Confidence == TriadLow:
			f.Confidence = Low
		default:
			f.Confidence = Medium
		}
	}
	set(&r.Volume, t.Volume, "volume", rawV)
	set(&r.Rate, t.Rate, "rate", rawR)
	set(&r.Total, t.Total, "total", rawT)
}

func trimNum(v float64) string { return strconv.FormatFloat(round2(v), 'f', -1, 64) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }
