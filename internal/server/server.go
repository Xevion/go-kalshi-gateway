package server

import (
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

type Config struct {
	Host      string
	Port      string
	KalshiURL string
	Logger    *slog.Logger

	// Mock mode configuration
	MockMode      bool
	MockLatency   time.Duration
	MockJitter    time.Duration
	MockErrorRate float64

	// Cache configuration (nil = use default, 0 disables)
	CacheTTL *time.Duration
}

func NewConfig() *Config {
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

	// Mock mode configuration
	mockMode := os.Getenv("MOCK_MODE") == "true"
	mockLatency := parseDuration(os.Getenv("MOCK_LATENCY"), 0)
	mockJitter := parseDuration(os.Getenv("MOCK_JITTER"), 0)
	mockErrorRate := parseFloat(os.Getenv("MOCK_ERROR_RATE"), 0.01)

	// Cache configuration (unset = default 10s, "0" disables)
	var cacheTTL *time.Duration
	if ttlStr := os.Getenv("CACHE_TTL"); ttlStr != "" {
		ttl := parseDuration(ttlStr, 0)
		cacheTTL = &ttl
	}

	logger.Debug("configuration",
		"env", os.Getenv("ENV"),
		"host", host,
		"port", port,
		"kalshi_url", kalshiURL,
		"mock_mode", mockMode,
	)

	return &Config{
		Host:          host,
		Port:          port,
		KalshiURL:     kalshiURL,
		Logger:        logger,
		MockMode:      mockMode,
		MockLatency:   mockLatency,
		MockJitter:    mockJitter,
		MockErrorRate: mockErrorRate,
		CacheTTL:      cacheTTL,
	}
}

func parseDuration(s string, defaultVal time.Duration) time.Duration {
	if s == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return defaultVal
	}
	return d
}

func parseFloat(s string, defaultVal float64) float64 {
	if s == "" {
		return defaultVal
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return defaultVal
	}
	return f
}

func Run(cfg *Config) error {
	var opts []kalshi.ClientOption

	if cfg.MockMode {
		cfg.Logger.Info("running in mock mode",
			"latency", cfg.MockLatency,
			"jitter", cfg.MockJitter,
			"error_rate", cfg.MockErrorRate,
		)
		transport := kalshi.NewMockTransport(kalshi.MockConfig{
			Latency:   cfg.MockLatency,
			Jitter:    cfg.MockJitter,
			ErrorRate: cfg.MockErrorRate,
		})
		opts = append(opts, kalshi.WithTransport(transport))
	}

	if cfg.CacheTTL != nil {
		cfg.Logger.Info("custom cache TTL", "ttl", *cfg.CacheTTL)
		opts = append(opts, kalshi.WithCacheTTL(cfg.CacheTTL))
	}

	kalshiClient, err := kalshi.NewClient(cfg.KalshiURL, 10*time.Second, 10000, cfg.Logger, opts...)
	if err != nil {
		cfg.Logger.Error("failed to create kalshi client", "error", err)
		return err
	}
	defer kalshiClient.Close()

	keyStore := NewKeyStore(cfg.Logger)
	router := setupRoutes(cfg.Logger, keyStore, kalshiClient)

	addr := cfg.Host + ":" + cfg.Port
	cfg.Logger.Info("starting server", "addr", addr)
	cfg.Logger.Debug("server ready", "url", "http://"+cfg.Host+":"+cfg.Port)

	if err := http.ListenAndServe(addr, router); err != nil {
		cfg.Logger.Error("server error", "error", err)
		return err
	}

	return nil
}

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

	var handler slog.Handler
	if env == "development" {
		handler = tint.NewHandler(os.Stdout, &tint.Options{
			Level:      level,
			TimeFormat: time.Kitchen,
		})
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	}

	return slog.New(handler)
}
