package usecase

import "github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"

// StockView is the stock of a product as the use cases return it.
type StockView struct {
	ProductID string
	OnHand    int
	Reserved  int
	Available int
}

// StockUsecase runs the use cases on the stock of products. It is safe for concurrent use when its ports are.
type StockUsecase struct {
	stock    StockRepository
	products Products
}

// NewStockUsecase returns a StockUsecase working with the given ports.
func NewStockUsecase(stock StockRepository, products Products) *StockUsecase {
	return &StockUsecase{stock: stock, products: products}
}

func stockViewOf(stock domain.Stock) StockView {
	return StockView{
		ProductID: stock.ProductID,
		OnHand:    stock.OnHand,
		Reserved:  stock.Reserved,
		Available: stock.Available(),
	}
}
