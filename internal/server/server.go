package server

import (
	"log/slog"
	"net/http"
	"os"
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

	logger.Debug("configuration",
		"env", os.Getenv("ENV"),
		"host", host,
		"port", port,
		"kalshi_url", kalshiURL,
	)

	return &Config{
		Host:      host,
		Port:      port,
		KalshiURL: kalshiURL,
		Logger:    logger,
	}
}

func Run(cfg *Config) error {
	kalshiClient, err := kalshi.NewClient(cfg.KalshiURL, 10*time.Second, 10000, cfg.Logger)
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
