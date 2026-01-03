package mock

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/xevion/go-kalshi-gateway/internal/kalshi"
)

type DataFetcher struct {
	mock.Mock
}

func (m *DataFetcher) GetRichMarket(ctx context.Context, ticker string) (*kalshi.RichMarket, error) {
	args := m.Called(ctx, ticker)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*kalshi.RichMarket), args.Error(1)
}

func (m *DataFetcher) GetSeriesByCategory(ctx context.Context, category string, cursor string, limit int) ([]kalshi.Series, string, error) {
	args := m.Called(ctx, category, cursor, limit)
	if args.Get(0) == nil {
		return nil, "", args.Error(2)
	}
	return args.Get(0).([]kalshi.Series), args.String(1), args.Error(2)
}

func (m *DataFetcher) GetEventOverview(ctx context.Context, eventTicker string) (*kalshi.EventOverview, error) {
	args := m.Called(ctx, eventTicker)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*kalshi.EventOverview), args.Error(1)
}

func (m *DataFetcher) GetExchangeStatus(ctx context.Context) (*kalshi.ExchangeStatus, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*kalshi.ExchangeStatus), args.Error(1)
}

func (m *DataFetcher) GetMarkets(ctx context.Context, params kalshi.MarketListParams) ([]kalshi.Market, string, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, "", args.Error(2)
	}
	return args.Get(0).([]kalshi.Market), args.String(1), args.Error(2)
}

func (m *DataFetcher) GetCategories(ctx context.Context) (kalshi.CategoriesTags, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(kalshi.CategoriesTags), args.Error(1)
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
