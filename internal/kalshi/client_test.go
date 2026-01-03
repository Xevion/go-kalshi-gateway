package kalshi_test

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
	"github.com/xevion/go-kalshi-gateway/internal/mock"
)

func ptr[T any](v T) *T { return &v }

func newTestClient(t *testing.T, transport *mock.Transport, opts ...kalshi.ClientOption) *kalshi.Client {
	t.Helper()
	allOpts := append([]kalshi.ClientOption{
		kalshi.WithTransport(transport),
		kalshi.WithCacheTTLMultiplier(0), // disable cache for testing
	}, opts...)

	client, err := kalshi.NewClient(
		"http://mock",
		10*time.Second,
		1000,
		slog.Default(),
		allOpts...,
	)
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	return client
}

func TestClient_RetryOnServerError(t *testing.T) {
	// Transport fails first 2 requests with 500, then succeeds
	transport := mock.NewTransport(mock.MockConfig{
		FailFirstN: 2,
		StatusCode: ptr(http.StatusInternalServerError),
	})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.ResilienceConfig{
		RetryCount:            3,
		RetryWaitTime:         1 * time.Millisecond, // fast for tests
		RetryMaxWaitTime:      5 * time.Millisecond,
		CircuitBreakerEnabled: false,
	}))

	market, err := client.GetMarket(context.Background(), "BTC-50K")
	require.NoError(t, err)
	assert.NotNil(t, market)

	// 2 failures + 1 success = 3 requests
	assert.Equal(t, 3, transport.RequestCount())
}

func TestClient_NoRetryOnClientError(t *testing.T) {
	// 400 errors should not be retried
	transport := mock.NewTransport(mock.MockConfig{
		StatusCode: ptr(http.StatusBadRequest),
	})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.ResilienceConfig{
		RetryCount:            3,
		RetryWaitTime:         1 * time.Millisecond,
		RetryMaxWaitTime:      5 * time.Millisecond,
		CircuitBreakerEnabled: false,
	}))

	_, err := client.GetMarket(context.Background(), "BTC-50K")
	require.Error(t, err)

	// Should only make 1 request (no retries for 4xx)
	assert.Equal(t, 1, transport.RequestCount())
}

func TestClient_RetryOn429(t *testing.T) {
	// 429 should be retried (no Retry-After header = use normal backoff)
	transport := mock.NewTransport(mock.MockConfig{
		FailFirstN: 1,
		StatusCode: ptr(http.StatusTooManyRequests),
	})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.ResilienceConfig{
		RetryCount:            2,
		RetryWaitTime:         1 * time.Millisecond,
		RetryMaxWaitTime:      5 * time.Millisecond,
		CircuitBreakerEnabled: false,
	}))

	market, err := client.GetMarket(context.Background(), "BTC-50K")
	require.NoError(t, err)
	assert.NotNil(t, market)

	// 1 failure (429) + 1 success = 2 requests
	assert.Equal(t, 2, transport.RequestCount())
}

func TestClient_MaxRetriesExhausted(t *testing.T) {
	// Always fail - should exhaust retries
	transport := mock.NewTransport(mock.MockConfig{
		StatusCode: ptr(http.StatusServiceUnavailable),
	})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.ResilienceConfig{
		RetryCount:            2,
		RetryWaitTime:         1 * time.Millisecond,
		RetryMaxWaitTime:      5 * time.Millisecond,
		CircuitBreakerEnabled: false,
	}))

	_, err := client.GetMarket(context.Background(), "BTC-50K")
	require.Error(t, err)

	// Initial + 2 retries = 3 requests
	assert.Equal(t, 3, transport.RequestCount())

	var apiErr *kalshi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.True(t, apiErr.IsServerError())
}

func TestClient_CircuitBreakerOpens(t *testing.T) {
	// Always fail with 500
	transport := mock.NewTransport(mock.MockConfig{
		StatusCode: ptr(http.StatusInternalServerError),
	})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.ResilienceConfig{
		RetryCount:                     0, // no retries to speed up test
		CircuitBreakerEnabled:          true,
		CircuitBreakerFailureThreshold: 3,
		CircuitBreakerSuccessThreshold: 2,
		CircuitBreakerTimeout:          1 * time.Second,
	}))

	// Trigger failures to open circuit
	for range 3 {
		_, err := client.GetMarket(context.Background(), "BTC-50K")
		require.Error(t, err)
	}

	// Next request should fail immediately with circuit open
	_, err := client.GetMarket(context.Background(), "BTC-50K")
	require.Error(t, err)

	var apiErr *kalshi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.True(t, apiErr.IsCircuitOpen())
}

func TestClient_CircuitBreakerRecovery(t *testing.T) {
	transport := mock.NewTransport(mock.MockConfig{
		FailFirstN: 3, // fail first 3, then succeed
		StatusCode: ptr(http.StatusInternalServerError),
	})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.ResilienceConfig{
		RetryCount:                     0,
		CircuitBreakerEnabled:          true,
		CircuitBreakerFailureThreshold: 3,
		CircuitBreakerSuccessThreshold: 1,
		CircuitBreakerTimeout:          50 * time.Millisecond, // short for test
	}))

	// Trigger failures to open circuit
	for range 3 {
		client.GetMarket(context.Background(), "BTC-50K")
	}

	// Circuit should be open, requests fail fast
	_, err := client.GetMarket(context.Background(), "BTC-50K")
	require.Error(t, err)
	var apiErr *kalshi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.True(t, apiErr.IsCircuitOpen())

	// Wait for circuit to go half-open
	time.Sleep(60 * time.Millisecond)

	// Now requests should go through (and succeed since FailFirstN exhausted)
	market, err := client.GetMarket(context.Background(), "BTC-50K")
	require.NoError(t, err)
	assert.NotNil(t, market)
}

func TestClient_NotFoundError(t *testing.T) {
	transport := mock.NewTransport(mock.MockConfig{})

	client := newTestClient(t, transport, kalshi.WithResilience(kalshi.NoResilience()))

	_, err := client.GetMarket(context.Background(), "INVALID-TICKER")
	require.Error(t, err)
	assert.ErrorIs(t, err, kalshi.ErrNotFound)

	// NotFound should not retry
	assert.Equal(t, 1, transport.RequestCount())
}

func TestErrorKind_Classification(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   kalshi.ErrorKind
	}{
		{"not found", 404, kalshi.ErrKindNotFound},
		{"rate limited", 429, kalshi.ErrKindRateLimited},
		{"internal error", 500, kalshi.ErrKindServerError},
		{"bad gateway", 502, kalshi.ErrKindServerError},
		{"service unavailable", 503, kalshi.ErrKindServerError},
		{"gateway timeout", 504, kalshi.ErrKindServerError},
		{"bad request", 400, kalshi.ErrKindUnknown},
		{"unauthorized", 401, kalshi.ErrKindUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport := mock.NewTransport(mock.MockConfig{
				StatusCode: ptr(tt.status),
			})

			client := newTestClient(t, transport, kalshi.WithResilience(kalshi.NoResilience()))

			_, err := client.GetMarket(context.Background(), "TEST")
			if tt.status == 404 {
				assert.ErrorIs(t, err, kalshi.ErrNotFound)
				return
			}

			require.Error(t, err)
			var apiErr *kalshi.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tt.want, apiErr.Kind, "expected %s, got %s", tt.want, apiErr.Kind)
		})
	}
}

func TestAPIError_Methods(t *testing.T) {
	tests := []struct {
		kind        kalshi.ErrorKind
		isRetryable bool
		isNotFound  bool
		isRateLimit bool
		isCircuit   bool
		isServer    bool
	}{
		{kalshi.ErrKindNotFound, false, true, false, false, false},
		{kalshi.ErrKindRateLimited, true, false, true, false, false},
		{kalshi.ErrKindServerError, true, false, false, false, true},
		{kalshi.ErrKindTimeout, true, false, false, false, false},
		{kalshi.ErrKindCanceled, false, false, false, false, false},
		{kalshi.ErrKindNetwork, true, false, false, false, false},
		{kalshi.ErrKindCircuitOpen, false, false, false, true, false},
		{kalshi.ErrKindUnknown, false, false, false, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.kind.String(), func(t *testing.T) {
			err := &kalshi.APIError{Kind: tt.kind}
			assert.Equal(t, tt.isRetryable, err.IsRetryable())
			assert.Equal(t, tt.isNotFound, err.IsNotFound())
			assert.Equal(t, tt.isRateLimit, err.IsRateLimited())
			assert.Equal(t, tt.isCircuit, err.IsCircuitOpen())
			assert.Equal(t, tt.isServer, err.IsServerError())
		})
	}
}

func TestNoResilience_DisablesAllFeatures(t *testing.T) {
	cfg := kalshi.NoResilience()
	assert.Equal(t, 0, cfg.RetryCount)
	assert.False(t, cfg.CircuitBreakerEnabled)
}

func TestDefaultResilienceConfig_HasReasonableDefaults(t *testing.T) {
	cfg := kalshi.DefaultResilienceConfig()

	assert.Equal(t, 3, cfg.RetryCount)
	assert.Equal(t, 100*time.Millisecond, cfg.RetryWaitTime)
	assert.Equal(t, 2*time.Second, cfg.RetryMaxWaitTime)
	assert.True(t, cfg.CircuitBreakerEnabled)
	assert.Equal(t, 5, cfg.CircuitBreakerFailureThreshold)
	assert.Equal(t, 2, cfg.CircuitBreakerSuccessThreshold)
	assert.Equal(t, 30*time.Second, cfg.CircuitBreakerTimeout)
}
