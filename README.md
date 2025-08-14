# Weather Service (Go)

A minimal HTTP service that returns today’s short forecast and a temperature category for a given latitude/longitude using the National Weather Service API.

## Quick Start

### Prerequisites
- Go 1.22+

### Build & Run
```bash
# from repo root
go build -o weather-service .

# optional: customize headers per NWS guidance
export USER_AGENT="takehome-weather/1.0 (contact: your-email@example.com)"

./weather-service
# service listens on :8080 by default