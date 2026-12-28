package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// CreateAddress answers 201 with the caller's new address, 409 past the limit, 422 naming the refused field, and 401
// to a request with no caller.
func TestHandlerCreateAddress(t *testing.T) {
	const path = "/v1/account/addresses"
	tCases := []struct {
		name   string
		target string
		body   string
		mock   func(f *fixture)
		want   outcome
	}{
		{
			name:   "an address is created for the caller",
			target: path,
			body:   addressBody,
			mock: func(f *fixture) {
				f.addresses.EXPECT().CreateAddress(gomock.Any(), userID, addressInput()).Return(addressFixture(), nil)
			},
			want: outcome{status: 201, body: addressJSON},
		},
		{
			name:   "an address past the limit is a conflict",
			target: path,
			body:   addressBody,
			mock: func(f *fixture) {
				f.addresses.EXPECT().CreateAddress(gomock.Any(), userID, gomock.Any()).
					Return(usecase.AddressView{}, domain.ErrAddressLimit)
			},
			want: outcome{status: 409, code: "address_limit_reached"},
		},
		{
			name:   "a missing city is refused before the use cases are called",
			target: path,
			body:   strings.Replace(addressBody, `"city":"Jakarta",`, "", 1),
			want:   outcome{status: 422, code: "validation_failed", field: "city"},
		},
		{
			name:   "a refused postal code names its field",
			target: path,
			body:   addressBody,
			mock: func(f *fixture) {
				f.addresses.EXPECT().CreateAddress(gomock.Any(), userID, gomock.Any()).
					Return(usecase.AddressView{}, domain.ErrInvalidPostalCode)
			},
			want: outcome{status: 422, code: "validation_failed", field: "postal_code"},
		},
		{
			name:   "creating with no caller is unauthenticated",
			target: "/v2/account/addresses",
			body:   addressBody,
			want:   outcome{status: 401, code: "unauthenticated", challenge: "Bearer"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}

			recorder := f.serve(http.MethodPost, tc.target, tc.body)

			f.check(t, recorder, tc.want)
		})
	}
}
