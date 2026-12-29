package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// DeleteAddress answers 204 once the caller's address is deleted, 404 for an address the caller does not hold, and 401
// to a request with no caller.
func TestHandlerDeleteAddress(t *testing.T) {
	const path = "/v1/account/addresses/" + addressID
	tCases := []struct {
		name   string
		target string
		mock   func(f *fixture)
		want   outcome
	}{
		{
			name:   "an address of the caller is deleted",
			target: path,
			mock: func(f *fixture) {
				f.addresses.EXPECT().DeleteAddress(gomock.Any(), userID, addressID).Return(nil)
			},
			want: outcome{status: 204},
		},
		{
			name:   "deleting an address the caller does not hold is not found",
			target: path,
			mock: func(f *fixture) {
				f.addresses.EXPECT().DeleteAddress(gomock.Any(), userID, addressID).Return(domain.ErrAddressNotFound)
			},
			want: outcome{status: 404, code: "not_found"},
		},
		{
			name:   "deleting with no caller is unauthenticated",
			target: "/v2/account/addresses/" + addressID,
			want:   outcome{status: 401, code: "unauthenticated", challenge: "Bearer"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}

			recorder := f.serve(http.MethodDelete, tc.target, "")

			f.check(t, recorder, tc.want)
		})
	}
}
