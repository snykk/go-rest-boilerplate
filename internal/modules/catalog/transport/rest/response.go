package rest

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// productResponse is a product as the API returns it.
type productResponse struct {
	ID          string `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"`
	SKU         string `json:"sku" example:"MUG-01"`
	Name        string `json:"name" example:"Mug"`
	Description string `json:"description" example:"Holds tea."`
	CategoryID  string `json:"category_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c47"`
	// Price is in the minor unit of the currency: 1250 USD is $12.50.
	Price     int64     `json:"price" example:"1250"`
	Currency  string    `json:"currency" example:"USD"`
	Active    bool      `json:"active" example:"true"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
} // @name Product

func toProductResponse(view usecase.ProductView) productResponse {
	return productResponse(view)
}

// productListResponse is one page of products.
type productListResponse struct {
	// Items is an empty array, never null, when the page holds no products.
	Items  []productResponse `json:"items"`
	Total  int               `json:"total" example:"1"`
	Limit  int               `json:"limit" example:"20"`
	Offset int               `json:"offset" example:"0"`
} // @name ProductList

func toProductListResponse(page usecase.ProductPage) productListResponse {
	response := productListResponse{
		Items:  make([]productResponse, len(page.Items)),
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}
	for i, view := range page.Items {
		response.Items[i] = toProductResponse(view)
	}
	return response
}

// categoryResponse is a category as the API returns it.
type categoryResponse struct {
	ID   string `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c47"`
	Name string `json:"name" example:"Kitchen"`
	// ParentID is null for a category at the top of the tree.
	ParentID *string `json:"parent_id"`
} // @name Category

func toCategoryResponse(view usecase.CategoryView) categoryResponse {
	response := categoryResponse{ID: view.ID, Name: view.Name}
	if view.ParentID != "" {
		response.ParentID = &view.ParentID
	}
	return response
}

// categoryNodeResponse is a category at the top of the tree with the ones under it.
type categoryNodeResponse struct {
	ID   string `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c47"`
	Name string `json:"name" example:"Kitchen"`
	// Children is an empty array, never null, for a category with none.
	Children []categoryResponse `json:"children"`
} // @name CategoryNode

// categoryTreeResponse is the whole category tree.
type categoryTreeResponse struct {
	// Items is an empty array, never null, when there is no category.
	Items []categoryNodeResponse `json:"items"`
} // @name CategoryTree

func toCategoryTreeResponse(tree []usecase.CategoryView) categoryTreeResponse {
	response := categoryTreeResponse{Items: make([]categoryNodeResponse, len(tree))}
	for i, node := range tree {
		children := make([]categoryResponse, len(node.Children))
		for j, child := range node.Children {
			children[j] = toCategoryResponse(child)
		}
		response.Items[i] = categoryNodeResponse{ID: node.ID, Name: node.Name, Children: children}
	}
	return response
}
