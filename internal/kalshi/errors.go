package kalshi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// Sentinel errors for common cases
var (
	ErrNotFound    = errors.New("not found")
	ErrCircuitOpen = errors.New("circuit breaker is open")
)

// ErrorKind categorizes API errors for handling decisions
type ErrorKind int

const (
	ErrKindUnknown ErrorKind = iota
	ErrKindNotFound
	ErrKindRateLimited
	ErrKindServerError
	ErrKindTimeout
	ErrKindCanceled
	ErrKindNetwork
	ErrKindCircuitOpen
)

func (k ErrorKind) String() string {
	switch k {
	case ErrKindNotFound:
		return "not_found"
	case ErrKindRateLimited:
		return "rate_limited"
	case ErrKindServerError:
		return "server_error"
	case ErrKindTimeout:
		return "timeout"
	case ErrKindCanceled:
		return "canceled"
	case ErrKindNetwork:
		return "network"
	case ErrKindCircuitOpen:
		return "circuit_open"
	default:
		return "unknown"
	}
}

// APIError represents an error from the Kalshi API with rich context
type APIError struct {
	Op         string        // operation name (GetMarket, GetOrderbook, etc.)
	Ticker     string        // optional resource identifier
	StatusCode int           // HTTP status code (0 if no response)
	Kind       ErrorKind     // categorized error type
	RetryAfter time.Duration // from Retry-After header if present
	Err        error         // underlying error
}

func (e *APIError) Error() string {
	if e.Ticker != "" {
		if e.StatusCode > 0 {
			return fmt.Sprintf("%s %s: %s (status %d)", e.Op, e.Ticker, e.Kind, e.StatusCode)
		}
		return fmt.Sprintf("%s %s: %s: %v", e.Op, e.Ticker, e.Kind, e.Err)
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s: %s (status %d)", e.Op, e.Kind, e.StatusCode)
	}
	return fmt.Sprintf("%s: %s: %v", e.Op, e.Kind, e.Err)
}

func (e *APIError) Unwrap() error {
	return e.Err
}

// IsRetryable returns true if the error represents a transient failure
func (e *APIError) IsRetryable() bool {
	switch e.Kind {
	case ErrKindRateLimited, ErrKindServerError, ErrKindTimeout, ErrKindNetwork:
		return true
	default:
		return false
	}
}

// IsNotFound returns true if the resource was not found
func (e *APIError) IsNotFound() bool {
	return e.Kind == ErrKindNotFound
}

// IsRateLimited returns true if we hit rate limits
func (e *APIError) IsRateLimited() bool {
	return e.Kind == ErrKindRateLimited
}

// IsCircuitOpen returns true if circuit breaker rejected the request
func (e *APIError) IsCircuitOpen() bool {
	return e.Kind == ErrKindCircuitOpen
}

// IsServerError returns true for 5xx errors
func (e *APIError) IsServerError() bool {
	return e.Kind == ErrKindServerError
}

// classifyError determines the ErrorKind from an underlying error
func classifyError(err error) ErrorKind {
	if err == nil {
		return ErrKindUnknown
	}

	// Check for context errors
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrKindTimeout
	}
	if errors.Is(err, context.Canceled) {
		return ErrKindCanceled
	}

	// Check for network errors
	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return ErrKindTimeout
		}
		return ErrKindNetwork
	}

	// Check for DNS errors
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ErrKindNetwork
	}

	// Check for connection refused, etc.
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return ErrKindNetwork
	}

	return ErrKindUnknown
}

// classifyStatusCode determines the ErrorKind from an HTTP status code
func classifyStatusCode(statusCode int) ErrorKind {
	switch {
	case statusCode == 404:
		return ErrKindNotFound
	case statusCode == 429:
		return ErrKindRateLimited
	case statusCode >= 500 && statusCode < 600:
		return ErrKindServerError
	default:
		return ErrKindUnknown
	}
}
