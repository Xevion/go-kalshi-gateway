package kalshi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"golang.org/x/sync/singleflight"
	"resty.dev/v3"
)

type Client struct {
	httpClient         *resty.Client
	cache              *ristretto.Cache[string, any]
	singleFlight       singleflight.Group
	logger             *slog.Logger
	cacheTTLMultiplier float64
}

type ClientOption func(*clientOptions)

type clientOptions struct {
	transport          http.RoundTripper
	cacheTTLMultiplier *float64
	resilience         *ResilienceConfig
}

func WithTransport(rt http.RoundTripper) ClientOption {
	return func(o *clientOptions) {
		o.transport = rt
	}
}

func WithCacheTTLMultiplier(multiplier float64) ClientOption {
	return func(o *clientOptions) {
		o.cacheTTLMultiplier = &multiplier
	}
}

func WithResilience(cfg ResilienceConfig) ClientOption {
	return func(o *clientOptions) {
		o.resilience = &cfg
	}
}

const (
	defaultTradeLimit = 20

	richMarketCacheTTL = 10 * time.Second
	seriesCacheTTL     = 5 * time.Minute
	eventCacheTTL      = 30 * time.Second
	exchangeCacheTTL   = 60 * time.Second
	marketsCacheTTL    = 30 * time.Second
	categoriesCacheTTL = 10 * time.Minute

	defaultMaxIdleConns        = 100
	defaultMaxIdleConnsPerHost = 32
	defaultMaxConnsPerHost     = 100
	defaultIdleConnTimeout     = 90 * time.Second

	DefaultMarketLimit = 100
	MaxMarketLimit     = 200
)

func calculateRichMarketSize(v *RichMarket) int64 {
	if v == nil {
		return 0
	}
	size := int64(64)
	if v.Market != nil {
		size += 128
		size += int64(len(v.Market.Ticker) + len(v.Market.EventTicker) +
			len(v.Market.Title) + len(v.Market.Subtitle) +
			len(v.Market.Status))
	}
	if v.Orderbook != nil {
		size += 48 + int64(len(v.Orderbook.Yes)+len(v.Orderbook.No))*16
	}
	for i := range v.RecentTrades {
		t := &v.RecentTrades[i]
		size += 56 + int64(len(t.TradeID)+len(t.Ticker)+len(t.TakerSide))
	}
	return size
}

func NewClient(baseURL string, timeout time.Duration, cacheSize int64, logger *slog.Logger, opts ...ClientOption) (*Client, error) {
	options := &clientOptions{}
	for _, opt := range opts {
		opt(options)
	}

	cache, err := ristretto.NewCache(&ristretto.Config[string, any]{
		NumCounters: cacheSize * 10,
		MaxCost:     cacheSize,
		BufferItems: 64,
		Cost: func(value any) int64 {
			if rm, ok := value.(*RichMarket); ok {
				return calculateRichMarketSize(rm)
			}
			return 256
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create cache: %w", err)
	}

	var httpClient *resty.Client
	if options.transport != nil {
		httpClient = resty.New().
			SetBaseURL(baseURL).
			SetTimeout(timeout).
			SetTransport(options.transport)
	} else {
		httpClient = resty.NewWithTransportSettings(&resty.TransportSettings{
			MaxIdleConns:        defaultMaxIdleConns,
			MaxIdleConnsPerHost: defaultMaxIdleConnsPerHost,
			MaxConnsPerHost:     defaultMaxConnsPerHost,
			IdleConnTimeout:     defaultIdleConnTimeout,
		}).
			SetBaseURL(baseURL).
			SetTimeout(timeout)
	}

	// Apply resilience configuration
	resilience := DefaultResilienceConfig()
	if options.resilience != nil {
		resilience = *options.resilience
	}

	// Configure retry behavior
	if resilience.RetryCount > 0 {
		httpClient.
			SetRetryCount(resilience.RetryCount).
			SetRetryWaitTime(resilience.RetryWaitTime).
			SetRetryMaxWaitTime(resilience.RetryMaxWaitTime).
			SetRetryDefaultConditions(true). // retry on connection errors
			AddRetryConditions(retryOnServerErrors).
			AddRetryHooks(func(resp *resty.Response, err error) {
				status := 0
				if resp != nil {
					status = resp.StatusCode()
				}
				logger.Warn("retrying request",
					"status", status,
					"error", err,
				)
			})
	}

	if resilience.CircuitBreakerEnabled {
		cb := resty.NewCircuitBreakerWithCount(
			uint64(resilience.CircuitBreakerFailureThreshold),
			uint64(resilience.CircuitBreakerSuccessThreshold),
			resilience.CircuitBreakerTimeout,
			circuitBreakerPolicy,
		)
		httpClient.SetCircuitBreaker(cb)
	}

	cacheTTLMultiplier := 1.0
	if options.cacheTTLMultiplier != nil {
		cacheTTLMultiplier = *options.cacheTTLMultiplier
	}

	return &Client{
		httpClient:         httpClient,
		cache:              cache,
		logger:             logger,
		cacheTTLMultiplier: cacheTTLMultiplier,
	}, nil
}

// retryOnServerErrors returns true for status codes that warrant a retry (429, 5xx)
func retryOnServerErrors(resp *resty.Response, _ error) bool {
	if resp == nil {
		return false
	}
	code := resp.StatusCode()
	return code == http.StatusTooManyRequests ||
		code == http.StatusInternalServerError ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

// circuitBreakerPolicy determines when to count a response as a failure
func circuitBreakerPolicy(resp *http.Response) bool {
	if resp == nil {
		return true
	}
	// Count 429 and 5xx as failures
	return resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode >= http.StatusInternalServerError
}

func (c *Client) Close() error {
	c.cache.Close()
	return c.httpClient.Close()
}

func cached[T any](c *Client, key string, ttl time.Duration, fetch func() (T, error)) (T, error) {
	var zero T
	if c.cacheTTLMultiplier <= 0 {
		return fetch()
	}

	if val, ok := c.cache.Get(key); ok {
		c.logger.Debug("cache hit", "key", key)
		return val.(T), nil
	}

	result, err, _ := c.singleFlight.Do(key, func() (any, error) {
		if val, ok := c.cache.Get(key); ok {
			c.logger.Debug("cache hit", "key", key)
			return val.(T), nil
		}
		c.logger.Debug("cache miss", "key", key)

		val, err := fetch()
		if err != nil {
			return zero, err
		}

		scaledTTL := time.Duration(float64(ttl) * c.cacheTTLMultiplier)
		c.cache.SetWithTTL(key, val, 0, scaledTTL)
		return val, nil
	})

	if err != nil {
		return zero, err
	}
	return result.(T), nil
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return DefaultMarketLimit
	}
	if limit > MaxMarketLimit {
		return MaxMarketLimit
	}
	return limit
}

func (c *Client) handleAPIResponse(resp *resty.Response, op, ticker string, err error) error {
	if err != nil {
		if err == resty.ErrCircuitBreakerOpen {
			return &APIError{
				Op:     op,
				Ticker: ticker,
				Kind:   ErrKindCircuitOpen,
				Err:    ErrCircuitOpen,
			}
		}
		return &APIError{
			Op:     op,
			Ticker: ticker,
			Kind:   classifyError(err),
			Err:    err,
		}
	}

	statusCode := resp.StatusCode()

	if statusCode >= 200 && statusCode < 300 {
		return nil
	}

	// 404 returns sentinel for easy checking
	if statusCode == http.StatusNotFound {
		return ErrNotFound
	}

	// Build rich error for other status codes
	apiErr := &APIError{
		Op:         op,
		Ticker:     ticker,
		StatusCode: statusCode,
		Kind:       classifyStatusCode(statusCode),
		Err:        fmt.Errorf("HTTP %d", statusCode),
	}

	// Parse Retry-After header for rate limiting
	if statusCode == http.StatusTooManyRequests {
		if ra := resp.Header().Get("Retry-After"); ra != "" {
			apiErr.RetryAfter = parseRetryAfter(ra)
		}
	}

	return apiErr
}

// parseRetryAfter parses the Retry-After header value (seconds or HTTP-date)
func parseRetryAfter(value string) time.Duration {
	if secs, err := strconv.Atoi(value); err == nil {
		return time.Duration(secs) * time.Second
	}
	// TODO: Could add HTTP-date parsing here if needed
	return 0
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
	return cached(c, "rich:"+ticker, richMarketCacheTTL, func() (*RichMarket, error) {
		return c.fetchRichMarket(ctx, ticker)
	})
}

func (c *Client) fetchRichMarket(ctx context.Context, ticker string) (*RichMarket, error) {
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
	return rich, nil
}

func (c *Client) GetSeriesByCategory(ctx context.Context, category, cursor string, limit int) ([]Series, string, error) {
	limit = clampLimit(limit)
	key := fmt.Sprintf("series:%s:%s:%d", category, cursor, limit)

	result, err := cached(c, key, seriesCacheTTL, func() (seriesCacheResult, error) {
		var resp struct {
			Series []Series `json:"series"`
			Cursor string   `json:"cursor"`
		}
		req := c.httpClient.R().SetContext(ctx).SetResult(&resp).
			SetQueryParam("limit", fmt.Sprintf("%d", limit))
		if category != "" {
			req.SetQueryParam("category", category)
		}
		if cursor != "" {
			req.SetQueryParam("cursor", cursor)
		}
		r, err := req.Get("/series")
		if err := c.handleAPIResponse(r, "GetSeriesByCategory", category, err); err != nil {
			return seriesCacheResult{}, err
		}
		return seriesCacheResult{Series: resp.Series, Cursor: resp.Cursor}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return result.Series, result.Cursor, nil
}

func (c *Client) GetEvent(ctx context.Context, eventTicker string) (*Event, error) {
	return cached(c, "event:"+eventTicker, eventCacheTTL, func() (*Event, error) {
		var resp struct {
			Event   Event    `json:"event"`
			Markets []Market `json:"markets"`
		}
		r, err := c.httpClient.R().
			SetContext(ctx).
			SetResult(&resp).
			SetPathParam("event_ticker", eventTicker).
			SetQueryParam("with_nested_markets", "true").
			Get("/events/{event_ticker}")
		if err := c.handleAPIResponse(r, "GetEvent", eventTicker, err); err != nil {
			return nil, err
		}
		event := &resp.Event
		if len(event.Markets) == 0 && len(resp.Markets) > 0 {
			event.Markets = resp.Markets
		}
		return event, nil
	})
}

func (c *Client) GetEventOverview(ctx context.Context, eventTicker string) (*EventOverview, error) {
	return cached(c, "overview:"+eventTicker, eventCacheTTL, func() (*EventOverview, error) {
		event, err := c.GetEvent(ctx, eventTicker)
		if err != nil {
			return nil, err
		}
		overview := &EventOverview{
			Event:        event,
			MarketCount:  len(event.Markets),
			StatusCounts: make(map[string]int),
			FetchedAt:    time.Now(),
		}
		for _, m := range event.Markets {
			overview.TotalVolume += m.Volume
			overview.Volume24h += m.Volume24h
			overview.TotalLiquidity += m.Liquidity
			overview.TotalOpenInterest += m.OpenInterest
			overview.StatusCounts[m.Status]++
		}
		return overview, nil
	})
}

func (c *Client) GetExchangeStatus(ctx context.Context) (*ExchangeStatus, error) {
	return cached(c, "exchange:status", exchangeCacheTTL, func() (*ExchangeStatus, error) {
		return c.fetchExchangeStatus(ctx)
	})
}

func (c *Client) fetchExchangeStatus(ctx context.Context) (*ExchangeStatus, error) {
	type statusResult struct {
		data *ExchangeStatus
		err  error
	}
	type scheduleResult struct {
		data *Schedule
		err  error
	}

	statusCh := make(chan statusResult, 1)
	scheduleCh := make(chan scheduleResult, 1)

	go func() {
		var result struct {
			ExchangeActive bool `json:"exchange_active"`
			TradingActive  bool `json:"trading_active"`
		}
		resp, err := c.httpClient.R().
			SetContext(ctx).
			SetResult(&result).
			Get("/exchange/status")

		if err := c.handleAPIResponse(resp, "GetExchangeStatus", "", err); err != nil {
			statusCh <- statusResult{nil, err}
			return
		}
		statusCh <- statusResult{
			data: &ExchangeStatus{
				ExchangeActive: result.ExchangeActive,
				TradingActive:  result.TradingActive,
			},
		}
	}()

	go func() {
		var result struct {
			Schedule Schedule `json:"schedule"`
		}
		resp, err := c.httpClient.R().
			SetContext(ctx).
			SetResult(&result).
			Get("/exchange/schedule")

		if err := c.handleAPIResponse(resp, "GetExchangeSchedule", "", err); err != nil {
			scheduleCh <- scheduleResult{nil, err}
			return
		}
		scheduleCh <- scheduleResult{data: &result.Schedule}
	}()

	statusRes := <-statusCh
	scheduleRes := <-scheduleCh

	if statusRes.err != nil {
		return nil, statusRes.err
	}

	status := statusRes.data
	status.FetchedAt = time.Now()
	if scheduleRes.err == nil {
		status.Schedule = scheduleRes.data
	} else {
		c.logger.Debug("schedule fetch failed", "error", scheduleRes.err)
	}
	return status, nil
}

func (c *Client) GetMarkets(ctx context.Context, params MarketListParams) ([]Market, string, error) {
	limit := clampLimit(params.Limit)
	key := fmt.Sprintf("markets:%s:%s:%s:%s:%d",
		params.Status, params.EventTicker, params.SeriesTicker, params.Cursor, limit)

	result, err := cached(c, key, marketsCacheTTL, func() (marketsCacheResult, error) {
		var resp struct {
			Markets []Market `json:"markets"`
			Cursor  string   `json:"cursor"`
		}
		req := c.httpClient.R().SetContext(ctx).SetResult(&resp).
			SetQueryParam("limit", fmt.Sprintf("%d", limit))
		if params.Status != "" {
			req.SetQueryParam("status", params.Status)
		}
		if params.EventTicker != "" {
			req.SetQueryParam("event_ticker", params.EventTicker)
		}
		if params.SeriesTicker != "" {
			req.SetQueryParam("series_ticker", params.SeriesTicker)
		}
		if params.Cursor != "" {
			req.SetQueryParam("cursor", params.Cursor)
		}
		r, err := req.Get("/markets")
		if err := c.handleAPIResponse(r, "GetMarkets", "", err); err != nil {
			return marketsCacheResult{}, err
		}
		return marketsCacheResult{Markets: resp.Markets, Cursor: resp.Cursor}, nil
	})
	if err != nil {
		return nil, "", err
	}
	return result.Markets, result.Cursor, nil
}

func (c *Client) GetCategories(ctx context.Context) (CategoriesTags, error) {
	return cached(c, "categories", categoriesCacheTTL, func() (CategoriesTags, error) {
		var resp struct {
			TagsByCategories map[string][]string `json:"tags_by_categories"`
		}
		r, err := c.httpClient.R().SetContext(ctx).SetResult(&resp).Get("/search/tags_by_categories")
		if err := c.handleAPIResponse(r, "GetCategories", "", err); err != nil {
			return nil, err
		}
		return CategoriesTags(resp.TagsByCategories), nil
	})
}
