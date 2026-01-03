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

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(loggingMiddleware(logger))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	addr := host + ":" + port
	logger.Info("starting server", "addr", addr)
	logger.Debug("server ready", "url", "http://"+host+":"+port)

	if err := http.ListenAndServe(addr, r); err != nil {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}
}
