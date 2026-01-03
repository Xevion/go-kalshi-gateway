package mock

import (
	"bytes"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

type MockConfig struct {
	Latency      *time.Duration
	Jitter       *time.Duration
	ErrorRate    *float64
	NotFoundRate *float64

	// For resilience testing
	StatusCode *int           // Force specific status code for all responses
	RetryAfter *time.Duration // Add Retry-After header when returning 429
	FailFirstN int            // Fail first N requests with StatusCode, then succeed
}

type Transport struct {
	config       MockConfig
	routes       []route
	requestCount atomic.Int32 // tracks total requests for FailFirstN
}

type route struct {
	pattern string
	handler routeHandler
}

type routeHandler func(params map[string]string, req *http.Request) *http.Response

func NewTransport(cfg MockConfig) *Transport {
	t := &Transport{config: cfg}
	t.routes = t.buildRoutes()
	return t
}

// buildRoutes defines all mock API routes.
// Order matters: more specific patterns must come before less specific ones.
func (t *Transport) buildRoutes() []route {
	return []route{
		{"/markets/{ticker}/orderbook", t.handleGetOrderbook},
		{"/markets/{ticker}/trades", t.handleGetTrades},
		{"/markets/{ticker}", t.handleGetMarket},
		{"/markets", t.handleListMarkets},
		{"/series", t.handleListSeries},
		{"/events/{eventTicker}", t.handleGetEvent},
		{"/exchange/status", t.handleExchangeStatus},
		{"/exchange/schedule", t.handleExchangeSchedule},
		{"/search/tags_by_categories", t.handleCategories},
	}
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	count := int(t.requestCount.Add(1))
	t.simulateLatency()

	// Handle FailFirstN: fail with StatusCode for first N requests
	if t.config.FailFirstN > 0 && count <= t.config.FailFirstN {
		statusCode := http.StatusInternalServerError
		if t.config.StatusCode != nil {
			statusCode = *t.config.StatusCode
		}
		return t.errorResponseWithStatus(statusCode, "simulated failure"), nil
	}

	// Handle forced status code (after FailFirstN passes)
	if t.config.StatusCode != nil && t.config.FailFirstN == 0 {
		return t.errorResponseWithStatus(*t.config.StatusCode, "forced status code"), nil
	}

	if resp := t.simulateErrors(); resp != nil {
		return resp, nil
	}

	return t.handleRequest(req), nil
}

// RequestCount returns the total number of requests made
func (t *Transport) RequestCount() int {
	return int(t.requestCount.Load())
}

func (t *Transport) simulateLatency() {
	latency := time.Duration(0)
	if t.config.Latency != nil {
		latency = *t.config.Latency
	}
	jitter := time.Duration(0)
	if t.config.Jitter != nil {
		jitter = *t.config.Jitter
	}

	if latency > 0 || jitter > 0 {
		delay := latency
		if jitter > 0 {
			jitterAmount := time.Duration(rand.Int64N(int64(jitter)*2)) - jitter
			delay += jitterAmount
		}
		if delay > 0 {
			time.Sleep(delay)
		}
	}
}

func (t *Transport) simulateErrors() *http.Response {
	if t.config.ErrorRate != nil && *t.config.ErrorRate > 0 && rand.Float64() < *t.config.ErrorRate {
		return t.errorResponse(http.StatusInternalServerError, "simulated server error")
	}
	if t.config.NotFoundRate != nil && *t.config.NotFoundRate > 0 && rand.Float64() < *t.config.NotFoundRate {
		return t.errorResponse(http.StatusNotFound, "simulated not found")
	}
	return nil
}

func extractPath(fullPath string) string {
	const prefix = "/trade-api/v2"
	if strings.HasPrefix(fullPath, prefix) {
		return fullPath[len(prefix):]
	}
	return fullPath
}

func matchRoute(pattern, path string) map[string]string {
	patternParts := strings.Split(pattern, "/")
	pathParts := strings.Split(path, "/")

	if len(patternParts) != len(pathParts) {
		return nil
	}

	params := make(map[string]string)
	for i, pp := range patternParts {
		if strings.HasPrefix(pp, "{") && strings.HasSuffix(pp, "}") {
			paramName := pp[1 : len(pp)-1]
			params[paramName] = pathParts[i]
		} else if pp != pathParts[i] {
			return nil
		}
	}
	return params
}

func (t *Transport) handleRequest(req *http.Request) *http.Response {
	path := extractPath(req.URL.Path)

	for _, r := range t.routes {
		if params := matchRoute(r.pattern, path); params != nil {
			return r.handler(params, req)
		}
	}

	return t.errorResponse(http.StatusNotFound, "route not found")
}

func getOrGenerate[T any](ticker string, mockFn, fixtureFn func(string) T) (T, bool) {
	var zero T
	if strings.HasPrefix(ticker, "INVALID-") {
		return zero, false
	}
	if strings.HasPrefix(ticker, "MOCK-") {
		return mockFn(ticker), true
	}
	return fixtureFn(ticker), true
}

func (t *Transport) handleGetMarket(params map[string]string, _ *http.Request) *http.Response {
	ticker := params["ticker"]
	market, ok := getOrGenerate(ticker, GenerateMockMarket, GetFixtureMarket)
	if !ok {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	return t.jsonResponse(http.StatusOK, map[string]any{"market": market})
}

func (t *Transport) handleGetOrderbook(params map[string]string, _ *http.Request) *http.Response {
	ticker := params["ticker"]
	orderbook, ok := getOrGenerate(ticker, GenerateMockOrderbook, GetFixtureOrderbook)
	if !ok {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	return t.jsonResponse(http.StatusOK, map[string]any{"orderbook": orderbook})
}

func (t *Transport) handleGetTrades(params map[string]string, req *http.Request) *http.Response {
	ticker := params["ticker"]

	limit := 20
	if l := req.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil {
			limit = parsed
		}
	}

	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}

	var trades []kalshi.Trade
	if strings.HasPrefix(ticker, "MOCK-") {
		trades = GenerateMockTrades(ticker, limit)
	} else {
		trades = GetFixtureTrades(ticker, limit)
	}

	return t.jsonResponse(http.StatusOK, map[string]any{"trades": trades})
}

func (t *Transport) handleListMarkets(_ map[string]string, req *http.Request) *http.Response {
	params := kalshi.MarketListParams{
		Status:       req.URL.Query().Get("status"),
		EventTicker:  req.URL.Query().Get("event_ticker"),
		SeriesTicker: req.URL.Query().Get("series_ticker"),
		Cursor:       req.URL.Query().Get("cursor"),
	}

	if l := req.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil {
			params.Limit = parsed
		}
	}

	markets := GetMarkets(params)

	return t.jsonResponse(http.StatusOK, map[string]any{
		"markets": markets,
		"cursor":  "", // Mock doesn't implement real pagination
	})
}

func (t *Transport) handleListSeries(_ map[string]string, req *http.Request) *http.Response {
	category := req.URL.Query().Get("category")
	series := GetSeriesByCategory(category)

	return t.jsonResponse(http.StatusOK, map[string]any{
		"series": series,
		"cursor": "", // Mock doesn't implement real pagination
	})
}

func (t *Transport) handleGetEvent(params map[string]string, _ *http.Request) *http.Response {
	eventTicker := params["eventTicker"]

	if strings.HasPrefix(eventTicker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "event not found")
	}

	event := GetEvent(eventTicker)
	if event == nil {
		return t.errorResponse(http.StatusNotFound, "event not found")
	}

	return t.jsonResponse(http.StatusOK, map[string]any{
		"event":   event,
		"markets": event.Markets,
	})
}

func (t *Transport) handleExchangeStatus(_ map[string]string, _ *http.Request) *http.Response {
	return t.jsonResponse(http.StatusOK, map[string]any{
		"exchange_active":                true,
		"trading_active":                 true,
		"exchange_estimated_resume_time": nil,
	})
}

func (t *Transport) handleExchangeSchedule(_ map[string]string, _ *http.Request) *http.Response {
	schedule := GetExchangeStatus().Schedule
	return t.jsonResponse(http.StatusOK, map[string]any{
		"schedule": schedule,
	})
}

func (t *Transport) handleCategories(_ map[string]string, _ *http.Request) *http.Response {
	categories := GetCategories()
	return t.jsonResponse(http.StatusOK, map[string]any{
		"tags_by_categories": categories,
	})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func (t *Transport) jsonResponse(status int, body any) *http.Response {
	data := must(json.Marshal(body))
	return &http.Response{
		StatusCode:    status,
		Status:        http.StatusText(status),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{"Content-Type": []string{"application/json"}},
		Body:          io.NopCloser(bytes.NewReader(data)),
		ContentLength: int64(len(data)),
	}
}

func (t *Transport) errorResponse(status int, message string) *http.Response {
	body := map[string]string{"error": message}
	return t.jsonResponse(status, body)
}

func (t *Transport) errorResponseWithStatus(status int, message string) *http.Response {
	resp := t.errorResponse(status, message)
	// Add Retry-After header for 429 responses
	if status == http.StatusTooManyRequests && t.config.RetryAfter != nil {
		resp.Header.Set("Retry-After", strconv.Itoa(int(t.config.RetryAfter.Seconds())))
	}
	return resp
}
