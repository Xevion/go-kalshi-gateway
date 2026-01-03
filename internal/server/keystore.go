package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

type authContextKey struct{}

// KeyInfo stores metadata about an API key.
type KeyInfo struct {
	ID        string
	Name      string
	CreatedAt time.Time
	Metadata  map[string]string
}

// KeyStore provides concurrent-safe API key storage and validation.
type KeyStore struct {
	mu     sync.RWMutex
	keys   map[string]KeyInfo
	logger *slog.Logger
}

func NewKeyStore(logger *slog.Logger) *KeyStore {
	env := os.Getenv("ENV")
	isDev := env == "development"

	keys := parseAPIKeys(os.Getenv("API_KEYS"))

	if isDev {
		keys[defaultDevKey] = KeyInfo{
			ID:        "dev-mode",
			Name:      "development",
			CreatedAt: time.Now(),
			Metadata:  map[string]string{"mode": "development"},
		}
		logger.Debug("dev mode enabled, 'dev-key' is valid")
	}

	if !isDev && len(keys) == 0 {
		logger.Warn("no API keys configured in production mode")
	}

	logger.Debug("key store initialized", "key_count", len(keys))

	return &KeyStore{
		keys:   keys,
		logger: logger,
	}
}


func (ks *KeyStore) Validate(key string) (KeyInfo, bool) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	info, ok := ks.keys[key]
	return info, ok
}

func (ks *KeyStore) Count() int {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	return len(ks.keys)
}

func GetKeyInfo(ctx context.Context) (KeyInfo, bool) {
	info, ok := ctx.Value(authContextKey{}).(KeyInfo)
	return info, ok
}

func parseAPIKeys(envValue string) map[string]KeyInfo {
	keys := make(map[string]KeyInfo)
	if envValue == "" {
		return keys
	}

	for entry := range strings.SplitSeq(envValue, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		var name, key string
		if idx := strings.Index(entry, ":"); idx > 0 {
			name = entry[:idx]
			key = entry[idx+1:]
		} else {
			key = entry
			name = ""
		}

		if key == "" {
			continue
		}

		info := KeyInfo{
			ID:        hashAPIKey(key),
			Name:      name,
			CreatedAt: time.Now(),
			Metadata:  make(map[string]string),
		}
		keys[key] = info
	}
	return keys
}

func hashAPIKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])[:8]
}

func (ks *KeyStore) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get("Authorization")

			if auth == "" {
				ks.respondUnauthorized(w, r, "missing authorization header")
				return
			}

			if !strings.HasPrefix(auth, "Bearer ") {
				ks.respondUnauthorized(w, r, "invalid authorization format")
				return
			}

			key := strings.TrimPrefix(auth, "Bearer ")
			if key == "" {
				ks.respondUnauthorized(w, r, "empty api key")
				return
			}

			info, valid := ks.Validate(key)
			if !valid {
				ks.respondUnauthorized(w, r, "invalid api key")
				return
			}

			ctx := context.WithValue(r.Context(), authContextKey{}, info)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (ks *KeyStore) respondUnauthorized(w http.ResponseWriter, r *http.Request, reason string) {
	ks.logger.Warn("auth failed",
		"reason", reason,
		"path", r.URL.Path,
		"ip", r.RemoteAddr,
		"request_id", middleware.GetReqID(r.Context()),
	)

	JSONError(w, ks.logger, "unauthorized", http.StatusUnauthorized)
}
