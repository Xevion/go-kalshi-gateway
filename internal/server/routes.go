package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

// MarketFetcher defines the interface for fetching market data.
type MarketFetcher interface {
	GetRichMarket(ctx context.Context, ticker string) (*kalshi.RichMarket, error)
}

func setupRoutes(logger *slog.Logger, keyStore *KeyStore, kalshiClient MarketFetcher) *chi.Mux {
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
			r.Get("/markets/{ticker}", func(w http.ResponseWriter, r *http.Request) {
				ticker := chi.URLParam(r, "ticker")
				if ticker == "" {
					JSONError(w, logger, "ticker required", http.StatusBadRequest)
					return
				}

				rich, err := kalshiClient.GetRichMarket(r.Context(), ticker)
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
			})
		})
	})

	return r
}
