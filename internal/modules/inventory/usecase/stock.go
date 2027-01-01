package usecase

import "github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"

// StockView is the stock of a product as the use cases return it.
type StockView struct {
	ProductID string
	OnHand    int
	Reserved  int
	Available int
}

// StockDeps are the ports a StockUsecase works with.
type StockDeps struct {
	Stock    StockRepository
	Products Products
	Unit     UnitOfWork
	Clock    Clock
	IDs      IDGenerator
}

// StockUsecase runs the use cases on the stock of products. It is safe for concurrent use when its ports are.
type StockUsecase struct {
	stock    StockRepository
	products Products
	unit     UnitOfWork
	announce announcer
}

// NewStockUsecase returns a StockUsecase working with deps.
func NewStockUsecase(deps StockDeps) *StockUsecase {
	return &StockUsecase{
		stock:    deps.Stock,
		products: deps.Products,
		unit:     deps.Unit,
		announce: announcer{clock: deps.Clock, ids: deps.IDs},
	}
}

func stockViewOf(stock domain.Stock) StockView {
	return StockView{
		ProductID: stock.ProductID,
		OnHand:    stock.OnHand,
		Reserved:  stock.Reserved,
		Available: stock.Available(),
	}
}
