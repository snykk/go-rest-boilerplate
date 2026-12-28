package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// UpdateAddress answers 200 with the caller's address as replaced, 404 for an address the caller does not hold, and
// 401 to a request with no caller.
func TestHandlerUpdateAddress(t *testing.T) {
	const path = "/v1/account/addresses/" + addressID
	tCases := []struct {
		name   string
		target string
		body   string
		mock   func(f *fixture)
		want   outcome
	}{
		{
			name:   "an address of the caller is replaced",
			target: path,
			body:   addressBody,
			mock: func(f *fixture) {
				f.addresses.EXPECT().UpdateAddress(gomock.Any(), userID, addressID, addressInput()).
					Return(addressFixture(), nil)
			},
			want: outcome{status: 200, body: addressJSON},
		},
		{
			name:   "replacing an address the caller does not hold is not found",
			target: path,
			body:   addressBody,
			mock: func(f *fixture) {
				f.addresses.EXPECT().UpdateAddress(gomock.Any(), userID, addressID, gomock.Any()).
					Return(usecase.AddressView{}, domain.ErrAddressNotFound)
			},
			want: outcome{status: 404, code: "not_found"},
		},
		{
			name:   "replacing with no caller is unauthenticated",
			target: "/v2/account/addresses/" + addressID,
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

			recorder := f.serve(http.MethodPut, tc.target, tc.body)

			f.check(t, recorder, tc.want)
		})
	}
}
