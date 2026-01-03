package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/xevion/go-kalshi-gateway/internal"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

func setupLogger() *slog.Logger {
	env := os.Getenv("ENV")
	if env == "" {
		env = "production"
	}

	level := slog.LevelInfo
	if logLevel := os.Getenv("LOG_LEVEL"); logLevel != "" {
		switch strings.ToUpper(logLevel) {
		case "DEBUG":
			level = slog.LevelDebug
		case "INFO":
			level = slog.LevelInfo
		case "WARN":
			level = slog.LevelWarn
		case "ERROR":
			level = slog.LevelError
		}
	} else if env == "development" {
		level = slog.LevelDebug
	}

	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if env == "development" {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.New(handler)
}

func loggingMiddleware(logger *slog.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			duration := time.Since(start)
			status := ww.Status()

			if status >= 200 && status < 400 {
				logger.Debug("request",
					"method", r.Method,
					"path", r.URL.Path,
					"status", status,
					"duration", duration,
					"ip", r.RemoteAddr,
				)
			} else {
				logger.Warn("request",
					"method", r.Method,
					"path", r.URL.Path,
					"status", status,
					"duration", duration,
					"ip", r.RemoteAddr,
				)
			}
		})
	}
}

func main() {
	logger := setupLogger()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	host := os.Getenv("HOST")
	if host == "" {
		env := os.Getenv("ENV")
		if env == "development" {
			host = "localhost"
		} else {
			host = "0.0.0.0"
		}
	}

	kalshiURL := os.Getenv("KALSHI_BASE_URL")
	if kalshiURL == "" {
		kalshiURL = "https://api.elections.kalshi.com/trade-api/v2"
	}

	logger.Debug("configuration",
		"env", os.Getenv("ENV"),
		"host", host,
		"port", port,
		"kalshi_url", kalshiURL,
	)

	kalshiClient := kalshi.NewClient(kalshiURL, 10*time.Second, logger)
	defer kalshiClient.Close()

	appCache, err := internal.NewCache(10000)
	if err != nil {
		logger.Error("failed to create cache", "error", err)
		os.Exit(1)
	}
	defer appCache.Close()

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

	r.Route("/v1", func(r chi.Router) {
		r.Get("/markets/{ticker}", func(w http.ResponseWriter, r *http.Request) {
			ticker := chi.URLParam(r, "ticker")
			if ticker == "" {
				jsonError(w, "ticker required", http.StatusBadRequest)
				return
			}

			cacheKey := "market:" + ticker
			if cached, found := appCache.Get(cacheKey); found {
				logger.Debug("cache hit", "ticker", ticker)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Cache", "HIT")
				if err := json.NewEncoder(w).Encode(cached); err != nil {
					logger.Error("failed to encode cached response", "error", err)
				}
				return
			}

			logger.Debug("cache miss", "ticker", ticker)
			market, err := kalshiClient.GetMarket(r.Context(), ticker)
			if err != nil {
				if err == kalshi.ErrNotFound {
					jsonError(w, "market not found", http.StatusNotFound)
					return
				}
				logger.Error("failed to fetch market", "ticker", ticker, "error", err)
				jsonError(w, "internal server error", http.StatusInternalServerError)
				return
			}

			appCache.Set(cacheKey, market, 30*time.Second)

			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache", "MISS")
			if err := json.NewEncoder(w).Encode(market); err != nil {
				logger.Error("failed to encode response", "error", err)
			}
		})
	})

	addr := host + ":" + port
	logger.Info("starting server", "addr", addr)
	logger.Debug("server ready", "url", "http://"+host+":"+port)

	if err := http.ListenAndServe(addr, r); err != nil {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}
}
