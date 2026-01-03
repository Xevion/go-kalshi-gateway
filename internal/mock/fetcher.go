package mock

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

type MarketFetcher struct {
	mock.Mock
}

func (m *MarketFetcher) GetRichMarket(ctx context.Context, ticker string) (*kalshi.RichMarket, error) {
	args := m.Called(ctx, ticker)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*kalshi.RichMarket), args.Error(1)
}

func NewFixtureMarket(ticker string) *kalshi.RichMarket {
	market := GetFixtureMarket(ticker)
	orderbook := GetFixtureOrderbook(ticker)
	trades := GetFixtureTrades(ticker, 20)

	return &kalshi.RichMarket{
		Market:       market,
		Orderbook:    orderbook,
		RecentTrades: trades,
		FetchedAt:    time.Now(),
	}
}
