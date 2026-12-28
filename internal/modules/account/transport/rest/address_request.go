package rest

import "github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"

// addressRequest is the body of POST and PUT on /v1/account/addresses. Recipient, street, city and postal code
// are 1 to 200 characters.
type addressRequest struct {
	Recipient string `json:"recipient" validate:"required" example:"Ada Lovelace"`
	// Phone is at most 32 characters.
	Phone      string `json:"phone" example:"+62 812 0000 0000"`
	Street     string `json:"street" validate:"required" example:"Jl. Sudirman 1"`
	City       string `json:"city" validate:"required" example:"Jakarta"`
	PostalCode string `json:"postal_code" validate:"required" example:"10110"`
	// Note is at most 500 characters.
	Note string `json:"note" example:"Ring twice"`
} // @name AddressRequest

func (r addressRequest) input() usecase.AddressInput {
	return usecase.AddressInput(r)
}
