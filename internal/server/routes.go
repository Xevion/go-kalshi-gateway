package server

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
	"github.com/xevion/go-kalshi-gateway/internal/static"
)

type DataFetcher interface {
	GetRichMarket(ctx context.Context, ticker string) (*kalshi.RichMarket, error)
	GetSeriesByCategory(ctx context.Context, category string, cursor string, limit int) ([]kalshi.Series, string, error)
	GetEventOverview(ctx context.Context, eventTicker string) (*kalshi.EventOverview, error)
	GetExchangeStatus(ctx context.Context) (*kalshi.ExchangeStatus, error)
	GetMarkets(ctx context.Context, params kalshi.MarketListParams) ([]kalshi.Market, string, error)
	GetCategories(ctx context.Context) (kalshi.CategoriesTags, error)
}

func setupRoutes(logger *slog.Logger, keyStore *KeyStore, client DataFetcher, rateLimiter *RateLimiter) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)
	r.Use(loggingMiddleware(logger))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		JSONOk(w, logger, map[string]string{"status": "ok"})
	})

	r.Group(func(r chi.Router) {
		r.Use(keyStore.Middleware())
		r.Use(rateLimiter.Middleware()) // Key-based rate limiting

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

	// Static file serving for frontend (SPA)
	r.Get("/*", staticFileHandler(logger))

	return r
}

func staticFileHandler(logger *slog.Logger) http.HandlerFunc {
	// Get the embedded filesystem, stripping the "dist" prefix
	staticFS, err := fs.Sub(static.Files, "dist")
	if err != nil {
		logger.Error("failed to create static filesystem", "error", err)
		return func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "static files not available", http.StatusInternalServerError)
		}
	}

	return func(w http.ResponseWriter, r *http.Request) {
		// Clean the path
		reqPath := strings.TrimPrefix(r.URL.Path, "/")
		if reqPath == "" {
			reqPath = "index.html"
		}

		// Try to open the file
		file, err := staticFS.Open(reqPath)
		if err != nil {
			// File not found, serve index.html for SPA routing
			file, err = staticFS.Open("index.html")
			if err != nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			reqPath = "index.html"
		}
		defer file.Close()

		// Get file info
		stat, err := file.Stat()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		// If it's a directory, try index.html
		if stat.IsDir() {
			file.Close()
			indexPath := path.Join(reqPath, "index.html")
			file, err = staticFS.Open(indexPath)
			if err != nil {
				// Fallback to root index.html for SPA
				file, err = staticFS.Open("index.html")
				if err != nil {
					http.Error(w, "not found", http.StatusNotFound)
					return
				}
				reqPath = "index.html"
			} else {
				reqPath = indexPath
			}
			stat, _ = file.Stat()
		}

		// Set content type based on extension
		contentType := getContentType(reqPath)
		w.Header().Set("Content-Type", contentType)

		// For assets, set cache headers
		if strings.HasPrefix(reqPath, "_app/") || strings.HasSuffix(reqPath, ".js") || strings.HasSuffix(reqPath, ".css") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}

		// Serve the file
		if seeker, ok := file.(io.ReadSeeker); ok {
			http.ServeContent(w, r, stat.Name(), stat.ModTime(), seeker)
		} else {
			// Fallback for non-seekable files
			w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
			io.Copy(w, file)
		}
	}
}

func getContentType(filePath string) string {
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	default:
		return "application/octet-stream"
	}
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
