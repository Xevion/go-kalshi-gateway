package kalshi

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockMarketFetcher struct {
	mock.Mock
}

func (m *MockMarketFetcher) GetRichMarket(ctx context.Context, ticker string) (*RichMarket, error) {
	args := m.Called(ctx, ticker)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*RichMarket), args.Error(1)
}
