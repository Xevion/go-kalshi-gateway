package kalshi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"golang.org/x/sync/singleflight"
	"resty.dev/v3"
)

// MarketFetcher defines the interface for fetching market data.
// Used by handlers to allow mocking in tests/benchmarks.
type MarketFetcher interface {
	GetRichMarket(ctx context.Context, ticker string) (*RichMarket, error)
}

type Client struct {
	http     *resty.Client
	cache    *ristretto.Cache[string, any]
	sfGroup  singleflight.Group // coalesces concurrent requests for same key
	logger   *slog.Logger
	cacheTTL time.Duration // 0 disables caching
}

// ClientOption configures the Client
type ClientOption func(*clientOptions)

type clientOptions struct {
	transport http.RoundTripper
	cacheTTL  *time.Duration // nil = use default, 0 disables caching
}

// WithTransport sets a custom HTTP transport (useful for mocking)
func WithTransport(rt http.RoundTripper) ClientOption {
	return func(o *clientOptions) {
		o.transport = rt
	}
}

// WithCacheTTL sets a custom cache TTL. Use 0 to disable caching, nil for default.
func WithCacheTTL(ttl *time.Duration) ClientOption {
	return func(o *clientOptions) {
		o.cacheTTL = ttl
	}
}

const defaultCacheTTL = 10 * time.Second

func NewClient(baseURL string, timeout time.Duration, cacheSize int64, logger *slog.Logger, opts ...ClientOption) (*Client, error) {
	options := &clientOptions{}
	for _, opt := range opts {
		opt(options)
	}

	cache, err := ristretto.NewCache(&ristretto.Config[string, any]{
		NumCounters: cacheSize * 10,
		MaxCost:     cacheSize,
		BufferItems: 64,
	})
	if err != nil {
		return nil, fmt.Errorf("create cache: %w", err)
	}

	httpClient := resty.New().
		SetBaseURL(baseURL).
		SetTimeout(timeout)

	if options.transport != nil {
		httpClient.SetTransport(options.transport)
	}

	// Resolve cache TTL: nil = default, 0 disables, positive is custom
	cacheTTL := defaultCacheTTL
	if options.cacheTTL != nil {
		cacheTTL = *options.cacheTTL
	}

	return &Client{
		http:     httpClient,
		cache:    cache,
		logger:   logger,
		cacheTTL: cacheTTL,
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
	var result struct {
		Market Market `json:"market"`
	}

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
	var result struct {
		Orderbook Orderbook `json:"orderbook"`
	}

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

func (c *Client) GetRichMarket(ctx context.Context, ticker string) (*RichMarket, error) {
	cacheKey := "rich:" + ticker

	// Fast path: check cache first
	if c.cacheTTL > 0 {
		if cached, found := c.getCached(cacheKey); found {
			if rich, ok := cached.(*RichMarket); ok {
				c.logger.Debug("cache hit", "ticker", ticker)
				return rich, nil
			}
		}
	}

	// Coalesce concurrent requests for the same ticker
	result, err, _ := c.sfGroup.Do(cacheKey, func() (any, error) {
		// Double-check cache (another request may have just populated it)
		if c.cacheTTL > 0 {
			if cached, found := c.getCached(cacheKey); found {
				if rich, ok := cached.(*RichMarket); ok {
					c.logger.Debug("cache hit after singleflight", "ticker", ticker)
					return rich, nil
				}
			}
			c.logger.Debug("cache miss, fetching", "ticker", ticker)
		}

		return c.fetchRichMarket(ctx, ticker, cacheKey)
	})

	if err != nil {
		return nil, err
	}
	return result.(*RichMarket), nil
}

// fetchRichMarket performs the actual fetch and caching. Called within singleflight.
func (c *Client) fetchRichMarket(ctx context.Context, ticker, cacheKey string) (*RichMarket, error) {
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

	if c.cacheTTL > 0 {
		c.setCache(cacheKey, rich, c.cacheTTL)
	}
	return rich, nil
}
