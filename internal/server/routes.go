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
					logger.Error("categories fetch failed", "error", err)
					JSONError(w, logger, "internal server error", http.StatusInternalServerError)
					return
				}
				JSONOk(w, logger, map[string]any{"categories": categories})
			})
			r.Get("/exchange/status", func(w http.ResponseWriter, r *http.Request) {
				status, err := client.GetExchangeStatus(r.Context())
				if err != nil {
					logger.Error("exchange status fetch failed", "error", err)
					JSONError(w, logger, "internal server error", http.StatusInternalServerError)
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
			if errors.Is(err, kalshi.ErrNotFound) {
				JSONError(w, logger, "market not found", http.StatusNotFound)
				return
			}
			logger.Error("failed to fetch market", "ticker", ticker, "error", err)
			JSONError(w, logger, "internal server error", http.StatusInternalServerError)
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
			logger.Error("failed to fetch markets", "error", err)
			JSONError(w, logger, "internal server error", http.StatusInternalServerError)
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
			if errors.Is(err, kalshi.ErrNotFound) {
				JSONError(w, logger, "category not found", http.StatusNotFound)
				return
			}
			logger.Error("failed to fetch series", "category", category, "error", err)
			JSONError(w, logger, "internal server error", http.StatusInternalServerError)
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
			if errors.Is(err, kalshi.ErrNotFound) {
				JSONError(w, logger, "event not found", http.StatusNotFound)
				return
			}
			logger.Error("failed to fetch event overview", "eventTicker", eventTicker, "error", err)
			JSONError(w, logger, "internal server error", http.StatusInternalServerError)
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
