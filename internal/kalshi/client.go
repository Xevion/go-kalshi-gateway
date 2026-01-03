package kalshi

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"resty.dev/v3"
)

type Client struct {
	http   *resty.Client
	cache  *ristretto.Cache[string, any]
	logger *slog.Logger
}

func NewClient(baseURL string, timeout time.Duration, cacheSize int64, logger *slog.Logger) (*Client, error) {
	cache, err := ristretto.NewCache(&ristretto.Config[string, any]{
		NumCounters: cacheSize * 10,
		MaxCost:     cacheSize,
		BufferItems: 64,
	})
	if err != nil {
		return nil, fmt.Errorf("create cache: %w", err)
	}

	http := resty.New().
		SetBaseURL(baseURL).
		SetTimeout(timeout)

	return &Client{
		http:   http,
		cache:  cache,
		logger: logger,
	}, nil
}

func (c *Client) Close() error {
	c.cache.Close()
	return c.http.Close()
}

func (c *Client) getCached(key string) (any, bool) {
	return c.cache.Get(key)
}

func (c *Client) setCache(key string, value any, ttl time.Duration) {
	c.cache.SetWithTTL(key, value, 1, ttl)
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

func (c *Client) GetOrderbook(ctx context.Context, ticker string) (*Orderbook, error) {
	var result orderbookResponse

	resp, err := c.http.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker).
		Get("/markets/{ticker}/orderbook")

	if err != nil {
		return nil, fmt.Errorf("fetch orderbook: %w", err)
	}

	if resp.StatusCode() == 404 {
		return nil, ErrNotFound
	}

	if resp.IsError() {
		return nil, fmt.Errorf("kalshi API error: %d", resp.StatusCode())
	}

	return &result.Orderbook, nil
}

func (c *Client) GetTrades(ctx context.Context, ticker string, limit int) ([]Trade, error) {
	var result struct {
		Trades []Trade `json:"trades"`
		Cursor string  `json:"cursor,omitempty"`
	}

	req := c.http.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker)

	if limit > 0 {
		req.SetQueryParam("limit", fmt.Sprintf("%d", limit))
	}

	resp, err := req.Get("/markets/{ticker}/trades")
	if err != nil {
		return nil, fmt.Errorf("fetch trades: %w", err)
	}

	if resp.StatusCode() == 404 {
		return nil, ErrNotFound
	}

	if resp.IsError() {
		return nil, fmt.Errorf("kalshi API error: %d", resp.StatusCode())
	}

	return result.Trades, nil
}

const richMarketTTL = 10 * time.Second

func (c *Client) GetRichMarket(ctx context.Context, ticker string) (*RichMarket, error) {
	cacheKey := "rich:" + ticker

	if cached, found := c.getCached(cacheKey); found {
		if rich, ok := cached.(*RichMarket); ok {
			c.logger.Debug("cache hit", "ticker", ticker)
			return rich, nil
		}
	}

	c.logger.Debug("cache miss, fetching", "ticker", ticker)

	type result[T any] struct {
		data T
		err  error
	}

	marketCh := make(chan result[*Market], 1)
	orderbookCh := make(chan result[*Orderbook], 1)
	tradesCh := make(chan result[[]Trade], 1)

	go func() {
		m, err := c.GetMarket(ctx, ticker)
		marketCh <- result[*Market]{m, err}
	}()

	go func() {
		ob, err := c.GetOrderbook(ctx, ticker)
		orderbookCh <- result[*Orderbook]{ob, err}
	}()

	go func() {
		t, err := c.GetTrades(ctx, ticker, 20)
		tradesCh <- result[[]Trade]{t, err}
	}()

	marketRes := <-marketCh
	orderbookRes := <-orderbookCh
	tradesRes := <-tradesCh

	if marketRes.err != nil {
		return nil, fmt.Errorf("fetch market: %w", marketRes.err)
	}

	rich := &RichMarket{
		Market:    marketRes.data,
		FetchedAt: time.Now(),
	}

	if orderbookRes.err == nil {
		rich.Orderbook = orderbookRes.data
	} else {
		c.logger.Debug("orderbook fetch failed", "ticker", ticker, "error", orderbookRes.err)
	}

	if tradesRes.err == nil {
		rich.RecentTrades = tradesRes.data
	} else {
		c.logger.Debug("trades fetch failed", "ticker", ticker, "error", tradesRes.err)
	}

	c.setCache(cacheKey, rich, richMarketTTL)
	return rich, nil
}
