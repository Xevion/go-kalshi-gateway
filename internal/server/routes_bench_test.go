package server

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
	"github.com/xevion/go-kalshi-gateway/internal/mock"
)

func newBenchmarkClient() *kalshi.Client {
	transport := mock.NewTransport(mock.MockConfig{})

	client, _ := kalshi.NewClient(
		"http://mock",
		10*time.Second,
		10000,
		slog.Default(),
		kalshi.WithTransport(transport),
	)
	return client
}

func setupBenchmarkRouter(b *testing.B) *chi.Mux {
	b.Helper()

	client := newBenchmarkClient()
	b.Cleanup(func() { client.Close() })

	keyStore := &KeyStore{
		keys: map[string]KeyInfo{
			"bench-key": {
				ID:        "bench-id",
				Name:      "benchmark",
				CreatedAt: time.Now(),
			},
		},
		logger: slog.Default(),
	}
	rateLimiter := NewRateLimiter(1000000, 1000000, slog.Default())

	return setupRoutes(slog.Default(), keyStore, client, rateLimiter)
}

func BenchmarkMarketEndpoint(b *testing.B) {
	router := setupBenchmarkRouter(b)

	req := httptest.NewRequest("GET", "/v1/markets/BTC-50K", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkHealthEndpoint(b *testing.B) {
	client := newBenchmarkClient()
	defer client.Close()

	keyStore := &KeyStore{
		keys:   make(map[string]KeyInfo),
		logger: slog.Default(),
	}

	rateLimiter := NewRateLimiter(1000000, 1000000, slog.Default())
	router := setupRoutes(slog.Default(), keyStore, client, rateLimiter)
	req := httptest.NewRequest("GET", "/health", nil)

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkAuthMiddleware(b *testing.B) {
	keyStore := &KeyStore{
		keys: map[string]KeyInfo{
			"bench-key": {
				ID:        "bench-id",
				Name:      "benchmark",
				CreatedAt: time.Now(),
			},
		},
		logger: slog.Default(),
	}

	// Minimal no-op handler to isolate middleware cost
	noopHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := keyStore.Middleware()(noopHandler)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
	}
}

func BenchmarkMarketEndpointParallel(b *testing.B) {
	router := setupBenchmarkRouter(b)

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req := httptest.NewRequest("GET", "/v1/markets/BTC-50K", nil)
			req.Header.Set("Authorization", "Bearer bench-key")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
		}
	})
}

func BenchmarkListMarketsEndpoint(b *testing.B) {
	router := setupBenchmarkRouter(b)

	req := httptest.NewRequest("GET", "/v1/markets?limit=10", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkSeriesByCategoryEndpoint(b *testing.B) {
	router := setupBenchmarkRouter(b)

	req := httptest.NewRequest("GET", "/v1/categories/Economics/series", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkEventOverviewEndpoint(b *testing.B) {
	router := setupBenchmarkRouter(b)

	req := httptest.NewRequest("GET", "/v1/events/KXBTC-25JAN03/overview", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkExchangeStatusEndpoint(b *testing.B) {
	router := setupBenchmarkRouter(b)

	req := httptest.NewRequest("GET", "/v1/exchange/status", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkCategoriesEndpoint(b *testing.B) {
	router := setupBenchmarkRouter(b)

	req := httptest.NewRequest("GET", "/v1/categories", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	for b.Loop() {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}
