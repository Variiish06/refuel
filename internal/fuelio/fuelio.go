// Package fuelio reads and writes Fuelio CSV backups. Ported from TrueTank's
// FuelioCsvCodec (android-app/.../domain/csv/FuelioCsvCodec.kt): "## Vehicle" / "## Log"
// sections or a flat CSV, comma or semicolon delimited, header matched by substring.
package fuelio

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type Row struct {
	Date       string    `json:"date"` // as in the file
	When       time.Time `json:"when"`
	Odometer   float64   `json:"odometer_km"`
	Volume     float64   `json:"volume_l"`
	Total      float64   `json:"total_cost"`
	Price      float64   `json:"price_per_l"`
	Full       bool      `json:"full"`
	Missed     bool      `json:"missed_previous"`
	Notes      string    `json:"notes"`
	City       string    `json:"city"`
	FuelType   string    `json:"fuel_type"`
	PriceGuess bool      `json:"price_guessed"` // no price in the file: 102 ₹/L assumed (TrueTank)
}

type Preview struct {
	VehicleName string `json:"vehicle_name"`
	Rows        []Row  `json:"rows"`
	Skipped     int    `json:"skipped"`
}

var ist = func() *time.Location {
	l, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return time.FixedZone("IST", 19800)
	}
	return l
}()

// Parse reads a Fuelio CSV. now is used when a row has no parseable date.
func Parse(content string, now time.Time) Preview {
	var p Preview
	content = strings.TrimPrefix(content, "\ufeff")
	inLog := false
	var header map[string]int
	var headerOrder []string
	for _, raw := range strings.Split(strings.ReplaceAll(content, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "##") {
			inLog = strings.Contains(strings.ToLower(line), "log")
			header, headerOrder = nil, nil
			continue
		}
		delim := ','
		if strings.Count(line, ";") > strings.Count(line, ",") {
			delim = ';'
		}
		cols := splitCSV(line, delim)
		if !inLog && len(cols) >= 2 && strings.EqualFold(trimQ(cols[0]), "Name") {
			continue // vehicle header row; the next row has the name
		}
		lower := strings.ToLower(line)
		if !inLog && p.VehicleName == "" && !strings.Contains(lower, "data") && !strings.Contains(lower, "odo") {
			first := trimQ(cols[0])
			if _, err := strconv.ParseFloat(first, 64); err != nil && !isISODate(first) && first != "" {
				p.VehicleName = first
				continue
			}
		}
		if header == nil && anyContains(cols, "odo") && (anyContains(cols, "fuel") || anyContains(cols, "vol")) {
			header = map[string]int{}
			for i, c := range cols {
				k := strings.ToLower(trimQ(c))
				header[k] = i
				headerOrder = append(headerOrder, k)
			}
			inLog = true
			continue
		}
		if header != nil {
			if r, ok := parseRow(cols, headerOrder, header, now); ok {
				p.Rows = append(p.Rows, r)
			} else {
				p.Skipped++
			}
		}
	}
	return p
}

func parseRow(cols []string, order []string, h map[string]int, now time.Time) (Row, bool) {
	get := func(keys ...string) (string, bool) {
		for _, k := range keys {
			for _, name := range order { // header order, like Kotlin's entries.firstOrNull
				if strings.Contains(name, k) {
					if i := h[name]; i < len(cols) {
						return trimQ(cols[i]), true
					}
				}
			}
		}
		return "", false
	}
	num := func(keys ...string) (float64, bool) {
		s, ok := get(keys...)
		if !ok || s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
		return f, err == nil
	}
	var r Row
	r.Date, _ = get("data", "date")
	odo, ok := num("odo")
	if !ok {
		return r, false
	}
	vol, ok := num("fuel (litres)", "fuel", "volume", "litres")
	if !ok || vol <= 0 {
		return r, false
	}
	r.Odometer, r.Volume = odo, vol
	total, hasTotal := num("price (optional)", "total", "cost", "price")
	unit, hasUnit := num("volumeprice", "rate")
	switch {
	case hasUnit && hasTotal && total > unit:
		r.Price, r.Total = unit, total
	case hasTotal:
		r.Total, r.Price = total, round2(total/vol)
	case hasUnit:
		r.Price, r.Total = unit, round2(unit*vol)
	default:
		r.Price, r.Total, r.PriceGuess = 102, round2(102*vol), true
	}
	full, _ := get("full")
	r.Full = !(full == "0" || strings.EqualFold(full, "false") || strings.EqualFold(full, "partial"))
	missed, _ := get("missed")
	r.Missed = missed == "1" || strings.EqualFold(missed, "true")
	r.Notes, _ = get("notes")
	r.City, _ = get("city")
	r.FuelType, _ = get("fueltype")
	r.When = parseDate(r.Date, now)
	return r, true
}

func parseDate(s string, now time.Time) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05", "02/01/2006 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, ist); err == nil {
			return t
		}
	}
	if len(s) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", s[:10], ist); err == nil {
			return t.Add(9 * time.Hour)
		}
	}
	return now
}

// ExportVehicle is what Export needs about the vehicle.
type ExportVehicle struct {
	Name, Make, Model string
}

// ExportRow is one fill-up for Export.
type ExportRow struct {
	When      time.Time
	Odometer  float64
	Volume    float64
	Total     float64
	Price     float64
	Full      bool
	Missed    bool
	Kmpl      *float64
	Notes     string
	City      string
	FuelGrade string
}

// Export writes a Fuelio-compatible CSV (newest first), as TrueTank does.
func Export(v ExportVehicle, rows []ExportRow) string {
	var b strings.Builder
	q := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	b.WriteString("## Vehicle\n")
	b.WriteString(`"Name","Description","DistUnit","FuelUnit","ConsumptionUnit"` + "\n")
	b.WriteString(q(v.Name) + "," + q(strings.TrimSpace(v.Make+" "+v.Model)) + `,"0","0","0"` + "\n")
	b.WriteString("## Log\n")
	b.WriteString(`"Data","Odo (km)","Fuel (litres)","Full","Price (optional)","l/100km (optional)","latitude (optional)","longitude (optional)","City (optional)","Notes (optional)","Missed","TankNumber","FuelType","VolumePrice"` + "\n")
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }
	for _, r := range rows {
		l100 := ""
		if r.Kmpl != nil && *r.Kmpl > 0 {
			l100 = strconv.FormatFloat(round2(100 / *r.Kmpl), 'f', 2, 64) // Fuelio stores l/100km
		}
		b.WriteString(strings.Join([]string{
			q(r.When.In(ist).Format("2006-01-02 15:04")), q(f(r.Odometer)), q(f(r.Volume)), q(b01(r.Full)), q(f(r.Total)),
			q(l100), `""`, `""`, q(r.City), q(r.Notes), q(b01(r.Missed)), `"1"`, q(r.FuelGrade), q(f(r.Price)),
		}, ",") + "\n")
	}
	return b.String()
}

func b01(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func splitCSV(line string, delim rune) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	rs := []rune(line)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == '"':
			if inQ && i+1 < len(rs) && rs[i+1] == '"' {
				cur.WriteRune('"')
				i++
			} else {
				inQ = !inQ
			}
		case c == delim && !inQ:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(c)
		}
	}
	return append(out, cur.String())
}

func trimQ(s string) string { return strings.Trim(s, `" `) }

func anyContains(cols []string, sub string) bool {
	for _, c := range cols {
		if strings.Contains(strings.ToLower(c), sub) {
			return true
		}
	}
	return false
}

func isISODate(s string) bool {
	if len(s) < 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s[:10])
	return err == nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// String helps debugging.
func (r Row) String() string {
	return fmt.Sprintf("%s odo=%v vol=%v total=%v full=%v", r.Date, r.Odometer, r.Volume, r.Total, r.Full)
}
