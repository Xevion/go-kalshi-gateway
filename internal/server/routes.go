package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

func setupRoutes(logger *slog.Logger, keyStore *KeyStore, kalshiClient kalshi.MarketFetcher) *chi.Mux {
	jsonError := func(w http.ResponseWriter, message string, status int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": message})
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(loggingMiddleware(logger))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		jsonError(w, "route not found", http.StatusNotFound)
	})

	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	r.Group(func(r chi.Router) {
		r.Use(keyStore.Middleware())

		r.Route("/v1", func(r chi.Router) {
			r.Get("/markets/{ticker}", func(w http.ResponseWriter, r *http.Request) {
				ticker := chi.URLParam(r, "ticker")
				if ticker == "" {
					jsonError(w, "ticker required", http.StatusBadRequest)
					return
				}

				rich, err := kalshiClient.GetRichMarket(r.Context(), ticker)
				if err != nil {
					if errors.Is(err, kalshi.ErrNotFound) {
						jsonError(w, "market not found", http.StatusNotFound)
						return
					}
					logger.Error("failed to fetch market", "ticker", ticker, "error", err)
					jsonError(w, "internal server error", http.StatusInternalServerError)
					return
				}

				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(rich)
			})
		})
	})

	return r
}
