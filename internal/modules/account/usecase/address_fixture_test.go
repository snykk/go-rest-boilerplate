package usecase_test

import (
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

const addressID = "address-1"

// addressFixture is an AddressUsecase over a mocked repository, at baseTime, that names new addresses "id-1",
// "id-2" and so on.
type addressFixture struct {
	addresses *MockAddressRepository
	useCase   *usecase.AddressUsecase
}

func newAddressFixture(t *testing.T) *addressFixture {
	t.Helper()
	addresses := NewMockAddressRepository(gomock.NewController(t))
	return &addressFixture{
		addresses: addresses,
		useCase: usecase.NewAddressUsecase(usecase.AddressDeps{
			Addresses: addresses,
			Clock:     fixedClock{},
			IDs:       &sequenceIDs{},
		}),
	}
}

// inputFixture is Ada's address as she writes it.
func inputFixture() usecase.AddressInput {
	return usecase.AddressInput{
		Recipient:  "Ada Lovelace",
		Phone:      "+62 812 0000 0000",
		Street:     "Jl. Sudirman 1",
		City:       "Jakarta",
		PostalCode: "10110",
		Note:       "Ring twice",
	}
}

// storedAddress is Ada's address as the repository keeps it under id, created at baseTime and changed at
// updatedAt.
func storedAddress(id string, updatedAt time.Time) *domain.Address {
	return domain.RestoreAddress(domain.AddressStored{
		ID:        id,
		UserID:    userID,
		Details:   domain.AddressDetails(inputFixture()),
		CreatedAt: baseTime,
		UpdatedAt: updatedAt,
	})
}

// addressView is storedAddress as the use cases return it.
func addressView(id string, updatedAt time.Time) usecase.AddressView {
	return usecase.AddressView{
		ID:         id,
		Recipient:  "Ada Lovelace",
		Phone:      "+62 812 0000 0000",
		Street:     "Jl. Sudirman 1",
		City:       "Jakarta",
		PostalCode: "10110",
		Note:       "Ring twice",
		CreatedAt:  baseTime,
		UpdatedAt:  updatedAt,
	}
}
