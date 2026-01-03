package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
	"github.com/xevion/go-kalshi-gateway/internal/mock"
)

const (
	defaultPort        = "8080"
	defaultHost        = "0.0.0.0"
	defaultDevHost     = "localhost"
	defaultKalshiURL   = "https://api.elections.kalshi.com/trade-api/v2"
	defaultDevKey      = "dev-key"
	defaultHTTPTimeout = 10 * time.Second
	defaultCacheSize   = 10000
	defaultEnv         = "production"
	defaultRateRPS     = 10.0
	defaultRateBurst   = 20
)

type ServerConfig struct {
	Host      string
	Port      string
	KalshiURL string
	Logger    *slog.Logger

	// Mock mode configuration
	MockMode      bool
	MockLatency   *time.Duration
	MockJitter    *time.Duration
	MockErrorRate *float64

	// Cache configuration (nil = use default 1.0, 0 disables)
	CacheTTLMultiplier *float64

	// Rate limiting configuration
	RateLimitRPS   float64
	RateLimitBurst int
}

func NewConfig() (*ServerConfig, error) {
	logger := setupLogger()

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	host := os.Getenv("HOST")
	if host == "" {
		env := os.Getenv("ENV")
		if env == "development" {
			host = defaultDevHost
		} else {
			host = defaultHost
		}
	}

	kalshiURL := os.Getenv("KALSHI_BASE_URL")
	if kalshiURL == "" {
		kalshiURL = defaultKalshiURL
	}

	mockMode := os.Getenv("MOCK_MODE") == "true"
	mockLatency := parseDurationPtr(os.Getenv("MOCK_LATENCY"))
	mockJitter := parseDurationPtr(os.Getenv("MOCK_JITTER"))
	mockErrorRate := parseFloatPtr(os.Getenv("MOCK_ERROR_RATE"))

	cacheTTLMultiplier := parseFloatPtr(os.Getenv("CACHE_TTL_MULTIPLIER"))

	rateLimitRPS := defaultRateRPS
	if s := os.Getenv("RATE_LIMIT_RPS"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 {
			rateLimitRPS = f
		}
	}

	rateLimitBurst := defaultRateBurst
	if s := os.Getenv("RATE_LIMIT_BURST"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			rateLimitBurst = n
		}
	}

	if err := validatePort(port); err != nil {
		return nil, fmt.Errorf("invalid port: %w", err)
	}

	if err := validateCacheTTLMultiplier(cacheTTLMultiplier); err != nil {
		return nil, fmt.Errorf("invalid cache TTL multiplier: %w", err)
	}

	logger.Debug("configuration",
		"env", os.Getenv("ENV"),
		"host", host,
		"port", port,
		"kalshi_url", kalshiURL,
		"mock_mode", mockMode,
	)

	return &ServerConfig{
		Host:               host,
		Port:               port,
		KalshiURL:          kalshiURL,
		Logger:             logger,
		MockMode:           mockMode,
		MockLatency:        mockLatency,
		MockJitter:         mockJitter,
		MockErrorRate:      mockErrorRate,
		CacheTTLMultiplier: cacheTTLMultiplier,
		RateLimitRPS:       rateLimitRPS,
		RateLimitBurst:     rateLimitBurst,
	}, nil
}

func parseDurationPtr(s string) *time.Duration {
	if s == "" {
		return nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return nil
	}
	return &d
}

func parseFloatPtr(s string) *float64 {
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

func validatePort(port string) error {
	p, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("port must be numeric: %w", err)
	}
	if p < 1 || p > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, got %d", p)
	}
	return nil
}

func validateCacheTTLMultiplier(multiplier *float64) error {
	if multiplier != nil && *multiplier < 0 {
		return fmt.Errorf("cache TTL multiplier cannot be negative: %v", *multiplier)
	}
	return nil
}

func Run(cfg *ServerConfig) error {
	var opts []kalshi.ClientOption

	if cfg.MockMode {
		cfg.Logger.Info("running in mock mode",
			"latency", cfg.MockLatency,
			"jitter", cfg.MockJitter,
			"error_rate", cfg.MockErrorRate,
		)
		transport := mock.NewTransport(mock.MockConfig{
			Latency:   cfg.MockLatency,
			Jitter:    cfg.MockJitter,
			ErrorRate: cfg.MockErrorRate,
		})
		opts = append(opts, kalshi.WithTransport(transport))
	}

	if cfg.CacheTTLMultiplier != nil {
		cfg.Logger.Info("custom cache TTL multiplier", "multiplier", *cfg.CacheTTLMultiplier)
		opts = append(opts, kalshi.WithCacheTTLMultiplier(*cfg.CacheTTLMultiplier))
	}

	kalshiClient, err := kalshi.NewClient(cfg.KalshiURL, defaultHTTPTimeout, defaultCacheSize, cfg.Logger, opts...)
	if err != nil {
		cfg.Logger.Error("failed to create kalshi client", "error", err)
		return err
	}
	defer kalshiClient.Close()

	rateLimiter := NewRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst, cfg.Logger)

	keyStore := NewKeyStore(cfg.Logger)
	router := setupRoutes(cfg.Logger, keyStore, kalshiClient, rateLimiter)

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
		env = defaultEnv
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
