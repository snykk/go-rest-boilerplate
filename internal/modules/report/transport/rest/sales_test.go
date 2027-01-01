package rest_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// GET /reports/sales returns the days and the totals of the period asked for, as empty lists when it has none, and
// refuses a period that is none. The cause of an unexpected error is logged, never returned.
func TestHandlerSales(t *testing.T) {
	first, last := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	returns := func(from, to time.Time, report usecase.SalesReport, err error) func(useCases *MockUseCases) {
		return func(useCases *MockUseCases) {
			useCases.EXPECT().Sales(gomock.Any(), from, to).Return(report, err)
		}
	}
	tCases := []struct {
		name       string
		query      string
		mock       func(useCases *MockUseCases)
		wantStatus int
		wantCode   string // the problem code; "" on success
		want       string
	}{
		{
			name:  "the days asked for",
			query: "?from=2026-12-28&to=2026-12-29",
			mock: returns(first, last, usecase.SalesReport{
				Period: domain.Period{From: first, To: last},
				Days: []domain.DailySales{
					{Day: first, Currency: "USD", Orders: 2, Revenue: 4500},
					{Day: last, Currency: "USD", Refunds: 2250},
				},
				Totals: []domain.Total{{Currency: "USD", Orders: 2, Revenue: 4500, Refunds: 2250}},
			}, nil),
			wantStatus: http.StatusOK,
			want: `{"from":"2026-12-28","to":"2026-12-29","days":[` +
				`{"day":"2026-12-28","currency":"USD","orders":2,"revenue":4500,"refunds":0,"net":4500},` +
				`{"day":"2026-12-29","currency":"USD","orders":0,"revenue":0,"refunds":2250,"net":-2250}],` +
				`"totals":[{"currency":"USD","orders":2,"revenue":4500,"refunds":2250,"net":2250}]}`,
		},
		{
			name: "no days",
			mock: returns(time.Time{}, time.Time{},
				usecase.SalesReport{Period: domain.Period{From: first, To: last}}, nil),
			wantStatus: http.StatusOK,
			want:       `{"from":"2026-12-28","to":"2026-12-29","days":[],"totals":[]}`,
		},
		{
			name:       "a day that is none",
			query:      "?from=yesterday",
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_query",
		},
		{
			name:       "a time where a day belongs",
			query:      "?to=2026-12-28T09:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_query",
		},
		{
			name:       "a period that is none",
			query:      "?from=2026-12-29&to=2026-12-28",
			mock:       returns(last, first, usecase.SalesReport{}, domain.ErrInvalidPeriod),
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_query",
		},
		{
			name: "a store failure",
			mock: returns(time.Time{}, time.Time{}, usecase.SalesReport{},
				errors.New("dial tcp 10.0.0.1:5432: connection refused")),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases, logs := NewMockUseCases(gomock.NewController(t)), &bytes.Buffer{}
			if tc.mock != nil {
				tc.mock(useCases)
			}
			router := httpserver.NewRouter()
			rest.NewHandler(useCases, slog.New(slog.NewJSONHandler(logs, nil))).Routes(router.Group("/v1"))
			recorder := httptest.NewRecorder()

			request := httptest.NewRequest(http.MethodGet, "/v1/reports/sales"+tc.query, nil)
			router.Handler().ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", recorder.Code, tc.wantStatus, recorder.Body)
			}
			if tc.wantCode == "internal" {
				if strings.Contains(recorder.Body.String(), "10.0.0.1") || !strings.Contains(logs.String(), "10.0.0.1") {
					t.Errorf("body = %s and logs = %s, want the cause in the logs alone", recorder.Body, logs)
				}
			}
			if tc.wantCode != "" {
				var problem httpserver.Problem
				if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil || problem.Code != tc.wantCode {
					t.Errorf("problem = %s, %v, want code %s", recorder.Body, err, tc.wantCode)
				}
				return
			}
			var got, want any
			if err := errors.Join(json.Unmarshal(recorder.Body.Bytes(), &got), json.Unmarshal([]byte(tc.want), &want)); err != nil {
				t.Fatalf("decode = %v, want nil", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("body = %s, want %s", recorder.Body, tc.want)
			}
		})
	}
}
