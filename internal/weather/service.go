package weather

import (
	"time"
)

// Category thresholds in Fahrenheit. Override via env if desired.
var (
	ColdMaxF = 45.0 // <= cold
	HotMinF  = 80.0 // >= hot
)

// TodaySelector picks the best-matching "today" period from NWS periods.
// prefer an explicit Name == "Today". Otherwise, choose the first daytime
// period whose StartTime calendar date matches today's date in the period's
// local timezone (derived from StartTime's location).

type Period struct {
	Name            string
	StartTime       time.Time
	EndTime         time.Time
	IsDaytime       bool
	Temperature     float64
	TemperatureUnit string
	ShortForecast   string
}

func PickToday(now time.Time, periods []Period) (Period, bool) {
	for _, p := range periods {
		if p.Name == "Today" {
			return p, true
		}
	}
	for _, p := range periods {
		if !p.IsDaytime {
			continue
		}
		loc := p.StartTime.Location()
		pDate := p.StartTime.In(loc).Format("2006-01-02")
		nDate := now.In(loc).Format("2006-01-02")
		if pDate == nDate {
			return p, true
		}
	}
	if len(periods) > 0 {
		return periods[0], true
	}
	return Period{}, false
}

func CategorizeTemp(tempF float64) string {
	switch {
	case tempF >= HotMinF:
		return "hot"
	case tempF <= ColdMaxF:
		return "cold"
	default:
		return "moderate"
	}
}
