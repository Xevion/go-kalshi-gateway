package mock

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"time"

	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

var mockMarkets = map[string]*kalshi.Market{
	"KXBTC-25JAN03-B98000": {
		Ticker:         "KXBTC-25JAN03-B98000",
		EventTicker:    "KXBTC-25JAN03",
		Title:          "Will Bitcoin be above $98,000 on Jan 3?",
		Subtitle:       "Resolves Yes if BTC/USD > $98,000",
		OpenTime:       time.Now().Add(-24 * time.Hour),
		CloseTime:      time.Now().Add(72 * time.Hour),
		ExpirationTime: time.Now().Add(72 * time.Hour),
		Status:         "active",
		YesBid:         62,
		YesAsk:         64,
		NoBid:          36,
		NoAsk:          38,
		LastPrice:      63,
		PreviousPrice:  61,
		Volume:         45230,
		Volume24h:      12500,
		Liquidity:      8900000,
		OpenInterest:   34000,
	},
	"KXINX-25JAN03-B21600": {
		Ticker:         "KXINX-25JAN03-B21600",
		EventTicker:    "KXINX-25JAN03",
		Title:          "Will NASDAQ close above 21,600 on Jan 3?",
		Subtitle:       "Based on closing price",
		OpenTime:       time.Now().Add(-12 * time.Hour),
		CloseTime:      time.Now().Add(24 * time.Hour),
		ExpirationTime: time.Now().Add(24 * time.Hour),
		Status:         "active",
		YesBid:         71,
		YesAsk:         73,
		NoBid:          27,
		NoAsk:          29,
		LastPrice:      72,
		PreviousPrice:  68,
		Volume:         5400,
		Volume24h:      3200,
		Liquidity:      1200000,
		OpenInterest:   4500,
	},
}

var defaultMockMarket = &kalshi.Market{
	Ticker:         "UNKNOWN",
	EventTicker:    "UNKNOWN-EVENT",
	Title:          "Unknown Market",
	Subtitle:       "Fallback market for testing",
	OpenTime:       time.Now().Add(-24 * time.Hour),
	CloseTime:      time.Now().Add(24 * time.Hour),
	ExpirationTime: time.Now().Add(24 * time.Hour),
	Status:         "active",
	YesBid:         50,
	YesAsk:         52,
	NoBid:          48,
	NoAsk:          50,
	LastPrice:      51,
	PreviousPrice:  50,
	Volume:         1000,
	Volume24h:      500,
	Liquidity:      500000,
	OpenInterest:   2000,
}

func GetFixtureMarket(ticker string) *kalshi.Market {
	base, ok := mockMarkets[ticker]
	if !ok {
		base = defaultMockMarket
	}

	// Clone and add jitter
	m := *base
	m.Ticker = ticker // Use requested ticker even for fallback

	jitter := rand.IntN(3) - 1 // -1, 0, or +1
	m.YesBid += jitter
	m.YesAsk += jitter
	m.NoBid -= jitter
	m.NoAsk -= jitter
	m.LastPrice += jitter
	m.Volume += rand.IntN(100)
	m.Volume24h += rand.IntN(50)

	return &m
}

func GetFixtureOrderbook(ticker string) *kalshi.Orderbook {
	basePrice := 50
	if m, ok := mockMarkets[ticker]; ok {
		basePrice = m.YesBid
	}

	yes := make([]kalshi.OrderbookLevel, 5)
	no := make([]kalshi.OrderbookLevel, 5)

	for i := 0; i < 5; i++ {
		yes[i] = kalshi.OrderbookLevel{
			Price:    basePrice - i,
			Quantity: 100 + rand.IntN(500),
		}
		no[i] = kalshi.OrderbookLevel{
			Price:    (100 - basePrice) - i,
			Quantity: 100 + rand.IntN(500),
		}
	}

	return &kalshi.Orderbook{Yes: yes, No: no}
}

func GetFixtureTrades(ticker string, limit int) []kalshi.Trade {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	basePrice := 50
	if m, ok := mockMarkets[ticker]; ok {
		basePrice = m.LastPrice
	}

	trades := make([]kalshi.Trade, limit)
	now := time.Now()

	for i := 0; i < limit; i++ {
		side := "yes"
		if rand.Float64() > 0.5 {
			side = "no"
		}

		yesPrice := basePrice + rand.IntN(5) - 2
		if yesPrice < 1 {
			yesPrice = 1
		}
		if yesPrice > 99 {
			yesPrice = 99
		}

		trades[i] = kalshi.Trade{
			TradeID:   randomTradeID(),
			Ticker:    ticker,
			Count:     1 + rand.IntN(50),
			YesPrice:  yesPrice,
			NoPrice:   100 - yesPrice,
			TakerSide: side,
			CreatedAt: now.Add(-time.Duration(i) * time.Minute),
		}
	}

	return trades
}

func randomTradeID() string {
	const charset = "abcdef0123456789"
	b := make([]byte, 16)
	for i := range b {
		b[i] = charset[rand.IntN(len(charset))]
	}
	return string(b)
}

func tickerHash(ticker string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(ticker))
	return h.Sum64()
}

func seededRand(ticker string) *rand.Rand {
	return rand.New(rand.NewPCG(tickerHash(ticker), 0))
}

func GenerateMockMarket(ticker string) *kalshi.Market {
	r := seededRand(ticker)
	hash := tickerHash(ticker)

	// Derive base price from hash (20-80 range for realistic spreads)
	basePrice := int(hash%61) + 20

	// Generate deterministic but varied market characteristics
	volume := int(hash%100000) + 1000
	liquidity := int((hash>>8)%200000) + 5000

	return &kalshi.Market{
		Ticker:         ticker,
		EventTicker:    fmt.Sprintf("EVENT-%s", ticker),
		Title:          fmt.Sprintf("Mock Market %s", ticker),
		Subtitle:       "Generated mock market for benchmarking",
		OpenTime:       time.Now().Add(-24 * time.Hour),
		CloseTime:      time.Now().Add(72 * time.Hour),
		ExpirationTime: time.Now().Add(72 * time.Hour),
		Status:         "active",
		YesBid:         basePrice - 1 + r.IntN(3) - 1,
		YesAsk:         basePrice + 1 + r.IntN(3) - 1,
		NoBid:          (100 - basePrice) - 1 + r.IntN(3) - 1,
		NoAsk:          (100 - basePrice) + 1 + r.IntN(3) - 1,
		LastPrice:      basePrice + r.IntN(3) - 1,
		PreviousPrice:  basePrice + r.IntN(5) - 2,
		Volume:         volume + r.IntN(1000),
		Volume24h:      volume/4 + r.IntN(500),
		Liquidity:      liquidity * 100,
		OpenInterest:   int((hash>>16)%50000) + 1000,
	}
}

func GenerateMockOrderbook(ticker string) *kalshi.Orderbook {
	r := seededRand(ticker)
	hash := tickerHash(ticker)
	basePrice := int(hash%61) + 20

	yes := make([]kalshi.OrderbookLevel, 5)
	no := make([]kalshi.OrderbookLevel, 5)

	for i := 0; i < 5; i++ {
		yes[i] = kalshi.OrderbookLevel{
			Price:    basePrice - i,
			Quantity: 100 + r.IntN(500),
		}
		no[i] = kalshi.OrderbookLevel{
			Price:    (100 - basePrice) - i,
			Quantity: 100 + r.IntN(500),
		}
	}

	return &kalshi.Orderbook{Yes: yes, No: no}
}

func GenerateMockTrades(ticker string, limit int) []kalshi.Trade {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	r := seededRand(ticker)
	hash := tickerHash(ticker)
	basePrice := int(hash%61) + 20
	now := time.Now()

	trades := make([]kalshi.Trade, limit)
	for i := 0; i < limit; i++ {
		side := "yes"
		if r.Float64() > 0.5 {
			side = "no"
		}

		yesPrice := basePrice + r.IntN(5) - 2
		if yesPrice < 1 {
			yesPrice = 1
		}
		if yesPrice > 99 {
			yesPrice = 99
		}

		// Deterministic trade ID from ticker + index
		tradeID := fmt.Sprintf("%016x", tickerHash(fmt.Sprintf("%s-%d", ticker, i)))

		trades[i] = kalshi.Trade{
			TradeID:   tradeID,
			Ticker:    ticker,
			Count:     1 + r.IntN(50),
			YesPrice:  yesPrice,
			NoPrice:   100 - yesPrice,
			TakerSide: side,
			CreatedAt: now.Add(-time.Duration(i) * time.Minute),
		}
	}

	return trades
}

var mockSeries = map[string][]kalshi.Series{
	"Economics": {
		{Ticker: "KXCPI", Title: "Consumer Price Index", Category: "Economics", Frequency: "monthly", Tags: []string{"Inflation"}},
		{Ticker: "KXJOBS", Title: "Jobs Report", Category: "Economics", Frequency: "monthly", Tags: []string{"Employment"}},
	},
	"Crypto": {
		{Ticker: "KXBTC", Title: "Bitcoin Price", Category: "Crypto", Frequency: "daily", Tags: []string{"BTC"}},
		{Ticker: "KXETH", Title: "Ethereum Price", Category: "Crypto", Frequency: "daily", Tags: []string{"ETH"}},
	},
	"Financials": {
		{Ticker: "KXINX", Title: "NASDAQ Index", Category: "Financials", Frequency: "daily", Tags: []string{"Nasdaq"}},
	},
}

var mockEvents = map[string]*kalshi.Event{
	"KXBTC-25JAN03": {
		EventTicker:       "KXBTC-25JAN03",
		SeriesTicker:      "KXBTC",
		Title:             "Bitcoin price on Jan 3, 2025",
		SubTitle:          "Will Bitcoin reach various price targets?",
		Category:          "Crypto",
		MutuallyExclusive: false,
		Markets: []kalshi.Market{
			*mockMarkets["KXBTC-25JAN03-B98000"],
		},
	},
	"KXINX-25JAN03": {
		EventTicker:       "KXINX-25JAN03",
		SeriesTicker:      "KXINX",
		Title:             "NASDAQ closing price on Jan 3, 2025",
		SubTitle:          "Will NASDAQ close above various levels?",
		Category:          "Financials",
		MutuallyExclusive: false,
		Markets: []kalshi.Market{
			*mockMarkets["KXINX-25JAN03-B21600"],
		},
	},
}

var mockCategories = kalshi.CategoriesTags{
	"Crypto":     {"BTC", "ETH", "SOL"},
	"Economics":  {"Inflation", "Employment", "Fed"},
	"Financials": {"Nasdaq", "S&P", "Treasuries"},
	"Politics":   {"Bills", "SCOTUS & courts"},
	"Sports":     {"Football", "Basketball"},
	"Health":     {"FDA Approval"},
}

func GetSeriesByCategory(category string) []kalshi.Series {
	if category == "" {
		// Return all series when no category specified
		var all []kalshi.Series
		for _, series := range mockSeries {
			all = append(all, series...)
		}
		return all
	}
	if series, ok := mockSeries[category]; ok {
		return series
	}
	return []kalshi.Series{}
}

func GetEvent(eventTicker string) *kalshi.Event {
	if event, ok := mockEvents[eventTicker]; ok {
		return event
	}
	return nil
}

func GetEventOverview(eventTicker string) *kalshi.EventOverview {
	event := GetEvent(eventTicker)
	if event == nil {
		return nil
	}

	overview := &kalshi.EventOverview{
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

	return overview
}

func GetExchangeStatus() *kalshi.ExchangeStatus {
	return &kalshi.ExchangeStatus{
		ExchangeActive: true,
		TradingActive:  true,
		Schedule: &kalshi.Schedule{
			StandardHours: []kalshi.StandardHours{
				{
					StartTime: time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC),
					EndTime:   time.Date(2200, 12, 1, 0, 0, 0, 0, time.UTC),
					Monday:    []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "00:00"}},
					Tuesday:   []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "00:00"}},
					Wednesday: []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "00:00"}},
					Thursday:  []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "03:00"}, {OpenTime: "05:00", CloseTime: "00:00"}},
					Friday:    []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "00:00"}},
					Saturday:  []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "00:00"}},
					Sunday:    []kalshi.DayHours{{OpenTime: "00:00", CloseTime: "00:00"}},
				},
			},
			MaintenanceWindows: []kalshi.MaintenanceWindow{},
		},
		FetchedAt: time.Now(),
	}
}

func GetMarkets(params kalshi.MarketListParams) []kalshi.Market {
	var markets []kalshi.Market

	for _, m := range mockMarkets {
		if params.Status != "" && m.Status != params.Status {
			continue
		}
		if params.EventTicker != "" && m.EventTicker != params.EventTicker {
			continue
		}
		if params.SeriesTicker != "" {
			// Check if the market belongs to this series
			if event, ok := mockEvents[m.EventTicker]; ok {
				if event.SeriesTicker != params.SeriesTicker {
					continue
				}
			} else {
				continue
			}
		}
		markets = append(markets, *m)
	}

	limit := params.Limit
	if limit <= 0 {
		limit = 100
	}
	if len(markets) > limit {
		markets = markets[:limit]
	}

	return markets
}

func GetCategories() kalshi.CategoriesTags {
	return mockCategories
}
