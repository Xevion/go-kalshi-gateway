package kalshi

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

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

type marketResponse struct {
	Market Market `json:"market"`
}

type OrderbookLevel struct {
	Price    int `json:"price"`
	Quantity int `json:"quantity"`
}

type Orderbook struct {
	Yes []OrderbookLevel `json:"yes"`
	No  []OrderbookLevel `json:"no"`
}

type orderbookResponse struct {
	Orderbook Orderbook `json:"orderbook"`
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

// RichMarket combines market data with orderbook and recent trades
type RichMarket struct {
	Market       *Market    `json:"market"`
	Orderbook    *Orderbook `json:"orderbook,omitempty"`
	RecentTrades []Trade    `json:"recent_trades,omitempty"`
	FetchedAt    time.Time  `json:"fetched_at"`
}
