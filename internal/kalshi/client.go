package kalshi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"golang.org/x/sync/singleflight"
	"resty.dev/v3"
)

// ErrNotFound is returned when a market does not exist.
var ErrNotFound = errors.New("not found")

// APIError represents a Kalshi API operation failure.
type APIError struct {
	Op     string // Operation name: "GetMarket", "GetOrderbook", "GetTrades"
	Ticker string
	Err    error
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s %s: %v", e.Op, e.Ticker, e.Err)
}

func (e *APIError) Unwrap() error {
	return e.Err
}

type Client struct {
	httpClient   *resty.Client
	cache        *ristretto.Cache[string, *RichMarket]
	singleFlight singleflight.Group
	logger       *slog.Logger
	cacheTTL     time.Duration
}

// ClientOption configures the Client
type ClientOption func(*clientOptions)

type clientOptions struct {
	transport http.RoundTripper
	cacheTTL  *time.Duration
}

// WithTransport sets a custom HTTP transport
func WithTransport(rt http.RoundTripper) ClientOption {
	return func(o *clientOptions) {
		o.transport = rt
	}
}

// WithCacheTTL sets cache TTL. Use 0 to disable caching, nil for default.
func WithCacheTTL(ttl *time.Duration) ClientOption {
	return func(o *clientOptions) {
		o.cacheTTL = ttl
	}
}

const (
	defaultCacheTTL   = 10 * time.Second
	defaultTradeLimit = 20

	// Connection pool defaults for production use.
	// Tuned for a single upstream host (Kalshi API) with concurrent requests.
	defaultMaxIdleConns        = 100
	defaultMaxIdleConnsPerHost = 32  // Each GetRichMarket spawns 3 parallel requests
	defaultMaxConnsPerHost     = 100 // Prevents connection storms under burst load
	defaultIdleConnTimeout     = 90 * time.Second
)

func NewClient(baseURL string, timeout time.Duration, cacheSize int64, logger *slog.Logger, opts ...ClientOption) (*Client, error) {
	options := &clientOptions{}
	for _, opt := range opts {
		opt(options)
	}

	cache, err := ristretto.NewCache(&ristretto.Config[string, *RichMarket]{
		NumCounters: cacheSize * 10,
		MaxCost:     cacheSize,
		BufferItems: 64,
		Cost: func(rm *RichMarket) int64 {
			if rm == nil {
				return 0
			}
			// Base overhead: RichMarket struct + pointers + time.Time
			size := int64(64)

			if rm.Market != nil {
				// Market struct overhead + fixed-size fields (13 ints + 3 time.Time = ~128 bytes)
				size += 128
				// Variable-size strings
				size += int64(len(rm.Market.Ticker) + len(rm.Market.EventTicker) +
					len(rm.Market.Title) + len(rm.Market.Subtitle) +
					len(rm.Market.Status))
			}

			if rm.Orderbook != nil {
				// Slice headers + OrderbookLevel is 16 bytes (2 ints)
				size += 48 + int64(len(rm.Orderbook.Yes)+len(rm.Orderbook.No))*16
			}

			// Trade: struct overhead ~56 bytes + variable strings
			for i := range rm.RecentTrades {
				t := &rm.RecentTrades[i]
				size += 56 + int64(len(t.TradeID)+len(t.Ticker)+len(t.TakerSide))
			}

			return size
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create cache: %w", err)
	}

	var httpClient *resty.Client
	if options.transport != nil {
		// Custom transport provided (e.g., mock transport for testing)
		httpClient = resty.New().
			SetBaseURL(baseURL).
			SetTimeout(timeout).
			SetTransport(options.transport)
	} else {
		// Production: use optimized connection pool settings
		httpClient = resty.NewWithTransportSettings(&resty.TransportSettings{
			MaxIdleConns:        defaultMaxIdleConns,
			MaxIdleConnsPerHost: defaultMaxIdleConnsPerHost,
			MaxConnsPerHost:     defaultMaxConnsPerHost,
			IdleConnTimeout:     defaultIdleConnTimeout,
		}).
			SetBaseURL(baseURL).
			SetTimeout(timeout)
	}

	cacheTTL := defaultCacheTTL
	if options.cacheTTL != nil {
		cacheTTL = *options.cacheTTL
	}

	return &Client{
		httpClient: httpClient,
		cache:      cache,
		logger:     logger,
		cacheTTL:   cacheTTL,
	}, nil
}

func (c *Client) Close() error {
	c.cache.Close()
	return c.httpClient.Close()
}

func (c *Client) getCached(key string) (*RichMarket, bool) {
	return c.cache.Get(key)
}

func (c *Client) setCache(key string, value *RichMarket, ttl time.Duration) {
	c.cache.SetWithTTL(key, value, 0, ttl) // Cost callback calculates size
}

func (c *Client) handleAPIResponse(resp *resty.Response, op, ticker string, err error) error {
	if err != nil {
		return &APIError{Op: op, Ticker: ticker, Err: err}
	}
	if resp.StatusCode() == 404 {
		return ErrNotFound
	}
	if resp.IsError() {
		return &APIError{Op: op, Ticker: ticker, Err: fmt.Errorf("API error: %d", resp.StatusCode())}
	}
	return nil
}

func (c *Client) GetMarket(ctx context.Context, ticker string) (*Market, error) {
	var result struct {
		Market Market `json:"market"`
	}

	resp, err := c.httpClient.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker).
		Get("/markets/{ticker}")

	if err := c.handleAPIResponse(resp, "GetMarket", ticker, err); err != nil {
		return nil, err
	}

	return &result.Market, nil
}

func (c *Client) GetOrderbook(ctx context.Context, ticker string) (*Orderbook, error) {
	var result struct {
		Orderbook Orderbook `json:"orderbook"`
	}

	resp, err := c.httpClient.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker).
		Get("/markets/{ticker}/orderbook")

	if err := c.handleAPIResponse(resp, "GetOrderbook", ticker, err); err != nil {
		return nil, err
	}

	return &result.Orderbook, nil
}

func (c *Client) GetTrades(ctx context.Context, ticker string, limit int) ([]Trade, error) {
	var result struct {
		Trades []Trade `json:"trades"`
		Cursor string  `json:"cursor,omitempty"`
	}

	req := c.httpClient.R().
		SetContext(ctx).
		SetResult(&result).
		SetPathParam("ticker", ticker)

	if limit > 0 {
		req.SetQueryParam("limit", fmt.Sprintf("%d", limit))
	}

	resp, err := req.Get("/markets/{ticker}/trades")
	if err := c.handleAPIResponse(resp, "GetTrades", ticker, err); err != nil {
		return nil, err
	}

	return result.Trades, nil
}

func (c *Client) GetRichMarket(ctx context.Context, ticker string) (*RichMarket, error) {
	cacheKey := "rich:" + ticker

	if c.cacheTTL > 0 {
		if cached, found := c.getCached(cacheKey); found {
			c.logger.Debug("cache hit", "ticker", ticker)
			return cached, nil
		}
	}

	result, err, _ := c.singleFlight.Do(cacheKey, func() (any, error) {
		if c.cacheTTL > 0 {
			if cached, found := c.getCached(cacheKey); found {
				c.logger.Debug("cache hit after singleflight", "ticker", ticker)
				return cached, nil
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
		t, err := c.GetTrades(ctx, ticker, defaultTradeLimit)
		tradesCh <- result[[]Trade]{t, err}
	}()

	marketRes := <-marketCh
	orderbookRes := <-orderbookCh
	tradesRes := <-tradesCh

	if marketRes.err != nil {
		return nil, marketRes.err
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
