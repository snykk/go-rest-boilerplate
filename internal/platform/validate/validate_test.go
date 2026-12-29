package validate_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

type sample struct {
	Title string `json:"title" validate:"required"`
	Slug  string `json:"slug" validate:"max=5"`
}

type address struct {
	City string `json:"city" validate:"required"`
}

type line struct {
	Quantity int `json:"quantity" validate:"min=1"`
}

type nested struct {
	Address address  `json:"address"`
	Billing *address `json:"billing"`
}

type lists struct {
	Items []line    `json:"items" validate:"dive"`
	Rows  [][]*line `json:"rows" validate:"dive,dive"`
}

type embedding struct {
	address
	Slug string `json:"slug" validate:"max=5"`
}

type namedEmbedding struct {
	address `json:"home"`
}

type maps struct {
	Labels map[string]string `json:"labels" validate:"dive,keys,max=5,endkeys,max=5"`
	ByID   map[string]line   `json:"by_id" validate:"dive"`
}

type anyValue struct {
	Value any `json:"value"`
}

// Struct reports one error per invalid field, under the field's JSON name, without the submitted value.
func TestStruct(t *testing.T) {
	tCases := []struct {
		name        string
		in          any
		want        validate.Errors // nil means valid
		mustNotEcho string          // submitted value the error must not contain
	}{
		{name: "a valid struct passes", in: sample{Title: "t", Slug: "ok"}},
		{
			name: "a field is reported under its JSON name and rule",
			in:   sample{Slug: "ok"},
			want: validate.Errors{{Field: "title", Rule: "required", Message: "is required"}},
		},
		{
			name: "the submitted value is never echoed",
			in:   sample{Title: "t", Slug: "super-secret-value"},
			want: validate.Errors{{
				Field:   "slug",
				Rule:    "max",
				Message: "must be at most 5 characters",
			}},
			mustNotEcho: "super-secret-value",
		},
		{
			name: "every invalid field is reported",
			in:   sample{Slug: "too-long"},
			want: validate.Errors{
				{Field: "title", Rule: "required", Message: "is required"},
				{Field: "slug", Rule: "max", Message: "must be at most 5 characters"},
			},
		},
		{
			name: "a field of a nested struct is reported under its path, behind a pointer too",
			in:   nested{Billing: &address{}},
			want: validate.Errors{
				{Field: "address.city", Rule: "required", Message: "is required"},
				{Field: "billing.city", Rule: "required", Message: "is required"},
			},
		},
		{
			name: "a field in a list is reported with its index",
			in: lists{
				Items: []line{{Quantity: 1}, {Quantity: 0}},
				Rows:  [][]*line{{{Quantity: 1}, {Quantity: 0}}},
			},
			want: validate.Errors{
				{Field: "items[1].quantity", Rule: "min", Message: "must be at least 1"},
				{Field: "rows[0][1].quantity", Rule: "min", Message: "must be at least 1"},
			},
		},
		{
			name: "a field of an embedded struct is reported as its own",
			in:   embedding{Slug: "ok"},
			want: validate.Errors{{Field: "city", Rule: "required", Message: "is required"}},
		},
		{
			name: "a field of an embedded struct with a JSON name is reported under that name",
			in:   namedEmbedding{},
			want: validate.Errors{{Field: "home.city", Rule: "required", Message: "is required"}},
		},
		{
			name: "a field of a struct held by an interface is reported under its path",
			in:   anyValue{Value: &address{}},
			want: validate.Errors{{Field: "value.city", Rule: "required", Message: "is required"}},
		},
		{
			name:        "a map's invalid value is reported under the map, without its key",
			in:          maps{Labels: map[string]string{"k].x": "too-long"}},
			want:        validate.Errors{{Field: "labels", Rule: "max", Message: "must be at most 5 characters"}},
			mustNotEcho: "k].x",
		},
		{
			name:        "a map's invalid key is reported under the map and never echoed",
			in:          maps{Labels: map[string]string{"secret-key": "ok"}},
			want:        validate.Errors{{Field: "labels", Rule: "max", Message: "must be at most 5 characters"}},
			mustNotEcho: "secret-key",
		},
		{
			name:        "a field of a map's struct is reported under the map",
			in:          maps{ByID: map[string]line{"0": {Quantity: 0}}},
			want:        validate.Errors{{Field: "by_id", Rule: "min", Message: "must be at least 1"}},
			mustNotEcho: "0",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validate.Struct(tc.in)

			var got validate.Errors
			if err != nil && !errors.As(err, &got) {
				t.Fatalf("Struct = %v, want validate.Errors", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Struct = %+v, want %+v", got, tc.want)
			}
			if tc.mustNotEcho != "" && strings.Contains(err.Error(), tc.mustNotEcho) {
				t.Errorf("Struct error = %q, want it without %q", err, tc.mustNotEcho)
			}
		})
	}
}
