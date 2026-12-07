package ga4_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	ga4 "github.com/jeffersongoncalves/laravel-go-ga4"
)

func newApp(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{ga4.New()}}, laraveltest.Env(map[string]string{
		"GA4_ACCESS_TOKEN":   "tok",
		"GA4_MEASUREMENT_ID": "G-ABC",
		"GA4_API_SECRET":     "shh",
	}))
	return client, httpclienttest.New(client)
}

func TestCallsTheAPIs(t *testing.T) {
	client, fake := newApp(t)
	fake.Respond("analyticsadmin.googleapis.com/*", httpclienttest.JSON(map[string]any{"conversionEvents": []any{map[string]any{"eventName": "purchase"}}}))
	fake.Respond("*", httpclienttest.JSON(map[string]any{}))
	ctx := client.Context()
	analytics := ga4.From(ctx)
	if _, err := analytics.RunReport(ctx, "properties/123", []string{"country"}, []string{"activeUsers"}, "", ""); err != nil {
		t.Fatal(err)
	}
	events, err := analytics.ListConversionEvents(ctx, "123")
	if err != nil || len(events) != 1 || events[0]["eventName"] != "purchase" {
		t.Fatalf("events = %v, %v", events, err)
	}
	if err := analytics.SendEvent(ctx, "c1", "signup", map[string]any{"plan": "pro"}); err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if sent[0].URL != "https://analyticsdata.googleapis.com/v1beta/properties/123:runReport" || sent[0].Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("report = %s %v", sent[0].URL, sent[0].Header)
	}
	if !strings.Contains(string(sent[0].Body), `"dimensions":[{"name":"country"}]`) || !strings.Contains(string(sent[0].Body), `"startDate":"30daysAgo"`) {
		t.Errorf("report body = %s", sent[0].Body)
	}
	if !strings.HasPrefix(sent[2].URL, "https://www.google-analytics.com/mp/collect?") ||
		!strings.Contains(sent[2].URL, "measurement_id=G-ABC") || !strings.Contains(sent[2].URL, "api_secret=shh") ||
		sent[2].Header.Get("Authorization") != "" {
		t.Errorf("event = %s %v", sent[2].URL, sent[2].Header)
	}
	var event struct {
		Events []struct{ Params map[string]any }
	}
	if json.Unmarshal(sent[2].Body, &event) != nil || event.Events[0].Params["plan"] != "pro" {
		t.Errorf("event body = %s", sent[2].Body)
	}
}

func TestErrors(t *testing.T) {
	client, fake := newApp(t)
	fake.Respond("*", httpclienttest.JSON(map[string]any{"error": map[string]any{"message": "PERMISSION_DENIED"}}).WithStatus(403))
	ctx := client.Context()
	analytics := ga4.From(ctx)
	var api *ga4.APIError
	if _, err := analytics.RunRealtimeReport(ctx, "123", nil, []string{"activeUsers"}); !errors.As(err, &api) ||
		api.Status != 403 || api.Message != "PERMISSION_DENIED" {
		t.Errorf("realtime = %v", err)
	}
	var invalid *ga4.InvalidPropertyError
	if _, err := analytics.RunReport(ctx, "abc", nil, nil, "", ""); !errors.As(err, &invalid) {
		t.Errorf("invalid property = %v", err)
	}
	if err := ga4.WithConfig(ga4.DefaultConfig()).SendEvent(ctx, "c1", "x", nil); !errors.Is(err, ga4.ErrMissingMeasurement) {
		t.Errorf("no measurement = %v", err)
	}
}
