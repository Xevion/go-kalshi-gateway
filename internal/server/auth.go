package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

const devKey = "dev-key"

type contextKey string

const keyInfoContextKey contextKey = "auth.keyInfo"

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
	isDev  bool
}

// NewKeyStore creates a KeyStore from environment configuration.
// Reads ENV for dev mode detection and API_KEYS for key definitions.
// Key format: "name:key,name2:key2" (name is optional, use just "key" if no name needed).
func NewKeyStore(logger *slog.Logger) *KeyStore {
	env := os.Getenv("ENV")
	isDev := env == "development"

	keys := parseAPIKeys(os.Getenv("API_KEYS"))

	if isDev {
		keys[devKey] = KeyInfo{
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

	logger.Debug("key store initialized", "key_count", len(keys), "dev_mode", isDev)

	return &KeyStore{
		keys:   keys,
		logger: logger,
		isDev:  isDev,
	}
}

// Validate checks if a key is valid and returns its info.
func (ks *KeyStore) Validate(key string) (KeyInfo, bool) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	info, ok := ks.keys[key]
	return info, ok
}

// Add registers a new API key.
func (ks *KeyStore) Add(key string, info KeyInfo) {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	ks.keys[key] = info
}

// Remove deletes an API key.
func (ks *KeyStore) Remove(key string) {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	delete(ks.keys, key)
}

// Count returns the number of registered keys.
func (ks *KeyStore) Count() int {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	return len(ks.keys)
}

// Middleware returns a Chi middleware that validates API keys.
// Expects Authorization header in format: "Bearer <key>".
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

			ctx := context.WithValue(r.Context(), keyInfoContextKey, info)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetKeyInfo retrieves the authenticated key info from request context.
func GetKeyInfo(ctx context.Context) (KeyInfo, bool) {
	info, ok := ctx.Value(keyInfoContextKey).(KeyInfo)
	return info, ok
}

func parseAPIKeys(envValue string) map[string]KeyInfo {
	keys := make(map[string]KeyInfo)
	if envValue == "" {
		return keys
	}

	for _, entry := range strings.Split(envValue, ",") {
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
			ID:        generateKeyID(key),
			Name:      name,
			CreatedAt: time.Now(),
			Metadata:  make(map[string]string),
		}
		keys[key] = info
	}
	return keys
}

func generateKeyID(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])[:8]
}

func (ks *KeyStore) respondUnauthorized(w http.ResponseWriter, r *http.Request, reason string) {
	ks.logger.Warn("auth failed",
		"reason", reason,
		"path", r.URL.Path,
		"ip", r.RemoteAddr,
		"request_id", middleware.GetReqID(r.Context()),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
}
