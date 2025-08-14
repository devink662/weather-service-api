package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime"
	"net/http"
	"time"

	"github.com/devink662/weather-service/internal/nws"
	"github.com/devink662/weather-service/internal/weather"
)

type WeatherHandler struct {
	NWS *nws.Client
}

func NewWeatherHandler(n *nws.Client) http.Handler {
	return &WeatherHandler{NWS: n}
}

func (h *WeatherHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("method %s not allowed", r.Method))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	// Limit body to 1 MiB to avoid abuse
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	lat, lon, err := decodeLatLonJSON(w, r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	fc, err := h.NWS.ForecastFor(ctx, lat, lon)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("fetch forecast: %w", err))
		return
	}

	periods := make([]weather.Period, len(fc.Periods))
	for i, p := range fc.Periods {
		periods[i] = weather.Period{
			Name:            p.Name,
			StartTime:       parseTime(p.StartTime),
			EndTime:         parseTime(p.EndTime),
			IsDaytime:       p.IsDaytime,
			Temperature:     float64(p.Temperature),
			TemperatureUnit: p.TemperatureUnit,
			ShortForecast:   p.ShortForecast,
		}
	}

	now := time.Now()
	today, ok := weather.PickToday(now, periods)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("no forecast periods available"))
		return
	}

	// Convert temperature to Fahrenheit if unit is Celsius (rare for NWS here, but safe)
	tempF := today.Temperature
	if today.TemperatureUnit == "C" || today.TemperatureUnit == "c" {
		tempF = today.Temperature*9.0/5.0 + 32.0
	}
	category := weather.CategorizeTemp(tempF)

	resp := map[string]any{
		"lat":           lat,
		"lon":           lon,
		"issuedAt":      time.Now().Format(time.RFC3339),
		"shortForecast": today.ShortForecast,
		"temperature":   round1(tempF),
		"unit":          "F",
		"category":      category,
		"source":        "api.weather.gov",
	}
	writeJSON(w, http.StatusOK, resp)
}

type coordReq struct {
	Lat *float64 `json:"lat"`
	Lon *float64 `json:"lon"`
}

func decodeLatLonJSON(w http.ResponseWriter, r *http.Request) (float64, float64, error) {
	// Validate content type if present
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mediatype, _, err := mime.ParseMediaType(ct)
		if err == nil && mediatype != "application/json" && mediatype != "application/ld+json" {
			return 0, 0, fmt.Errorf("unsupported Content-Type: %s", mediatype)
		}
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req coordReq
	if err := dec.Decode(&req); err != nil {
		return 0, 0, fmt.Errorf("invalid JSON: %w", err)
	}
	if req.Lat == nil || req.Lon == nil {
		return 0, 0, errors.New("lat and lon are required JSON fields")
	}
	lat, lon := *req.Lat, *req.Lon
	if math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return 0, 0, errors.New("lat must be within [-90,90], lon within [-180,180]")
	}
	// Ensure there's no trailing data
	if dec.More() {
		var extra any
		_ = dec.Decode(&extra)
		return 0, 0, errors.New("unexpected extra data after JSON object")
	}
	return lat, lon, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]any{"error": err.Error()})
}

func round1(f float64) float64 {
	return math.Round(f*10) / 10
}

func parseTime(t string) time.Time {
	parsed, err := time.Parse(time.RFC3339, t)
	if err != nil {
		return time.Time{} // Return zero value if parsing fails
	}
	return parsed
}
