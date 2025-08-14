package main

import (
	"log"
	"net/http"
	"os"
	"time"

	ih "github.com/devink662/weather-service/internal/handler"
	"github.com/devink662/weather-service/internal/nws"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// NWS API guidance: set a descriptive User-Agent with contact
	userAgent := os.Getenv("USER_AGENT")
	if userAgent == "" {
		userAgent = "takehome-weather/1.0 (contact: applicant@example.com)"
	}

	client := &http.Client{Timeout: 10 * time.Second}
	nwsClient := nws.NewClient(client, userAgent)

	mux := http.NewServeMux()
	mux.Handle("/weather", ih.NewWeatherHandler(nwsClient))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	addr := ":" + port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, logRequest(mux)); err != nil {
		log.Fatal(err)
	}
}

// logRequest wraps an http.Handler to provide structured logs.
func logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
