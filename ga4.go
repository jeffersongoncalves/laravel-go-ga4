// Package ga4 is a Google Analytics 4 client for Laravel for Go: Data API reports (standard and
// realtime), Admin API conversion events and Measurement Protocol events.
package ga4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

const (
	dataAPI             = "https://analyticsdata.googleapis.com/v1beta"
	adminAPI            = "https://analyticsadmin.googleapis.com/v1beta"
	measurementProtocol = "https://www.google-analytics.com/mp/collect"
)

// ErrMissingMeasurement is returned by SendEvent without a measurement id or API secret.
var ErrMissingMeasurement = errors.New("ga4: measurement_id and api_secret required")

// InvalidPropertyError is a property id that is not numeric (optionally prefixed with
// properties/).
type InvalidPropertyError struct{ ID string }

func (e *InvalidPropertyError) Error() string {
	return fmt.Sprintf("ga4: invalid property id [%s]: expected a numeric id, optionally prefixed with 'properties/'", e.ID)
}

// APIError is a refused call (error.message).
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("ga4: GA4 API error (%d): %s", e.Status, e.Message)
}

// Result is a Google API answer.
type Result = map[string]any

// Config holds the package settings.
type Config struct {
	AccessToken   string        // GA4_ACCESS_TOKEN, OAuth token for the Data and Admin APIs
	MeasurementID string        // GA4_MEASUREMENT_ID, Measurement Protocol stream
	APISecret     string        // GA4_API_SECRET, Measurement Protocol secret
	Timeout       time.Duration // GA4_TIMEOUT in seconds, default 8
}

// DefaultConfig is the config without env vars.
func DefaultConfig() Config { return Config{Timeout: 8 * time.Second} }

// GA4 is the Google Analytics 4 client.
type GA4 struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *GA4 {
	cfg := DefaultConfig()
	for _, c := range configure {
		c(&cfg)
	}
	return &GA4{configure: configure, config: cfg}
}

// WithConfig returns a client for cfg (for use without registering the package).
func WithConfig(cfg Config) *GA4 { return &GA4{config: cfg} }

// Register reads GA4_*.
func (g *GA4) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := DefaultConfig()
	cfg.AccessToken = env.String("GA4_ACCESS_TOKEN", "")
	cfg.MeasurementID = env.String("GA4_MEASUREMENT_ID", "")
	cfg.APISecret = env.String("GA4_API_SECRET", "")
	cfg.Timeout = time.Duration(env.Int("GA4_TIMEOUT", 8)) * time.Second
	for _, c := range g.configure {
		c(&cfg)
	}
	g.config = cfg
	app.Services(g)
	return nil
}

// From resolves the registered service.
func From(ctx context.Context) *GA4 { return laravel.ServicesOf[*GA4](ctx) }

func (g *GA4) http() *httpclient.Client { return httpclient.Timeout(g.config.Timeout).AcceptJSON() }

func (g *GA4) api() *httpclient.Client {
	if g.config.AccessToken == "" {
		return g.http()
	}
	return g.http().Token(g.config.AccessToken)
}

func property(id string) (string, error) {
	id = strings.TrimPrefix(id, "properties/")
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return "", &InvalidPropertyError{ID: id}
	}
	return id, nil
}

func decode(res *httpclient.Response, err error) (Result, error) {
	if err != nil {
		return nil, err
	}
	if res.Failed() {
		message := string(res.Body)
		var body struct{ Error struct{ Message string } }
		if json.Unmarshal(res.Body, &body) == nil && body.Error.Message != "" {
			message = body.Error.Message
		}
		return nil, &APIError{Status: res.Status, Message: message}
	}
	var result Result
	if len(res.Body) == 0 {
		return result, nil
	}
	return result, json.Unmarshal(res.Body, &result)
}

// reportBody has dimensions/metrics only when not empty.
func reportBody(dimensions, metrics []string) map[string]any {
	body := map[string]any{}
	named := func(names []string) []map[string]string {
		list := make([]map[string]string, len(names))
		for i, name := range names {
			list[i] = map[string]string{"name": name}
		}
		return list
	}
	if len(dimensions) > 0 {
		body["dimensions"] = named(dimensions)
	}
	if len(metrics) > 0 {
		body["metrics"] = named(metrics)
	}
	return body
}

// RunReport runs a Data API report. Dates are YYYY-MM-DD or relative (30daysAgo, yesterday,
// today); "" = the last 30 days.
func (g *GA4) RunReport(ctx context.Context, propertyID string, dimensions, metrics []string, startDate, endDate string) (Result, error) {
	id, err := property(propertyID)
	if err != nil {
		return nil, err
	}
	if startDate == "" {
		startDate = "30daysAgo"
	}
	if endDate == "" {
		endDate = "today"
	}
	body := reportBody(dimensions, metrics)
	body["dateRanges"] = []map[string]string{{"startDate": startDate, "endDate": endDate}}
	return decode(g.api().JSON(body).Post(ctx, dataAPI+"/properties/"+id+":runReport"))
}

// RunRealtimeReport runs a Data API realtime report.
func (g *GA4) RunRealtimeReport(ctx context.Context, propertyID string, dimensions, metrics []string) (Result, error) {
	id, err := property(propertyID)
	if err != nil {
		return nil, err
	}
	return decode(g.api().JSON(reportBody(dimensions, metrics)).Post(ctx, dataAPI+"/properties/"+id+":runRealtimeReport"))
}

// ListConversionEvents returns the property's conversion events (empty when none).
func (g *GA4) ListConversionEvents(ctx context.Context, propertyID string) ([]map[string]any, error) {
	id, err := property(propertyID)
	if err != nil {
		return nil, err
	}
	res, err := g.api().Get(ctx, adminAPI+"/properties/"+id+"/conversionEvents")
	if _, err := decode(res, err); err != nil {
		return nil, err
	}
	var body struct {
		ConversionEvents []map[string]any `json:"conversionEvents"`
	}
	if len(res.Body) > 0 {
		if err := json.Unmarshal(res.Body, &body); err != nil {
			return nil, err
		}
	}
	return body.ConversionEvents, nil
}

// CreateConversionEvent marks an event as a conversion.
func (g *GA4) CreateConversionEvent(ctx context.Context, propertyID, eventName string) (Result, error) {
	id, err := property(propertyID)
	if err != nil {
		return nil, err
	}
	return decode(g.api().JSON(map[string]string{"eventName": eventName}).Post(ctx, adminAPI+"/properties/"+id+"/conversionEvents"))
}

// SendEvent sends one event through the Measurement Protocol, with the configured stream and
// secret.
func (g *GA4) SendEvent(ctx context.Context, clientID, eventName string, params map[string]any) error {
	if g.config.MeasurementID == "" || g.config.APISecret == "" {
		return ErrMissingMeasurement
	}
	if params == nil {
		params = map[string]any{}
	}
	_, err := decode(g.http().Query(url.Values{"measurement_id": {g.config.MeasurementID}, "api_secret": {g.config.APISecret}}).
		JSON(map[string]any{"client_id": clientID, "events": []map[string]any{{"name": eventName, "params": params}}}).
		Post(ctx, measurementProtocol))
	return err
}
