package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// ListAddresses answers 200 with the caller's own addresses, an empty list when they have none, and 401 to a request
// with no caller. An unexpected error is a 500 that does not leak its cause.
func TestHandlerListAddresses(t *testing.T) {
	const path = "/v1/account/addresses"
	tCases := []struct {
		name   string
		target string
		mock   func(f *fixture)
		want   outcome
	}{
		{
			name:   "the caller's addresses are listed",
			target: path,
			mock: func(f *fixture) {
				f.addresses.EXPECT().ListAddresses(gomock.Any(), userID).
					Return([]usecase.AddressView{addressFixture()}, nil)
			},
			want: outcome{status: 200, body: `{"items":[` + addressJSON + `]}`},
		},
		{
			name:   "a caller with no address gets an empty list, not null",
			target: path,
			mock: func(f *fixture) {
				f.addresses.EXPECT().ListAddresses(gomock.Any(), userID).Return(nil, nil)
			},
			want: outcome{status: 200, body: `{"items":[]}`},
		},
		{
			name:   "an unexpected error while listing is an internal error that does not leak its cause",
			target: path,
			mock: func(f *fixture) {
				f.addresses.EXPECT().ListAddresses(gomock.Any(), userID).Return(nil, errStoreDown)
			},
			want: outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
		{
			name:   "listing with no caller is unauthenticated",
			target: "/v2/account/addresses",
			want:   outcome{status: 401, code: "unauthenticated", challenge: "Bearer"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}

			recorder := f.serve(http.MethodGet, tc.target, "")

			f.check(t, recorder, tc.want)
		})
	}
}
