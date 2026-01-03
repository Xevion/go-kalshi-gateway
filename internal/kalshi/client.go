package kalshi

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"resty.dev/v3"
)

type Client struct {
	http   *resty.Client
	logger *slog.Logger
}

func NewClient(baseURL string, timeout time.Duration, logger *slog.Logger) *Client {
	client := resty.New().
		SetBaseURL(baseURL).
		SetTimeout(timeout)

	return &Client{
		http:   client,
		logger: logger,
	}
}

func (c *Client) Close() error {
	return c.http.Close()
}

func (c *Client) GetMarket(ctx context.Context, ticker string) (*Market, error) {
	var result marketResponse

	c.logger.Debug("fetching market", "ticker", ticker)

	resp, err := c.http.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker).
		Get("/markets/{ticker}")

	if err != nil {
		c.logger.Error("market fetch failed", "ticker", ticker, "error", err)
		return nil, fmt.Errorf("fetch market: %w", err)
	}

	c.logger.Debug("market response",
		"ticker", ticker,
		"status", resp.StatusCode(),
	)

	if resp.StatusCode() == 404 {
		return nil, ErrNotFound
	}

	if resp.IsError() {
		c.logger.Warn("kalshi API error",
			"ticker", ticker,
			"status", resp.StatusCode(),
		)
		return nil, fmt.Errorf("kalshi API error: %d", resp.StatusCode())
	}

	return &result.Market, nil
}
