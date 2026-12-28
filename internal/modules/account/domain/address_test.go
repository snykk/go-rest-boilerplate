package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// NewAddress trims every part, accepts an address with no phone and no note, and names the first part that is
// missing, too long or not on one line; only the note may hold line breaks.
func TestNewAddress(t *testing.T) {
	valid := domain.AddressDetails{
		Recipient:  "Ada Lovelace",
		Phone:      "+62 812 0000 0000",
		Street:     "Jl. Sudirman 1",
		City:       "Jakarta",
		PostalCode: "10110",
		Note:       "Ring twice",
	}
	with := func(change func(details *domain.AddressDetails)) domain.AddressDetails {
		details := valid
		change(&details)
		return details
	}
	tCases := []struct {
		name    string
		details domain.AddressDetails
		want    domain.AddressDetails
		wantErr error
	}{
		{name: "a complete address is kept", details: valid, want: valid},
		{
			name: "every part is trimmed",
			details: domain.AddressDetails{
				Recipient:  " Ada Lovelace ",
				Phone:      " +62 812 0000 0000 ",
				Street:     " Jl. Sudirman 1 ",
				City:       " Jakarta ",
				PostalCode: " 10110 ",
				Note:       " Ring twice ",
			},
			want: valid,
		},
		{
			name:    "the phone and the note may be empty",
			details: with(func(details *domain.AddressDetails) { details.Phone, details.Note = "", "" }),
			want:    with(func(details *domain.AddressDetails) { details.Phone, details.Note = "", "" }),
		},
		{
			name:    "a note may hold line breaks",
			details: with(func(details *domain.AddressDetails) { details.Note = "Ring twice\r\nor call\nme" }),
			want:    with(func(details *domain.AddressDetails) { details.Note = "Ring twice\r\nor call\nme" }),
		},
		{
			name:    "200 characters are counted, not bytes",
			details: with(func(details *domain.AddressDetails) { details.Street = strings.Repeat("é", 200) }),
			want:    with(func(details *domain.AddressDetails) { details.Street = strings.Repeat("é", 200) }),
		},
		{
			name:    "a blank recipient is refused",
			details: with(func(details *domain.AddressDetails) { details.Recipient = "  " }),
			wantErr: domain.ErrInvalidRecipient,
		},
		{
			name:    "a phone over 32 characters is refused",
			details: with(func(details *domain.AddressDetails) { details.Phone = strings.Repeat("1", 33) }),
			wantErr: domain.ErrInvalidPhone,
		},
		{
			name:    "a street over 200 characters is refused",
			details: with(func(details *domain.AddressDetails) { details.Street = strings.Repeat("a", 201) }),
			wantErr: domain.ErrInvalidStreet,
		},
		{
			name:    "a city on two lines is refused",
			details: with(func(details *domain.AddressDetails) { details.City = "Jakarta\nPusat" }),
			wantErr: domain.ErrInvalidCity,
		},
		{
			name:    "a missing postal code is refused",
			details: with(func(details *domain.AddressDetails) { details.PostalCode = "" }),
			wantErr: domain.ErrInvalidPostalCode,
		},
		{
			name:    "a note over 500 characters is refused",
			details: with(func(details *domain.AddressDetails) { details.Note = strings.Repeat("a", 501) }),
			wantErr: domain.ErrInvalidNote,
		},
		{
			name:    "a note with a control character is refused",
			details: with(func(details *domain.AddressDetails) { details.Note = "Ring\x00twice" }),
			wantErr: domain.ErrInvalidNote,
		},
		{
			name:    "text that is not UTF-8 is refused",
			details: with(func(details *domain.AddressDetails) { details.Recipient = "Ada\xff" }),
			wantErr: domain.ErrInvalidRecipient,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			address, err := domain.NewAddress("address-1", "user-1", tc.details, baseTime)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewAddress = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			want := domain.AddressStored{
				ID:        "address-1",
				UserID:    "user-1",
				Details:   tc.want,
				CreatedAt: baseTime,
				UpdatedAt: baseTime,
			}
			if got := address.Stored(); got != want {
				t.Errorf("Stored = %+v, want %+v", got, want)
			}
		})
	}
}

// Change replaces every part of a stored address and moves only its UpdatedAt; details it refuses change nothing.
func TestAddressChange(t *testing.T) {
	stored := domain.AddressStored{
		ID:     "address-1",
		UserID: "user-1",
		Details: domain.AddressDetails{
			Recipient:  "Ada",
			Street:     "Jl. Sudirman 1",
			City:       "Jakarta",
			PostalCode: "10110",
			Note:       "Ring twice",
		},
		CreatedAt: baseTime,
		UpdatedAt: baseTime,
	}
	later := baseTime.Add(time.Hour)
	address := domain.RestoreAddress(stored)

	if err := address.Change(domain.AddressDetails{Recipient: "Ada"}, later); !errors.Is(err, domain.ErrInvalidStreet) {
		t.Errorf("Change without a street = %v, want %v", err, domain.ErrInvalidStreet)
	}
	if got := address.Stored(); got != stored {
		t.Errorf("Stored after a refused change = %+v, want %+v", got, stored)
	}

	changed := stored
	changed.Details.City, changed.Details.Note, changed.UpdatedAt = "Bandung", "", later
	if err := address.Change(changed.Details, later); err != nil {
		t.Fatalf("Change = %v, want nil", err)
	}
	if got := address.Stored(); got != changed {
		t.Errorf("Stored = %+v, want %+v", got, changed)
	}
}
