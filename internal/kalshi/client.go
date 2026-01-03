package kalshi

import (
	"context"
	"fmt"
	"time"

	"resty.dev/v3"
)

type Client struct {
	http *resty.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	client := resty.New().
		SetBaseURL(baseURL).
		SetTimeout(timeout)

	return &Client{http: client}
}

func (c *Client) Close() error {
	return c.http.Close()
}

func (c *Client) GetMarket(ctx context.Context, ticker string) (*Market, error) {
	var result marketResponse

	resp, err := c.http.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker).
		Get("/markets/{ticker}")

	if err != nil {
		return nil, fmt.Errorf("fetch market: %w", err)
	}

	if resp.StatusCode() == 404 {
		return nil, ErrNotFound
	}

	if resp.IsError() {
		return nil, fmt.Errorf("kalshi API error: %d", resp.StatusCode())
	}

	return &result.Market, nil
}
