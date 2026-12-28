package usecase

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// AddressView is a shipping address as the use cases return it.
type AddressView struct {
	ID         string
	Recipient  string
	Phone      string
	Street     string
	City       string
	PostalCode string
	Note       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AddressInput is what a user writes in an address. Phone and Note may be empty.
type AddressInput struct {
	Recipient  string
	Phone      string
	Street     string
	City       string
	PostalCode string
	Note       string
}

// AddressDeps are the ports an AddressUsecase works with.
type AddressDeps struct {
	Addresses AddressRepository
	Clock     Clock
	IDs       IDGenerator
}

// AddressUsecase runs the use cases on the shipping addresses of a user. Every method takes the ID of the
// signed-in user, and treats an address of another user as one that does not exist. It is safe for concurrent
// use when its ports are.
type AddressUsecase struct {
	addresses AddressRepository
	clock     Clock
	ids       IDGenerator
}

// NewAddressUsecase returns an AddressUsecase working with deps.
func NewAddressUsecase(deps AddressDeps) *AddressUsecase {
	return &AddressUsecase{
		addresses: deps.Addresses,
		clock:     deps.Clock,
		ids:       deps.IDs,
	}
}

func addressViewOf(address *domain.Address) AddressView {
	details := address.Details()
	return AddressView{
		ID:         address.ID(),
		Recipient:  details.Recipient,
		Phone:      details.Phone,
		Street:     details.Street,
		City:       details.City,
		PostalCode: details.PostalCode,
		Note:       details.Note,
		CreatedAt:  address.CreatedAt(),
		UpdatedAt:  address.UpdatedAt(),
	}
}
