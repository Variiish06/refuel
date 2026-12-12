package mileage

import (
	"sort"
	"time"
)

// Stats inputs carry a fill's date (IST day/month already resolved by the caller) and cost.
type Dated struct {
	Fill
	Day   string // YYYY-MM-DD (IST)
	Month string // YYYY-MM (IST)
	Price float64
}

type Summary struct {
	FillCount      int      `json:"fill_count"`
	LastKmpl       *float64 `json:"last_kmpl"`
	LastDeltaPct   *float64 `json:"last_delta_pct"`
	LastDrop       bool     `json:"last_drop_alert"`
	LastFillID     string   `json:"last_fill_id,omitempty"`
	LastTankDay    string   `json:"last_tank_day,omitempty"`
	Avg5Kmpl       *float64 `json:"avg5_kmpl"`
	Avg5Count      int      `json:"avg5_count"`
	Baseline       *float64 `json:"baseline_kmpl"`
	MonthSpend     float64  `json:"month_spend"`
	MonthLitres    float64  `json:"month_litres"`
	MonthFills     int      `json:"month_fills"`
	PrevMonthSpend float64  `json:"prev_month_spend"`
	CostPerKm      *float64 `json:"cost_per_km"` // over the last 5 computed tanks
	TotalKm        float64  `json:"total_km"`
	LastOdometer   *float64 `json:"last_odometer_km"`
	LastPrice      *float64 `json:"last_price_per_l"`
}

// Summarize builds the Home numbers. fills and results must be the same Compute run
// (results in rule-1 order). month is the current IST month (YYYY-MM).
func Summarize(fills []Dated, results []Result, month string, v Vehicle) Summary {
	s := Summary{FillCount: len(fills)}
	byID := map[string]Dated{}
	for _, f := range fills {
		byID[f.ID] = f
	}
	prev := prevMonth(month)
	var lastDay string
	for _, f := range fills {
		switch f.Month {
		case month:
			s.MonthSpend += f.TotalCost
			s.MonthLitres += f.VolumeL
			s.MonthFills++
		case prev:
			s.PrevMonthSpend += f.TotalCost
		}
		if s.LastOdometer == nil || f.OdometerKm > *s.LastOdometer {
			s.LastOdometer = ptr(f.OdometerKm)
		}
		if f.Day >= lastDay {
			lastDay = f.Day
			p := f.Price
			s.LastPrice = &p
		}
	}
	s.MonthSpend, s.MonthLitres = round2(s.MonthSpend), round2(s.MonthLitres)
	s.PrevMonthSpend = round2(s.PrevMonthSpend)

	var tanks []Result
	for _, r := range results {
		if r.Kmpl != nil {
			tanks = append(tanks, r)
			s.TotalKm += *r.DistanceKm
		}
	}
	s.TotalKm = round2(s.TotalKm)
	if n := len(tanks); n > 0 {
		last := tanks[n-1]
		s.LastKmpl, s.LastDeltaPct, s.LastDrop, s.LastFillID = last.Kmpl, last.DeltaPct, last.DropAlert, last.ID
		s.LastTankDay = byID[last.ID].Day
		k := tanks[max(0, n-5):]
		var sumKm, sumL, sumCost float64
		for _, t := range k {
			sumKm += *t.DistanceKm
			sumL += *t.TankLitres
			sumCost += *t.TankCost
		}
		s.Avg5Count = len(k)
		if sumL > 0 {
			s.Avg5Kmpl = ptr(round2(sumKm / sumL)) // distance-weighted, not a mean of ratios
		}
		if sumKm > 0 {
			s.CostPerKm = ptr(round2(sumCost / sumKm))
		}
	}
	var engine []Fill
	for _, f := range fills {
		engine = append(engine, f.Fill)
	}
	s.Baseline = Baseline(engine, results, "mixed", v)
	return s
}

type KmplPoint struct {
	Day      string   `json:"day"`
	FillID   string   `json:"fill_id"`
	Kmpl     float64  `json:"kmpl"`
	Baseline *float64 `json:"baseline"`
	Drop     bool     `json:"drop"`
	Mode     string   `json:"mode"`
}

type MonthPoint struct {
	Month    string  `json:"month"`
	Fuel     float64 `json:"fuel"`
	Expenses float64 `json:"expenses"`
	Litres   float64 `json:"litres"`
}

type RatePoint struct {
	Day   string  `json:"day"`
	Price float64 `json:"price"`
	Grade string  `json:"grade"`
}

type Series struct {
	Kmpl   []KmplPoint  `json:"kmpl"`
	Months []MonthPoint `json:"months"`
	Rate   []RatePoint  `json:"rate"`
}

// MonthlyExpense is a non-fuel expense for the monthly spend chart.
type MonthlyExpense struct {
	Month string
	Cost  float64
}

// BuildSeries returns chart data. months = how many calendar months back from `month`.
func BuildSeries(fills []Dated, results []Result, expenses []MonthlyExpense, month string, months int) Series {
	byID := map[string]Dated{}
	for _, f := range fills {
		byID[f.ID] = f
	}
	out := Series{Kmpl: []KmplPoint{}, Months: []MonthPoint{}, Rate: []RatePoint{}}
	for _, r := range results {
		if r.Kmpl == nil {
			continue
		}
		f := byID[r.ID]
		out.Kmpl = append(out.Kmpl, KmplPoint{Day: f.Day, FillID: r.ID, Kmpl: *r.Kmpl, Baseline: r.Baseline, Drop: r.DropAlert, Mode: f.Mode})
	}
	idx := map[string]int{}
	m := month
	keys := make([]string, months)
	for i := months - 1; i >= 0; i-- {
		keys[i] = m
		m = prevMonth(m)
	}
	for i, k := range keys {
		idx[k] = i
		out.Months = append(out.Months, MonthPoint{Month: k})
	}
	for _, f := range fills {
		if i, ok := idx[f.Month]; ok {
			out.Months[i].Fuel += f.TotalCost
			out.Months[i].Litres += f.VolumeL
		}
	}
	for _, e := range expenses {
		if i, ok := idx[e.Month]; ok {
			out.Months[i].Expenses += e.Cost
		}
	}
	for i := range out.Months {
		out.Months[i].Fuel = round2(out.Months[i].Fuel)
		out.Months[i].Expenses = round2(out.Months[i].Expenses)
		out.Months[i].Litres = round2(out.Months[i].Litres)
	}
	byDay := append([]Dated(nil), fills...)
	sort.SliceStable(byDay, func(i, j int) bool { return byDay[i].FilledAt < byDay[j].FilledAt })
	for _, f := range byDay {
		out.Rate = append(out.Rate, RatePoint{Day: f.Day, Price: f.Price, Grade: f.FuelGrade})
	}
	return out
}

type BunkStat struct {
	StationID string   `json:"station_id"`
	Fills     int      `json:"fills"`
	Litres    float64  `json:"litres"`
	Spend     float64  `json:"spend"`
	AvgPrice  *float64 `json:"avg_price"`
	Tanks     int      `json:"tanks"` // credited tanks (km/L attributable to this bunk)
	Kmpl      *float64 `json:"kmpl"`  // distance-weighted over credited tanks
	DeltaPct  *float64 `json:"delta_pct"`
	Drops     int      `json:"drops"`
	LastDay   string   `json:"last_day"`
}

// Bunks ranks stations: those with credited tanks by km/L (best first), then the rest
// by number of fills. Delta is km/L vs the vehicle's current overall baseline.
func Bunks(fills []Dated, results []Result, baseline *float64) []BunkStat {
	stats := map[string]*BunkStat{}
	get := func(id string) *BunkStat {
		if stats[id] == nil {
			stats[id] = &BunkStat{StationID: id}
		}
		return stats[id]
	}
	for _, f := range fills {
		if f.StationID == "" {
			continue
		}
		b := get(f.StationID)
		b.Fills++
		b.Litres += f.VolumeL
		b.Spend += f.TotalCost
		if f.Day > b.LastDay {
			b.LastDay = f.Day
		}
	}
	km, litres := map[string]float64{}, map[string]float64{}
	for _, r := range results {
		if r.Kmpl == nil || !r.Credited {
			continue
		}
		b := get(r.CreditStation)
		b.Tanks++
		km[r.CreditStation] += *r.DistanceKm
		litres[r.CreditStation] += *r.TankLitres
		if r.DropAlert {
			b.Drops++
		}
	}
	out := make([]BunkStat, 0, len(stats))
	for id, b := range stats {
		if b.Litres > 0 {
			b.AvgPrice = ptr(round2(b.Spend / b.Litres))
		}
		if litres[id] > 0 {
			k := km[id] / litres[id]
			b.Kmpl = ptr(round2(k))
			if baseline != nil && *baseline > 0 {
				b.DeltaPct = ptr(round2((k - *baseline) / *baseline * 100))
			}
		}
		b.Litres, b.Spend = round2(b.Litres), round2(b.Spend)
		out = append(out, *b)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Kmpl != nil) != (b.Kmpl != nil) {
			return a.Kmpl != nil
		}
		if a.Kmpl != nil && *a.Kmpl != *b.Kmpl {
			return *a.Kmpl > *b.Kmpl
		}
		if a.Fills != b.Fills {
			return a.Fills > b.Fills
		}
		return a.StationID < b.StationID
	})
	return out
}

func prevMonth(m string) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return ""
	}
	return t.AddDate(0, -1, 0).Format("2006-01")
}
