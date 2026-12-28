package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

const addressColumns = "id, user_id, recipient, phone, street, city, postal_code, note, created_at, updated_at"

type addressRow struct {
	ID         string    `db:"id"`
	UserID     string    `db:"user_id"`
	Recipient  string    `db:"recipient"`
	Phone      string    `db:"phone"`
	Street     string    `db:"street"`
	City       string    `db:"city"`
	PostalCode string    `db:"postal_code"`
	Note       string    `db:"note"`
	CreatedAt  time.Time `db:"created_at"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func (r addressRow) toDomain() *domain.Address {
	return domain.RestoreAddress(domain.AddressStored{
		ID:     r.ID,
		UserID: r.UserID,
		Details: domain.AddressDetails{
			Recipient:  r.Recipient,
			Phone:      r.Phone,
			Street:     r.Street,
			City:       r.City,
			PostalCode: r.PostalCode,
			Note:       r.Note,
		},
		CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(),
	})
}
