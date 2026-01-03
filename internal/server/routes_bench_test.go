package server

import (
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

// newBenchmarkClient creates a kalshi.Client with mock transport for benchmarking
func newBenchmarkClient() *kalshi.Client {
	transport := kalshi.NewMockTransport(kalshi.MockConfig{
		Latency:   0,
		Jitter:    0,
		ErrorRate: 0, // No errors for pure performance testing
	})

	client, _ := kalshi.NewClient(
		"http://mock",
		10*time.Second,
		10000,
		slog.Default(),
		kalshi.WithTransport(transport),
	)
	return client
}

func BenchmarkMarketEndpoint(b *testing.B) {
	client := newBenchmarkClient()
	defer client.Close()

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

	router := setupRoutes(slog.Default(), keyStore, client)

	req := httptest.NewRequest("GET", "/v1/markets/BTC-50K", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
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

	router := setupRoutes(slog.Default(), keyStore, client)
	req := httptest.NewRequest("GET", "/health", nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

func BenchmarkAuthMiddleware(b *testing.B) {
	client := newBenchmarkClient()
	defer client.Close()

	keyStore := &KeyStore{
		keys: map[string]KeyInfo{
			"bench-key": {ID: "bench", Name: "benchmark", CreatedAt: time.Now()},
		},
		logger: slog.Default(),
	}

	router := setupRoutes(slog.Default(), keyStore, client)
	req := httptest.NewRequest("GET", "/v1/markets/BTC-50K", nil)
	req.Header.Set("Authorization", "Bearer bench-key")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
}

// BenchmarkMarketEndpointParallel tests concurrent request handling
func BenchmarkMarketEndpointParallel(b *testing.B) {
	client := newBenchmarkClient()
	defer client.Close()

	keyStore := &KeyStore{
		keys: map[string]KeyInfo{
			"bench-key": {ID: "bench", Name: "benchmark", CreatedAt: time.Now()},
		},
		logger: slog.Default(),
	}

	router := setupRoutes(slog.Default(), keyStore, client)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req := httptest.NewRequest("GET", "/v1/markets/BTC-50K", nil)
			req.Header.Set("Authorization", "Bearer bench-key")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
		}
	})
}
