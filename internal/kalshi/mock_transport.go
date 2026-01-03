package kalshi

import (
	"bytes"
	"encoding/json"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// MockConfig configures mock transport behavior
type MockConfig struct {
	Latency      time.Duration // Base latency added to each request
	Jitter       time.Duration // Random ± jitter added to latency
	ErrorRate    float64       // 0.0-1.0, probability of returning 500
	NotFoundRate float64       // 0.0-1.0, probability of returning 404
}

// DefaultMockConfig returns sensible defaults for benchmarking
func DefaultMockConfig() MockConfig {
	return MockConfig{
		Latency:      0,
		Jitter:       0,
		ErrorRate:    0.01, // 1% errors
		NotFoundRate: 0,
	}
}

// MockTransport implements http.RoundTripper for in-process mocking
type MockTransport struct {
	config MockConfig
}

// NewMockTransport creates a transport that serves mock Kalshi API responses
func NewMockTransport(cfg MockConfig) *MockTransport {
	return &MockTransport{config: cfg}
}

// RoundTrip implements http.RoundTripper
func (t *MockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Simulate latency
	if t.config.Latency > 0 || t.config.Jitter > 0 {
		delay := t.config.Latency
		if t.config.Jitter > 0 {
			jitter := time.Duration(rand.Int63n(int64(t.config.Jitter)*2)) - t.config.Jitter
			delay += jitter
		}
		if delay > 0 {
			time.Sleep(delay)
		}
	}

	// Simulate errors
	if t.config.ErrorRate > 0 && rand.Float64() < t.config.ErrorRate {
		return t.errorResponse(http.StatusInternalServerError, "simulated server error"), nil
	}

	if t.config.NotFoundRate > 0 && rand.Float64() < t.config.NotFoundRate {
		return t.errorResponse(http.StatusNotFound, "simulated not found"), nil
	}

	// Route the request
	return t.handleRequest(req), nil
}

func (t *MockTransport) handleRequest(req *http.Request) *http.Response {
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

func (t *MockTransport) handleGetMarket(ticker string) *http.Response {
	// INVALID-* tickers return 404
	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	// MOCK-* tickers use generated data, others use fixtures
	var market *Market
	if strings.HasPrefix(ticker, "MOCK-") {
		market = GenerateMockMarket(ticker)
	} else {
		market = GetMockMarket(ticker)
	}
	body := map[string]any{"market": market}
	return t.jsonResponse(http.StatusOK, body)
}

func (t *MockTransport) handleGetOrderbook(ticker string) *http.Response {
	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	var orderbook *Orderbook
	if strings.HasPrefix(ticker, "MOCK-") {
		orderbook = GenerateMockOrderbook(ticker)
	} else {
		orderbook = GetMockOrderbook(ticker)
	}
	body := map[string]any{"orderbook": orderbook}
	return t.jsonResponse(http.StatusOK, body)
}

func (t *MockTransport) handleGetTrades(ticker string, limit int) *http.Response {
	if strings.HasPrefix(ticker, "INVALID-") {
		return t.errorResponse(http.StatusNotFound, "market not found")
	}
	var trades []Trade
	if strings.HasPrefix(ticker, "MOCK-") {
		trades = GenerateMockTrades(ticker, limit)
	} else {
		trades = GetMockTrades(ticker, limit)
	}
	body := map[string]any{"trades": trades}
	return t.jsonResponse(http.StatusOK, body)
}

func (t *MockTransport) jsonResponse(status int, body any) *http.Response {
	data, _ := json.Marshal(body)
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

func (t *MockTransport) errorResponse(status int, message string) *http.Response {
	body := map[string]string{"error": message}
	return t.jsonResponse(status, body)
}
