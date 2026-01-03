package kalshi

import (
	"time"
)

type Market struct {
	Ticker         string    `json:"ticker"`
	EventTicker    string    `json:"event_ticker"`
	Title          string    `json:"title"`
	Subtitle       string    `json:"subtitle"`
	OpenTime       time.Time `json:"open_time"`
	CloseTime      time.Time `json:"close_time"`
	ExpirationTime time.Time `json:"expiration_time"`
	Status         string    `json:"status"`
	YesBid         int       `json:"yes_bid"`
	YesAsk         int       `json:"yes_ask"`
	NoBid          int       `json:"no_bid"`
	NoAsk          int       `json:"no_ask"`
	LastPrice      int       `json:"last_price"`
	PreviousPrice  int       `json:"previous_price"`
	Volume         int       `json:"volume"`
	Volume24h      int       `json:"volume_24h"`
	Liquidity      int       `json:"liquidity"`
	OpenInterest   int       `json:"open_interest"`
}

type OrderbookLevel struct {
	Price    int `json:"price"`
	Quantity int `json:"quantity"`
}

type Orderbook struct {
	Yes []OrderbookLevel `json:"yes"`
	No  []OrderbookLevel `json:"no"`
}

type Trade struct {
	TradeID   string    `json:"trade_id"`
	Ticker    string    `json:"ticker"`
	Count     int       `json:"count"`
	YesPrice  int       `json:"yes_price"`
	NoPrice   int       `json:"no_price"`
	TakerSide string    `json:"taker_side"`
	CreatedAt time.Time `json:"created_time"`
}

type RichMarket struct {
	Market       *Market    `json:"market"`
	Orderbook    *Orderbook `json:"orderbook,omitempty"`
	RecentTrades []Trade    `json:"recent_trades,omitempty"`
	FetchedAt    time.Time  `json:"fetched_at"`
}

type Series struct {
	Ticker    string   `json:"ticker"`
	Title     string   `json:"title"`
	Category  string   `json:"category"`
	Frequency string   `json:"frequency,omitempty"`
	Tags      []string `json:"tags,omitempty"`
}

type Event struct {
	EventTicker       string   `json:"event_ticker"`
	SeriesTicker      string   `json:"series_ticker"`
	Title             string   `json:"title"`
	SubTitle          string   `json:"sub_title,omitempty"`
	Category          string   `json:"category"`
	MutuallyExclusive bool     `json:"mutually_exclusive"`
	Markets           []Market `json:"markets,omitempty"`
}

type EventOverview struct {
	Event             *Event         `json:"event"`
	MarketCount       int            `json:"market_count"`
	TotalVolume       int            `json:"total_volume"`
	Volume24h         int            `json:"volume_24h"`
	TotalLiquidity    int            `json:"total_liquidity"`
	TotalOpenInterest int            `json:"total_open_interest"`
	StatusCounts      map[string]int `json:"status_counts"`
	FetchedAt         time.Time      `json:"fetched_at"`
}

type DayHours struct {
	OpenTime  string `json:"open_time"`
	CloseTime string `json:"close_time"`
}

type StandardHours struct {
	StartTime time.Time  `json:"start_time"`
	EndTime   time.Time  `json:"end_time"`
	Monday    []DayHours `json:"monday,omitempty"`
	Tuesday   []DayHours `json:"tuesday,omitempty"`
	Wednesday []DayHours `json:"wednesday,omitempty"`
	Thursday  []DayHours `json:"thursday,omitempty"`
	Friday    []DayHours `json:"friday,omitempty"`
	Saturday  []DayHours `json:"saturday,omitempty"`
	Sunday    []DayHours `json:"sunday,omitempty"`
}

type MaintenanceWindow struct {
	StartDatetime time.Time `json:"start_datetime"`
	EndDatetime   time.Time `json:"end_datetime"`
}

type Schedule struct {
	StandardHours      []StandardHours     `json:"standard_hours,omitempty"`
	MaintenanceWindows []MaintenanceWindow `json:"maintenance_windows,omitempty"`
}

type ExchangeStatus struct {
	ExchangeActive bool      `json:"exchange_active"`
	TradingActive  bool      `json:"trading_active"`
	Schedule       *Schedule `json:"schedule,omitempty"`
	FetchedAt      time.Time `json:"fetched_at"`
}

type CategoriesTags map[string][]string

type MarketListParams struct {
	Status       string
	EventTicker  string
	SeriesTicker string
	Cursor       string
	Limit        int
}

type seriesCacheResult struct {
	Series []Series
	Cursor string
}

type marketsCacheResult struct {
	Markets []Market
	Cursor  string
}
