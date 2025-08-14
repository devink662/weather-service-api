package nws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client wraps access to the National Weather Service API: https://api.weather.gov
// Docs: https://www.weather.gov/documentation/services-web-api

type Client struct {
	hc        *http.Client
	userAgent string
	baseURL   string
}

func NewClient(hc *http.Client, userAgent string) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{
		hc:        hc,
		userAgent: userAgent,
		baseURL:   "https://api.weather.gov",
	}
}

// PointsResponse models the flattened JSON payload from
// https://api.weather.gov/points/{lat},{lon}
type pointsResp struct {
	// JSON-LD metadata (large; we don't need to parse it deeply)
	Context json.RawMessage `json:"@context,omitempty"`
	ID      string          `json:"@id"`
	Type    string          `json:"@type"`

	// Core location/grid info
	Geometry       string `json:"geometry"` // e.g. "POINT(-80.8431 35.2271)"
	CWA            string `json:"cwa"`
	ForecastOffice string `json:"forecastOffice"`
	GridID         string `json:"gridId"`
	GridX          int    `json:"gridX"`
	GridY          int    `json:"gridY"`

	// Forecast URLs
	Forecast         string `json:"forecast"`
	ForecastHourly   string `json:"forecastHourly"`
	ForecastGridData string `json:"forecastGridData"`

	// Stations/zone info
	ObservationStations string `json:"observationStations"`
	ForecastZone        string `json:"forecastZone"`
	County              string `json:"county"`
	FireWeatherZone     string `json:"fireWeatherZone"`

	// Misc
	TimeZone     string `json:"timeZone"`
	RadarStation string `json:"radarStation"`

	// Human-friendly nearest place
	RelativeLocation RelativeLocation `json:"relativeLocation"`
}

type RelativeLocation struct {
	City     string   `json:"city"`
	State    string   `json:"state"`
	Geometry string   `json:"geometry"`
	Distance Quantity `json:"distance"`
	Bearing  Quantity `json:"bearing"`
}

type Quantity struct {
	UnitCode string  `json:"unitCode"`
	Value    float64 `json:"value"`
}

// Period is a single forecast period (e.g., "Today", "Tonight").

type Period struct {
	Name            string    `json:"name"`
	StartTime       time.Time `json:"startTime"`
	EndTime         time.Time `json:"endTime"`
	IsDaytime       bool      `json:"isDaytime"`
	Temperature     float64   `json:"temperature"`
	TemperatureUnit string    `json:"temperatureUnit"`
	ShortForecast   string    `json:"shortForecast"`
}

// ForecastResponse matches https://api.weather.gov/gridpoints/.../forecast (flattened JSON-LD)
type ForecastResponse struct {
	Context           json.RawMessage  `json:"@context,omitempty"`
	Geometry          any              `json:"geometry,omitempty"` // polygon string or GeoJSON; unused
	Units             string           `json:"units"`
	ForecastGenerator string           `json:"forecastGenerator"`
	GeneratedAt       string           `json:"generatedAt"`
	UpdateTime        string           `json:"updateTime"`
	ValidTimes        string           `json:"validTimes"`
	Elevation         Quantity         `json:"elevation"`
	Periods           []ForecastPeriod `json:"periods"`
}

type ForecastPeriod struct {
	Number                     int      `json:"number"`
	Name                       string   `json:"name"`
	StartTime                  string   `json:"startTime"` // RFC3339
	EndTime                    string   `json:"endTime"`   // RFC3339
	IsDaytime                  bool     `json:"isDaytime"`
	Temperature                int      `json:"temperature"`
	TemperatureUnit            string   `json:"temperatureUnit"` // "F" or "C"
	TemperatureTrend           *string  `json:"temperatureTrend"`
	ProbabilityOfPrecipitation Quantity `json:"probabilityOfPrecipitation"`
	WindSpeed                  string   `json:"windSpeed"`
	WindDirection              string   `json:"windDirection"`
	Icon                       string   `json:"icon"`
	ShortForecast              string   `json:"shortForecast"`
	DetailedForecast           string   `json:"detailedForecast"`
}

// ForecastFor returns the list of forecast periods for the given coordinate.
func (c *Client) ForecastFor(ctx context.Context, lat, lon float64) (ForecastResponse, error) {
	var out ForecastResponse
	forecastURL, err := c.lookupForecastURL(ctx, lat, lon)
	if err != nil {
		return out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, forecastURL, nil)
	if err != nil {
		return out, err
	}
	c.decorate(req)
	resp, err := c.hc.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	// Log the response body for debugging
	//body, _ := io.ReadAll(resp.Body)
	//fmt.Printf("Forecast response: %s\n", body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("nws forecast status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}

func (c *Client) lookupForecastURL(ctx context.Context, lat, lon float64) (string, error) {
	u := fmt.Sprintf("%s/points/%s,%s", c.baseURL, trimFloat(lat), trimFloat(lon))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	c.decorate(req)
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("nws points status %d", resp.StatusCode)
	}
	//log out the response body for debugging
	//body, _ := io.ReadAll(resp.Body)
	//fmt.Printf("Points response: %s\n", body)

	var pr pointsResp
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return "", err
	}
	if pr.Forecast == "" {
		return "", errors.New("no forecast URL in points response")
	}
	// Validate URL shape
	if _, err := url.Parse(pr.Forecast); err != nil {
		return "", fmt.Errorf("invalid forecast URL: %w", err)
	}
	return pr.Forecast, nil
}

func (c *Client) decorate(req *http.Request) {
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/ld+json")
}

func trimFloat(f float64) string {
	// Keep up to 4 decimals to avoid 404 from overly precise coords
	s := strconv.FormatFloat(f, 'f', 4, 64)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}
