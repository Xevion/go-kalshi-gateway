package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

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
