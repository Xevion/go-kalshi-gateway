package mock

import (
	"bytes"
	"encoding/json"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

// Config configures mock transport behavior.
// All fields are optional pointers - nil means use default (typically zero/disabled).
type Config struct {
	Latency      *time.Duration // Base latency added to each request (nil = 0)
	Jitter       *time.Duration // Random ± jitter added to latency (nil = 0)
	ErrorRate    *float64       // 0.0-1.0, probability of returning 500 (nil = 0)
	NotFoundRate *float64       // 0.0-1.0, probability of returning 404 (nil = 0)
}

// Transport implements http.RoundTripper for in-process mocking
type Transport struct {
	config Config
}

// NewTransport creates a transport that serves mock Kalshi API responses
func NewTransport(cfg Config) *Transport {
	return &Transport{config: cfg}
}

// RoundTrip implements http.RoundTripper
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Simulate latency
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
			jitterAmount := time.Duration(rand.Int63n(int64(jitter)*2)) - jitter
			delay += jitterAmount
		}
		if delay > 0 {
			time.Sleep(delay)
		}
	}

	// Simulate errors
	if t.config.ErrorRate != nil && *t.config.ErrorRate > 0 && rand.Float64() < *t.config.ErrorRate {
		return t.errorResponse(http.StatusInternalServerError, "simulated server error"), nil
	}

	if t.config.NotFoundRate != nil && *t.config.NotFoundRate > 0 && rand.Float64() < *t.config.NotFoundRate {
		return t.errorResponse(http.StatusNotFound, "simulated not found"), nil
	}

	// Route the request
	return t.handleRequest(req), nil
}

func (t *Transport) handleRequest(req *http.Request) *http.Response {
	path := req.URL.Path

	// Find the /markets/ portion of the path (handles baseURL prefixes)
	marketsIdx := strings.Index(path, "/markets/")
	if marketsIdx == -1 {
		return t.errorResponse(http.StatusNotFound, "route not found")
	}

	// Extract the path starting from /markets/
	marketPath := path[marketsIdx:]

	// GET /markets/{ticker}/orderbook
	if strings.HasSuffix(marketPath, "/orderbook") {
		ticker := strings.TrimPrefix(marketPath, "/markets/")
		ticker = strings.TrimSuffix(ticker, "/orderbook")
		return t.handleGetOrderbook(ticker)
	}

	// GET /markets/{ticker}/trades
	if strings.HasSuffix(marketPath, "/trades") {
		ticker := strings.TrimPrefix(marketPath, "/markets/")
		ticker = strings.TrimSuffix(ticker, "/trades")
		limit := 20
		if l := req.URL.Query().Get("limit"); l != "" {
			if parsed, err := strconv.Atoi(l); err == nil {
				limit = parsed
			}
		}
		return t.handleGetTrades(ticker, limit)
	}

	// GET /markets/{ticker}
	ticker := strings.TrimPrefix(marketPath, "/markets/")
	if ticker != "" && !strings.Contains(ticker, "/") {
		return t.handleGetMarket(ticker)
	}

	return t.errorResponse(http.StatusNotFound, "route not found")
}

func (t *Transport) handleGetMarket(ticker string) *http.Response {
	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	var market *kalshi.Market
	if strings.HasPrefix(ticker, "MOCK-") {
		market = GenerateMockMarket(ticker)
	} else {
		market = GetFixtureMarket(ticker)
	}
	body := map[string]any{"market": market}
	return t.jsonResponse(http.StatusOK, body)
}

func (t *Transport) handleGetOrderbook(ticker string) *http.Response {
	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	var orderbook *kalshi.Orderbook
	if strings.HasPrefix(ticker, "MOCK-") {
		orderbook = GenerateMockOrderbook(ticker)
	} else {
		orderbook = GetFixtureOrderbook(ticker)
	}
	body := map[string]any{"orderbook": orderbook}
	return t.jsonResponse(http.StatusOK, body)
}

func (t *Transport) handleGetTrades(ticker string, limit int) *http.Response {
	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	var trades []kalshi.Trade
	if strings.HasPrefix(ticker, "MOCK-") {
		trades = GenerateMockTrades(ticker, limit)
	} else {
		trades = GetFixtureTrades(ticker, limit)
	}
	body := map[string]any{"trades": trades}
	return t.jsonResponse(http.StatusOK, body)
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
