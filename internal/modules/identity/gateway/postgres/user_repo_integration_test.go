//go:build integration

package postgres_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// UserRepo returns an error that carries the frames of the gateway code that met it, for a store that fails and
// for a stored email the domain refuses. The refused email is a fault of the store that names the user, never
// domain.ErrInvalidEmail, which the transport answers as a refused value of the request.
func TestUserRepoFrames(t *testing.T) {
	tCases := []struct {
		name string
		// read breaks the store in pool, or stores a row it refuses, reads a user, and returns the text the
		// error must have, "" when none is checked, and the error.
		read      func(t *testing.T, pool *pgxpool.Pool) (wantText string, err error)
		wantFrame string // the prefix of the error's first frame
	}{
		{
			name: "a store that fails gives an error whose frames start in the repository",
			read: func(t *testing.T, pool *pgxpool.Pool) (string, error) {
				if _, err := pool.Exec(t.Context(), "DROP TABLE users CASCADE"); err != nil {
					t.Fatalf("drop the users table = %v", err)
				}

				address, err := domain.NewEmail("ada@example.com")
				if err != nil {
					t.Fatalf("NewEmail = %v", err)
				}
				_, err = postgres.NewUserRepo(pool).ByEmail(t.Context(), address)
				return "", err
			},
			wantFrame: "internal/modules/identity/gateway/postgres/user_repo.go:",
		},
		{
			name: "a stored email the domain refuses gives a store error with frames, not domain.ErrInvalidEmail",
			read: func(t *testing.T, pool *pgxpool.Pool) (string, error) {
				userID := insertUserRow(t, pool, "not an email")

				_, err := postgres.NewUserRepo(pool).ByID(t.Context(), userID)
				return "read user: the stored email of user " + userID + " is not a valid address", err
			},
			wantFrame: "internal/modules/identity/gateway/postgres/user_row.go:",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := newPool(t)

			wantText, err := tc.read(t, pool)

			if err == nil {
				t.Fatalf("read = nil, want an error")
			}
			if wantText != "" && err.Error() != wantText {
				t.Errorf("read = %q, want %q", err, wantText)
			}
			if errors.Is(err, domain.ErrInvalidEmail) {
				t.Errorf("errors.Is(%v, domain.ErrInvalidEmail) = true, want false", err)
			}
			frames := errstack.Frames(err)
			if len(frames) == 0 || !strings.HasPrefix(frames[0], tc.wantFrame) {
				t.Errorf("errstack.Frames(%v) = %q, want it to start with %s", err, frames, tc.wantFrame)
			}
		})
	}
}
