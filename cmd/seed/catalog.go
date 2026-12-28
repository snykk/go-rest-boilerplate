package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
)

// categorySeed is a category of the store. Its parent, if any, comes before it.
type categorySeed struct {
	name   string
	parent string
}

var categorySeeds = []categorySeed{
	{name: "Kitchen"},
	{name: "Mugs", parent: "Kitchen"},
	{name: "Stationery"},
}

// productSeed is a product of the store, with its price in the minor unit of the store's currency and the units on
// hand. The one without any is for the refusal of an order that lacks stock.
type productSeed struct {
	sku         string
	name        string
	description string
	category    string
	price       int64
	onHand      int
}

var productSeeds = []productSeed{
	{sku: "MUG-01", name: "Stoneware mug", description: "Holds 350 ml.", category: "Mugs", price: 1250, onHand: 40},
	{sku: "MUG-02", name: "Enamel mug", description: "Survives a fall.", category: "Mugs", price: 1400, onHand: 25},
	{sku: "MUG-03", name: "Travel mug", description: "Keeps tea warm.", category: "Mugs", price: 2200, onHand: 30},
	{sku: "MUG-04", name: "Espresso cup", description: "Holds 80 ml.", category: "Mugs", price: 900, onHand: 35},
	{sku: "KIT-01", name: "Chopping board", description: "Made of oak.", category: "Kitchen", price: 2800, onHand: 15},
	{sku: "KIT-02", name: "Paring knife", description: "Short and sharp.", category: "Kitchen", price: 1900, onHand: 20},
	{sku: "KIT-03", name: "Tea towel", description: "Woven cotton.", category: "Kitchen", price: 750, onHand: 60},
	{sku: "KIT-04", name: "Pour-over set", description: "Out of stock.", category: "Kitchen", price: 4500, onHand: 0},
	{sku: "STA-01", name: "Notebook", description: "Ruled, 160 pages.", category: "Stationery", price: 1100, onHand: 50},
	{sku: "STA-02", name: "Fountain pen", description: "The last one.", category: "Stationery", price: 3600, onHand: 1},
	{sku: "STA-03", name: "Desk pad", description: "Made of felt.", category: "Stationery", price: 2400, onHand: 12},
	{sku: "STA-04", name: "Pencil set", description: "Twelve pencils.", category: "Stationery", price: 650, onHand: 45},
}

// createCatalog creates the categories and the products that do not exist, and stocks each product that has nothing
// available.
func (s *seeder) createCatalog(ctx context.Context) error {
	categoryIDs, err := s.categoryIDs(ctx)
	if err != nil {
		return err
	}
	for _, category := range categorySeeds {
		if err := s.createCategory(ctx, category, categoryIDs); err != nil {
			return fmt.Errorf("category %s: %w", category.name, err)
		}
	}

	productIDs, err := s.productIDs(ctx)
	if err != nil {
		return err
	}
	for _, product := range productSeeds {
		if err := s.createProduct(ctx, product, categoryIDs[product.category], productIDs); err != nil {
			return fmt.Errorf("product %s: %w", product.sku, err)
		}
	}
	return nil
}

// createCategory creates the category unless ids, the IDs by name, has it, and adds it there.
func (s *seeder) createCategory(ctx context.Context, category categorySeed, ids map[string]string) error {
	if _, exists := ids[category.name]; exists {
		s.log.InfoContext(ctx, "category exists", slog.String("name", category.name))
		return nil
	}

	request := map[string]string{"name": category.name}
	if category.parent != "" {
		request["parent_id"] = ids[category.parent]
	}
	var created struct {
		ID string `json:"id"`
	}
	err := s.api.do(ctx, s.staff, http.MethodPost, "/v1/categories", request, &created, http.StatusCreated)
	if err != nil {
		return err
	}
	ids[category.name] = created.ID
	s.log.InfoContext(ctx, "category created", slog.String("name", category.name))
	return nil
}

// createProduct creates the product in the category unless ids, the IDs by SKU, has it, and stocks it. A product that
// staff took out of sale is not in ids, but its SKU is taken: it is left alone.
func (s *seeder) createProduct(
	ctx context.Context, product productSeed, categoryID string, ids map[string]string,
) error {
	if productID, exists := ids[product.sku]; exists {
		s.log.InfoContext(ctx, "product exists", slog.String("sku", product.sku))
		return s.stock(ctx, productID, product)
	}

	var created struct {
		ID string `json:"id"`
	}
	err := s.api.do(ctx, s.staff, http.MethodPost, "/v1/products", map[string]any{
		"sku":         product.sku,
		"name":        product.name,
		"description": product.description,
		"category_id": categoryID,
		"price":       product.price,
	}, &created, http.StatusCreated)
	if hasProblem(err, "sku_taken") {
		s.log.InfoContext(ctx, "product exists, not for sale", slog.String("sku", product.sku))
		return nil
	}
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "product created", slog.String("sku", product.sku))
	return s.stock(ctx, created.ID, product)
}

// stock counts the product's units on hand unless some are available or the product has none to count.
func (s *seeder) stock(ctx context.Context, productID string, product productSeed) error {
	if product.onHand == 0 {
		return nil
	}
	target := "/v1/products/" + productID + "/stock"
	var level struct {
		Available int `json:"available"`
	}
	if err := s.api.do(ctx, "", http.MethodGet, target, nil, &level, http.StatusOK); err != nil {
		return fmt.Errorf("read the stock: %w", err)
	}
	if level.Available > 0 {
		return nil
	}

	count := map[string]int{"on_hand": product.onHand}
	if err := s.api.do(ctx, s.staff, http.MethodPut, target, count, nil, http.StatusOK); err != nil {
		return fmt.Errorf("count the stock: %w", err)
	}
	s.log.InfoContext(ctx, "product stocked", slog.String("sku", product.sku), slog.Int("on_hand", product.onHand))
	return nil
}

// categoryIDs returns the IDs of the store's categories, by name.
func (s *seeder) categoryIDs(ctx context.Context) (map[string]string, error) {
	type category struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var tree struct {
		Items []struct {
			category
			Children []category `json:"children"`
		} `json:"items"`
	}
	if err := s.api.do(ctx, "", http.MethodGet, "/v1/categories", nil, &tree, http.StatusOK); err != nil {
		return nil, fmt.Errorf("list the categories: %w", err)
	}

	ids := map[string]string{}
	for _, parent := range tree.Items {
		ids[parent.Name] = parent.ID
		for _, child := range parent.Children {
			ids[child.Name] = child.ID
		}
	}
	return ids, nil
}

// productIDs returns the IDs of the products the store sells, by SKU, which it reads page by page.
func (s *seeder) productIDs(ctx context.Context) (map[string]string, error) {
	ids := map[string]string{}
	for offset := 0; ; {
		var page struct {
			Items []struct {
				ID  string `json:"id"`
				SKU string `json:"sku"`
			} `json:"items"`
			Total int `json:"total"`
		}
		target := "/v1/products?limit=100&offset=" + strconv.Itoa(offset)
		if err := s.api.do(ctx, "", http.MethodGet, target, nil, &page, http.StatusOK); err != nil {
			return nil, fmt.Errorf("list the products: %w", err)
		}

		for _, product := range page.Items {
			ids[product.SKU] = product.ID
		}
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			return ids, nil
		}
	}
}
