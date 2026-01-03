package kalshi

import "time"

// ResilienceConfig controls retry and circuit breaker behavior
type ResilienceConfig struct {
	// Retry settings
	RetryCount       int           // max retry attempts (0 = no retries)
	RetryWaitTime    time.Duration // initial backoff delay
	RetryMaxWaitTime time.Duration // maximum backoff delay

	// Circuit breaker settings
	CircuitBreakerEnabled          bool          // enable/disable circuit breaker
	CircuitBreakerTimeout          time.Duration // time in open state before half-open probe
	CircuitBreakerFailureThreshold int           // consecutive failures to trip open
	CircuitBreakerSuccessThreshold int           // successes in half-open to close
}

// DefaultResilienceConfig returns production-ready defaults
func DefaultResilienceConfig() ResilienceConfig {
	return ResilienceConfig{
		// Retry: 3 attempts with exponential backoff 100ms -> 200ms -> 400ms (capped at 2s)
		RetryCount:       3,
		RetryWaitTime:    100 * time.Millisecond,
		RetryMaxWaitTime: 2 * time.Second,

		// Circuit breaker: opens after 5 failures, stays open 30s, needs 2 successes to close
		CircuitBreakerEnabled:          true,
		CircuitBreakerTimeout:          30 * time.Second,
		CircuitBreakerFailureThreshold: 5,
		CircuitBreakerSuccessThreshold: 2,
	}
}

// NoResilience returns a config with all resilience features disabled
func NoResilience() ResilienceConfig {
	return ResilienceConfig{
		RetryCount:            0,
		CircuitBreakerEnabled: false,
	}
}
