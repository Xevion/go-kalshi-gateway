package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

type DataFetcher interface {
	GetRichMarket(ctx context.Context, ticker string) (*kalshi.RichMarket, error)
	GetSeriesByCategory(ctx context.Context, category string, cursor string, limit int) ([]kalshi.Series, string, error)
	GetEventOverview(ctx context.Context, eventTicker string) (*kalshi.EventOverview, error)
	GetExchangeStatus(ctx context.Context) (*kalshi.ExchangeStatus, error)
	GetMarkets(ctx context.Context, params kalshi.MarketListParams) ([]kalshi.Market, string, error)
	GetCategories(ctx context.Context) (kalshi.CategoriesTags, error)
}

func setupRoutes(logger *slog.Logger, keyStore *KeyStore, client DataFetcher) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(loggingMiddleware(logger))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		JSONError(w, logger, "route not found", http.StatusNotFound)
	})

	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		JSONError(w, logger, "method not allowed", http.StatusMethodNotAllowed)
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		JSONOk(w, logger, map[string]string{"status": "ok"})
	})

	r.Group(func(r chi.Router) {
		r.Use(keyStore.Middleware())

		r.Route("/v1", func(r chi.Router) {
			r.Get("/markets/{ticker}", handleGetMarket(logger, client))
			r.Get("/markets", handleListMarkets(logger, client))
			r.Get("/categories/{category}/series", handleGetSeriesByCategory(logger, client))
			r.Get("/events/{eventTicker}/overview", handleGetEventOverview(logger, client))

			// Simple endpoints inlined
			r.Get("/categories", func(w http.ResponseWriter, r *http.Request) {
				categories, err := client.GetCategories(r.Context())
				if err != nil {
					handleUpstreamError(w, logger, err, "endpoint", "categories")
					return
				}
				JSONOk(w, logger, map[string]any{"categories": categories})
			})
			r.Get("/exchange/status", func(w http.ResponseWriter, r *http.Request) {
				status, err := client.GetExchangeStatus(r.Context())
				if err != nil {
					handleUpstreamError(w, logger, err, "endpoint", "exchange/status")
					return
				}
				JSONOk(w, logger, status)
			})
		})
	})

	return r
}

func handleGetMarket(logger *slog.Logger, client DataFetcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ticker := chi.URLParam(r, "ticker")
		if ticker == "" {
			JSONError(w, logger, "ticker required", http.StatusBadRequest)
			return
		}

		rich, err := client.GetRichMarket(r.Context(), ticker)
		if err != nil {
			handleUpstreamError(w, logger, err, "ticker", ticker)
			return
		}

		JSONOk(w, logger, rich)
	}
}

func handleListMarkets(logger *slog.Logger, client DataFetcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := kalshi.MarketListParams{
			Status:       r.URL.Query().Get("status"),
			EventTicker:  r.URL.Query().Get("event_ticker"),
			SeriesTicker: r.URL.Query().Get("series_ticker"),
			Cursor:       r.URL.Query().Get("cursor"),
			Limit:        parseLimit(r.URL.Query().Get("limit")),
		}

		markets, cursor, err := client.GetMarkets(r.Context(), params)
		if err != nil {
			handleUpstreamError(w, logger, err, "endpoint", "markets")
			return
		}

		JSONOk(w, logger, map[string]any{
			"markets": markets,
			"cursor":  cursor,
		})
	}
}

func handleGetSeriesByCategory(logger *slog.Logger, client DataFetcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		category := chi.URLParam(r, "category")
		if category == "" {
			JSONError(w, logger, "category required", http.StatusBadRequest)
			return
		}

		cursor := r.URL.Query().Get("cursor")
		limit := parseLimit(r.URL.Query().Get("limit"))

		series, nextCursor, err := client.GetSeriesByCategory(r.Context(), category, cursor, limit)
		if err != nil {
			handleUpstreamError(w, logger, err, "category", category)
			return
		}

		JSONOk(w, logger, map[string]any{
			"series": series,
			"cursor": nextCursor,
		})
	}
}

func handleGetEventOverview(logger *slog.Logger, client DataFetcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		eventTicker := chi.URLParam(r, "eventTicker")
		if eventTicker == "" {
			JSONError(w, logger, "event ticker required", http.StatusBadRequest)
			return
		}

		overview, err := client.GetEventOverview(r.Context(), eventTicker)
		if err != nil {
			handleUpstreamError(w, logger, err, "eventTicker", eventTicker)
			return
		}

		JSONOk(w, logger, overview)
	}
}

func parseLimit(s string) int {
	if s == "" {
		return 0
	}
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return 0
}

// handleUpstreamError handles errors from the Kalshi client with appropriate
// HTTP responses based on error type
func handleUpstreamError(w http.ResponseWriter, logger *slog.Logger, err error, resourceKey, resourceValue string) {
	// Check for sentinel not found error
	if errors.Is(err, kalshi.ErrNotFound) {
		JSONError(w, logger, "not found", http.StatusNotFound)
		return
	}

	// Check for rich API error
	var apiErr *kalshi.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.IsNotFound():
			JSONError(w, logger, "not found", http.StatusNotFound)
		case apiErr.IsCircuitOpen():
			logger.Warn("circuit breaker open", resourceKey, resourceValue)
			JSONError(w, logger, "service temporarily unavailable", http.StatusServiceUnavailable)
		case apiErr.IsRateLimited():
			logger.Warn("upstream rate limited", resourceKey, resourceValue, "retry_after", apiErr.RetryAfter)
			JSONError(w, logger, "service temporarily unavailable", http.StatusServiceUnavailable)
		case apiErr.IsServerError():
			logger.Error("upstream server error", resourceKey, resourceValue, "error", err)
			JSONError(w, logger, "upstream error", http.StatusBadGateway)
		default:
			logger.Error("upstream error", resourceKey, resourceValue, "error", err)
			JSONError(w, logger, "internal server error", http.StatusInternalServerError)
		}
		return
	}

	// Fallback for unexpected errors
	logger.Error("unexpected error", resourceKey, resourceValue, "error", err)
	JSONError(w, logger, "internal server error", http.StatusInternalServerError)
}
