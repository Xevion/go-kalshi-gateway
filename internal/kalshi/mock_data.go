package kalshi

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"time"
)

// Mock market fixtures with realistic data
var mockMarkets = map[string]*Market{
	"BTC-50K": {
		Ticker:         "BTC-50K",
		EventTicker:    "BTC-PRICE",
		Title:          "Will Bitcoin exceed $50,000?",
		Subtitle:       "Resolves Yes if BTC/USD > $50,000 at expiration",
		OpenTime:       time.Now().Add(-24 * time.Hour),
		CloseTime:      time.Now().Add(72 * time.Hour),
		ExpirationTime: time.Now().Add(72 * time.Hour),
		Status:         "open",
		YesBid:         62,
		YesAsk:         64,
		NoBid:          36,
		NoAsk:          38,
		LastPrice:      63,
		PreviousPrice:  61,
		Volume:         45230,
		Volume24h:      12500,
		Liquidity:      89000,
		OpenInterest:   34000,
	},
	"ETH-4K": {
		Ticker:         "ETH-4K",
		EventTicker:    "ETH-PRICE",
		Title:          "Will Ethereum exceed $4,000?",
		Subtitle:       "Resolves Yes if ETH/USD > $4,000 at expiration",
		OpenTime:       time.Now().Add(-48 * time.Hour),
		CloseTime:      time.Now().Add(48 * time.Hour),
		ExpirationTime: time.Now().Add(48 * time.Hour),
		Status:         "open",
		YesBid:         45,
		YesAsk:         47,
		NoBid:          53,
		NoAsk:          55,
		LastPrice:      46,
		PreviousPrice:  44,
		Volume:         28900,
		Volume24h:      8200,
		Liquidity:      56000,
		OpenInterest:   21000,
	},
	"RAIN-NYC": {
		Ticker:         "RAIN-NYC",
		EventTicker:    "WEATHER-NYC",
		Title:          "Will it rain in NYC tomorrow?",
		Subtitle:       "Resolves Yes if >0.1in precipitation recorded",
		OpenTime:       time.Now().Add(-12 * time.Hour),
		CloseTime:      time.Now().Add(24 * time.Hour),
		ExpirationTime: time.Now().Add(24 * time.Hour),
		Status:         "open",
		YesBid:         71,
		YesAsk:         73,
		NoBid:          27,
		NoAsk:          29,
		LastPrice:      72,
		PreviousPrice:  68,
		Volume:         5400,
		Volume24h:      3200,
		Liquidity:      12000,
		OpenInterest:   4500,
	},
}

// defaultMockMarket is used for unknown tickers
var defaultMockMarket = &Market{
	Ticker:         "UNKNOWN",
	EventTicker:    "UNKNOWN-EVENT",
	Title:          "Unknown Market",
	Subtitle:       "Fallback market for testing",
	OpenTime:       time.Now().Add(-24 * time.Hour),
	CloseTime:      time.Now().Add(24 * time.Hour),
	ExpirationTime: time.Now().Add(24 * time.Hour),
	Status:         "open",
	YesBid:         50,
	YesAsk:         52,
	NoBid:          48,
	NoAsk:          50,
	LastPrice:      51,
	PreviousPrice:  50,
	Volume:         1000,
	Volume24h:      500,
	Liquidity:      5000,
	OpenInterest:   2000,
}

// GetMockMarket returns a market fixture with slight price jitter
func GetMockMarket(ticker string) *Market {
	base, ok := mockMarkets[ticker]
	if !ok {
		base = defaultMockMarket
	}

	// Clone and add jitter
	m := *base
	m.Ticker = ticker // Use requested ticker even for fallback

	jitter := rand.Intn(3) - 1 // -1, 0, or +1
	m.YesBid += jitter
	m.YesAsk += jitter
	m.NoBid -= jitter
	m.NoAsk -= jitter
	m.LastPrice += jitter
	m.Volume += rand.Intn(100)
	m.Volume24h += rand.Intn(50)

	return &m
}

// GetMockOrderbook generates a realistic orderbook
func GetMockOrderbook(ticker string) *Orderbook {
	basePrice := 50
	if m, ok := mockMarkets[ticker]; ok {
		basePrice = m.YesBid
	}

	// Generate 5 levels on each side
	yes := make([]OrderbookLevel, 5)
	no := make([]OrderbookLevel, 5)

	for i := 0; i < 5; i++ {
		yes[i] = OrderbookLevel{
			Price:    basePrice - i,
			Quantity: 100 + rand.Intn(500),
		}
		no[i] = OrderbookLevel{
			Price:    (100 - basePrice) - i,
			Quantity: 100 + rand.Intn(500),
		}
	}

	return &Orderbook{Yes: yes, No: no}
}

// GetMockTrades generates recent trades
func GetMockTrades(ticker string, limit int) []Trade {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	basePrice := 50
	if m, ok := mockMarkets[ticker]; ok {
		basePrice = m.LastPrice
	}

	trades := make([]Trade, limit)
	now := time.Now()

	for i := 0; i < limit; i++ {
		side := "yes"
		if rand.Float64() > 0.5 {
			side = "no"
		}

		yesPrice := basePrice + rand.Intn(5) - 2
		if yesPrice < 1 {
			yesPrice = 1
		}
		if yesPrice > 99 {
			yesPrice = 99
		}

		trades[i] = Trade{
			TradeID:   randomTradeID(),
			Ticker:    ticker,
			Count:     1 + rand.Intn(50),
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
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}

// tickerHash returns a deterministic hash for a ticker string
func tickerHash(ticker string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(ticker))
	return h.Sum64()
}

// seededRand returns a deterministic rand.Rand for a ticker
func seededRand(ticker string) *rand.Rand {
	return rand.New(rand.NewSource(int64(tickerHash(ticker))))
}

// GenerateMockMarket creates deterministic market data based on ticker hash
func GenerateMockMarket(ticker string) *Market {
	r := seededRand(ticker)
	hash := tickerHash(ticker)

	// Derive base price from hash (20-80 range for realistic spreads)
	basePrice := int(hash%61) + 20

	// Generate deterministic but varied market characteristics
	volume := int(hash%100000) + 1000
	liquidity := int((hash>>8)%200000) + 5000

	return &Market{
		Ticker:         ticker,
		EventTicker:    fmt.Sprintf("EVENT-%s", ticker),
		Title:          fmt.Sprintf("Mock Market %s", ticker),
		Subtitle:       "Generated mock market for benchmarking",
		OpenTime:       time.Now().Add(-24 * time.Hour),
		CloseTime:      time.Now().Add(72 * time.Hour),
		ExpirationTime: time.Now().Add(72 * time.Hour),
		Status:         "open",
		YesBid:         basePrice - 1 + r.Intn(3) - 1,
		YesAsk:         basePrice + 1 + r.Intn(3) - 1,
		NoBid:          (100 - basePrice) - 1 + r.Intn(3) - 1,
		NoAsk:          (100 - basePrice) + 1 + r.Intn(3) - 1,
		LastPrice:      basePrice + r.Intn(3) - 1,
		PreviousPrice:  basePrice + r.Intn(5) - 2,
		Volume:         volume + r.Intn(1000),
		Volume24h:      volume/4 + r.Intn(500),
		Liquidity:      liquidity,
		OpenInterest:   int((hash>>16)%50000) + 1000,
	}
}

// GenerateMockOrderbook creates deterministic orderbook based on ticker hash
func GenerateMockOrderbook(ticker string) *Orderbook {
	r := seededRand(ticker)
	hash := tickerHash(ticker)
	basePrice := int(hash%61) + 20

	yes := make([]OrderbookLevel, 5)
	no := make([]OrderbookLevel, 5)

	for i := 0; i < 5; i++ {
		yes[i] = OrderbookLevel{
			Price:    basePrice - i,
			Quantity: 100 + r.Intn(500),
		}
		no[i] = OrderbookLevel{
			Price:    (100 - basePrice) - i,
			Quantity: 100 + r.Intn(500),
		}
	}

	return &Orderbook{Yes: yes, No: no}
}

// GenerateMockTrades creates deterministic trades based on ticker hash
func GenerateMockTrades(ticker string, limit int) []Trade {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	r := seededRand(ticker)
	hash := tickerHash(ticker)
	basePrice := int(hash%61) + 20
	now := time.Now()

	trades := make([]Trade, limit)
	for i := 0; i < limit; i++ {
		side := "yes"
		if r.Float64() > 0.5 {
			side = "no"
		}

		yesPrice := basePrice + r.Intn(5) - 2
		if yesPrice < 1 {
			yesPrice = 1
		}
		if yesPrice > 99 {
			yesPrice = 99
		}

		// Deterministic trade ID from ticker + index
		tradeID := fmt.Sprintf("%016x", tickerHash(fmt.Sprintf("%s-%d", ticker, i)))

		trades[i] = Trade{
			TradeID:   tradeID,
			Ticker:    ticker,
			Count:     1 + r.Intn(50),
			YesPrice:  yesPrice,
			NoPrice:   100 - yesPrice,
			TakerSide: side,
			CreatedAt: now.Add(-time.Duration(i) * time.Minute),
		}
	}

	return trades
}
