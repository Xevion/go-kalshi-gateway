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
