![Laravel Go GA4](banners/laravel-go-ga4.png)

# Laravel Go GA4

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-ga4?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-ga4/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-ga4/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-ga4/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-ga4?style=flat-square)](LICENSE.md)

Google Analytics 4 client for [Laravel for Go](https://go.laravel.com): Data API reports (standard and realtime), Admin API conversion events and Measurement Protocol events.

Go port of [jeffersongoncalves/laravel-ga4](https://github.com/jeffersongoncalves/laravel-ga4). Where the PHP package returns `null`/`[]` on failure, every method here returns an `error`: API failures are a `*ga4.APIError` with Google's `error.message`, a bad property id is a `*ga4.InvalidPropertyError`, and `SendEvent` without a stream is `ga4.ErrMissingMeasurement`.

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-ga4
```

```go
import ga4 "github.com/jeffersongoncalves/laravel-go-ga4"

laravel.Options{
	Packages: []laravel.Package{ga4.New()},
}
```

## Configuration

| Env | Default | Meaning |
|---|---|---|
| `GA4_ACCESS_TOKEN` | | OAuth token for the Data and Admin APIs |
| `GA4_MEASUREMENT_ID` | | Measurement Protocol stream (`G-...`) |
| `GA4_API_SECRET` | | Measurement Protocol secret |
| `GA4_TIMEOUT` | `8` | Seconds |

## Usage

Property ids are numeric, optionally prefixed with `properties/`.

```go
analytics := ga4.From(r)

// Dates: YYYY-MM-DD or relative (30daysAgo, yesterday, today); "" = the last 30 days
report, err := analytics.RunReport(r, "123", []string{"country"}, []string{"activeUsers"}, "", "")
live, err := analytics.RunRealtimeReport(r, "123", nil, []string{"activeUsers"})

events, err := analytics.ListConversionEvents(r, "123") // []map[string]any
analytics.CreateConversionEvent(r, "123", "purchase")

err = analytics.SendEvent(r, clientID, "signup", map[string]any{"plan": "pro"})
```

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
