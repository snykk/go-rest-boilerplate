package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/domain"
)

// Login signs in the user with the given email and password, and starts a new family of sessions for them.
// It returns domain.ErrInvalidCredentials at once, counting nothing, for an email the domain refuses and for a
// password outside 8 to 72 bytes, which no user has. For an email no user has, it returns the same error after
// comparing the password with a dummy hash, so the time it takes does not tell it from a wrong password; such
// an attempt counts against no account. A wrong password returns domain.ErrInvalidCredentials and counts as a
// failed sign-in of the user.
//
// A locked account returns domain.ErrAccountLocked before the password is compared. The lock is checked again
// under the user's row lock when the attempt is saved, before any other answer: an attempt that read the account
// before a concurrent one locked it returns domain.ErrAccountLocked too, with a wrong password or the right one,
// so once the account is locked no answer tells the right password apart. Then, under the same lock, a right
// password returns domain.ErrInvalidCredentials, counting nothing, when the hash it matched is no longer the
// user's, as after a concurrent reset or change, and domain.ErrEmailNotVerified for an unverified email.
// Otherwise it clears the count of failed sign-ins and stores the session in the same unit of work, so a reset
// or a change that commits before the sign-in is saved refuses it, and one that commits after revokes its
// session. It returns the store's, the hasher's or the signer's error when they fail.
//
// It logs security events: login_succeeded once the session is stored, login_failed for every wrong password
// and every domain.ErrInvalidCredentials, and account_locked when the failure is the one that locks the
// account, once per lock. login_failed carries the user's ID, except when the email is invalid, the password is
// outside 8 to 72 bytes or no user has the email: those are refused before a user is known.
func (u *UserUsecase) Login(ctx context.Context, email, password string) (TokenPair, error) {
	address, err := domain.NewEmail(email)
	if err != nil {
		return TokenPair{}, u.failWithoutUser(ctx)
	}
	plain, err := domain.NewPassword(password)
	if err != nil {
		return TokenPair{}, u.failWithoutUser(ctx)
	}

	user, err := u.users.ByEmail(ctx, address)
	if errors.Is(err, domain.ErrNotFound) {
		u.hasher.CompareDummy(plain.Reveal())
		return TokenPair{}, u.failWithoutUser(ctx)
	}
	if err != nil {
		return TokenPair{}, err
	}

	now := u.clock.Now()
	if user.Locked(now) {
		return TokenPair{}, domain.ErrAccountLocked
	}

	if !u.hasher.Compare(user.PasswordHash(), plain.Reveal()) {
		return TokenPair{}, u.recordFailure(ctx, user.ID(), now)
	}

	pair, err := u.startSession(ctx, user, now)
	if errors.Is(err, domain.ErrInvalidCredentials) {
		u.securityEvent(ctx, slog.LevelWarn, eventLoginFailed, user.ID())
	}
	if err != nil {
		return TokenPair{}, err
	}

	u.securityEvent(ctx, slog.LevelInfo, eventLoginSucceeded, user.ID())
	return pair, nil
}

// failWithoutUser logs a failed sign-in of no known user and returns domain.ErrInvalidCredentials.
func (u *UserUsecase) failWithoutUser(ctx context.Context) error {
	u.securityEvent(ctx, slog.LevelWarn, eventLoginFailed, "")
	return domain.ErrInvalidCredentials
}

// startSession saves the sign-in of user, whose password matched the hash user holds, and stores the first
// session of a new family, in one unit of work, and returns the session's pair. It confirms the sign-in under
// the user's row lock with confirmLogin and returns that change's errors, storing nothing.
func (u *UserUsecase) startSession(ctx context.Context, user *domain.User, now time.Time) (TokenPair, error) {
	session, refreshToken := u.newFamily(user, now)
	var pair TokenPair
	err := u.unitOfWork.Do(ctx, func(repositories Repositories) error {
		confirmed, err := repositories.Users.Update(ctx, user.ID(), confirmLogin(user.PasswordHash(), now))
		if err != nil {
			return err
		}
		pair, err = u.pairOf(confirmed, refreshToken, session.ExpiresAt)
		if err != nil {
			return err
		}
		return repositories.Sessions.Create(ctx, session)
	})
	if err != nil {
		return TokenPair{}, err
	}
	return pair, nil
}

// confirmLogin returns the change that confirms a sign-in whose password matched the hash compared. It checks
// that the account is not locked, which a concurrent attempt may have done since it was read, that the user's
// hash is still compared, which a concurrent reset or change may have replaced, and that the email is
// verified, then clears the count of failed sign-ins. It returns domain.ErrAccountLocked,
// domain.ErrInvalidCredentials, then domain.ErrEmailNotVerified, in that order, so nothing is saved.
func confirmLogin(compared string, now time.Time) func(user *domain.User) error {
	return func(user *domain.User) error {
		if user.Locked(now) {
			return domain.ErrAccountLocked
		}
		if user.PasswordHash() != compared {
			return domain.ErrInvalidCredentials
		}
		if !user.Verified() {
			return domain.ErrEmailNotVerified
		}
		user.SucceedLogin()
		return nil
	}
}
