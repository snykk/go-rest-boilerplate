package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxAddresses is how many shipping addresses one user may hold.
const MaxAddresses = 10

const (
	maxAddressLineLen = 200
	maxPhoneLen       = 32
	maxNoteLen        = 500
)

// Address is one shipping address of a user. Its state changes only through NewAddress and its methods, so an
// address in memory always keeps their rules.
type Address struct {
	id        string
	userID    string
	details   AddressDetails
	createdAt time.Time
	updatedAt time.Time
}

// AddressDetails are the parts of an address the user writes. Phone and Note may be empty.
type AddressDetails struct {
	Recipient  string
	Phone      string
	Street     string
	City       string
	PostalCode string
	Note       string
}

// AddressStored is the state of an address as a store keeps it, for RestoreAddress and for a store saving one.
type AddressStored struct {
	ID        string
	UserID    string
	Details   AddressDetails
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewAddress returns an address of the user created at now, with every part of details trimmed. It returns
// ErrInvalidRecipient, ErrInvalidStreet, ErrInvalidCity or ErrInvalidPostalCode unless that part is 1 to 200
// characters on one line, ErrInvalidPhone unless the phone is at most 32 characters on one line, and ErrInvalidNote
// unless the note is at most 500 characters, in which line breaks are allowed. No part may hold another control
// character or invalid UTF-8.
func NewAddress(id, userID string, details AddressDetails, now time.Time) (*Address, error) {
	address := &Address{id: id, userID: userID, createdAt: now}
	if err := address.Change(details, now); err != nil {
		return nil, err
	}
	return address, nil
}

// RestoreAddress returns the address a store kept as stored. It is for gateways that load stored addresses, not a
// way to create one: it does not check the rules again.
func RestoreAddress(stored AddressStored) *Address {
	return &Address{
		id:        stored.ID,
		userID:    stored.UserID,
		details:   stored.Details,
		createdAt: stored.CreatedAt,
		updatedAt: stored.UpdatedAt,
	}
}

// Stored returns the address's state as a store keeps it, for a gateway that saves the address.
func (a *Address) Stored() AddressStored {
	return AddressStored{
		ID:        a.id,
		UserID:    a.userID,
		Details:   a.details,
		CreatedAt: a.createdAt,
		UpdatedAt: a.updatedAt,
	}
}

// ID returns the address's identifier.
func (a *Address) ID() string { return a.id }

// Details returns the parts of the address.
func (a *Address) Details() AddressDetails { return a.details }

// CreatedAt returns when the address was created.
func (a *Address) CreatedAt() time.Time { return a.createdAt }

// UpdatedAt returns when the address last changed.
func (a *Address) UpdatedAt() time.Time { return a.updatedAt }

// Change replaces every part of the address at now. It returns the errors of NewAddress, with nothing changed.
func (a *Address) Change(details AddressDetails, now time.Time) error {
	trimmed, err := validDetails(details)
	if err != nil {
		return err
	}
	a.details, a.updatedAt = trimmed, now
	return nil
}

// validDetails returns details with every part trimmed, or the error of the first part that breaks a rule.
func validDetails(details AddressDetails) (AddressDetails, error) {
	trimmed := AddressDetails{
		Recipient:  strings.TrimSpace(details.Recipient),
		Phone:      strings.TrimSpace(details.Phone),
		Street:     strings.TrimSpace(details.Street),
		City:       strings.TrimSpace(details.City),
		PostalCode: strings.TrimSpace(details.PostalCode),
		Note:       strings.TrimSpace(details.Note),
	}
	switch {
	case !validLine(trimmed.Recipient, 1, maxAddressLineLen):
		return AddressDetails{}, ErrInvalidRecipient
	case !validLine(trimmed.Phone, 0, maxPhoneLen):
		return AddressDetails{}, ErrInvalidPhone
	case !validLine(trimmed.Street, 1, maxAddressLineLen):
		return AddressDetails{}, ErrInvalidStreet
	case !validLine(trimmed.City, 1, maxAddressLineLen):
		return AddressDetails{}, ErrInvalidCity
	case !validLine(trimmed.PostalCode, 1, maxAddressLineLen):
		return AddressDetails{}, ErrInvalidPostalCode
	case !validNote(trimmed.Note):
		return AddressDetails{}, ErrInvalidNote
	}
	return trimmed, nil
}

// validLine reports whether text is valid UTF-8 of shortest to longest characters, none of them a control
// character.
func validLine(text string, shortest, longest int) bool {
	length := utf8.RuneCountInString(text)
	return utf8.ValidString(text) && length >= shortest && length <= longest &&
		!strings.ContainsFunc(text, unicode.IsControl)
}

func validNote(note string) bool {
	return validLine(strings.NewReplacer("\r\n", " ", "\n", " ").Replace(note), 0, maxNoteLen)
}
