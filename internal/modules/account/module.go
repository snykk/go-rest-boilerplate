// Package account is the account module: users who register with an e-mail address and a password, verify
// the address with a mailed code, sign in for a short-lived access token and a rotating refresh token, and
// reset or change their password, and the shipping addresses each user keeps. Its layers are wired together here;
// the rest of the application sees only Module.
package account

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/gateway/mail"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth/jwt"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/password"
	"github.com/snykk/go-rest-boilerplate/internal/platform/random"
)

// Deps are what the account module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Log receives the module's security events and the errors of its requests.
	Log *slog.Logger
	// Mail is the queue the module's messages, verification codes and password reset tokens, are sent through.
	Mail mailer.Enqueuer
	// Service is the name of the service, shown in the messages the module sends.
	Service string
	Config  Config
}

// Module serves the account endpoints and the API other modules call, and provisions the accounts of the
// development seed data.
type Module struct {
	useCases *usecase.UserUsecase
	rest     *rest.Handler
	api      *API
	verifier *jwt.Verifier
}

// New builds the account module over deps. It returns an error when the password hasher, the access tokens'
// issuer and verifier or the messages cannot be prepared: a bcrypt cost out of range, JWT settings that
// jwt.NewIssuer or jwt.NewVerifier refuses, or a template that does not parse.
func New(deps Deps) (*Module, error) {
	hasher, err := password.NewBcrypt(deps.Config.BcryptCost)
	if err != nil {
		return nil, err
	}
	issuer, err := jwt.NewIssuer(deps.Config.JWT(), clock.Real{}.Now)
	if err != nil {
		return nil, err
	}
	verifier, err := jwt.NewVerifier(deps.Config.JWT())
	if err != nil {
		return nil, err
	}
	messages, err := mail.NewMail(deps.Mail, deps.Log, mail.Settings{
		Service:  deps.Service,
		CodeTTL:  deps.Config.CodeTTL,
		ResetTTL: deps.Config.ResetTTL,
	})
	if err != nil {
		return nil, err
	}

	useCases := usecase.NewUserUsecase(usecase.UserDeps{
		Users:         postgres.NewUserRepo(deps.Pool),
		Verifications: postgres.NewVerificationRepo(deps.Pool),
		Resets:        postgres.NewResetRepo(deps.Pool),
		Sessions:      postgres.NewSessionRepo(deps.Pool),
		UnitOfWork:    postgres.NewUnitOfWork(deps.Pool),
		Hasher:        hasher,
		Tokens:        issuer,
		Random:        random.Generator{},
		Mail:          messages,
		Clock:         clock.Real{},
		IDs:           id.Generator{},
		Settings: usecase.Settings{
			AccessTTL:      deps.Config.AccessTTL,
			RefreshTTL:     deps.Config.RefreshTTL,
			CodeTTL:        deps.Config.CodeTTL,
			ResetTTL:       deps.Config.ResetTTL,
			ReuseGrace:     deps.Config.RefreshReuseGrace,
			Lockout:        deps.Config.Lockout,
			CodeAttempts:   deps.Config.CodeAttempts,
			LoginAttempts:  deps.Config.LoginAttempts,
			ResendCooldown: deps.Config.ResendCooldown,
		},
		Log: deps.Log,
	})
	addresses := usecase.NewAddressUsecase(usecase.AddressDeps{
		Addresses: postgres.NewAddressRepo(deps.Pool),
		Clock:     clock.Real{},
		IDs:       id.Generator{},
	})
	return &Module{
		useCases: useCases,
		rest:     rest.NewHandler(useCases, addresses, deps.Log),
		api:      NewAPI(useCases, addresses),
		verifier: verifier,
	}, nil
}

// API returns what other modules may call on the account module.
func (m *Module) API() *API {
	return m.api
}

// Authenticator returns the auth.Authenticator that accepts the access tokens the module issues, signed with
// the module's JWT settings and unexpired, and gives their user's ID and roles as the principal. It is safe for
// concurrent use.
func (m *Module) Authenticator() auth.Authenticator {
	return m.verifier
}

// RedactKeys returns the keys of the module's request bodies whose values are secrets though no secret
// word of logger.SecretKey names them: the verification code. A request log redacts them as it redacts the
// keys of LOG_REDACT_KEYS. It returns a new slice on each call.
func (m *Module) RedactKeys() []string {
	return []string{"code"}
}

// RegisterRoutes adds the account endpoints relative to the groups' prefixes: registration, verification,
// sign-in, refresh, sign-out and password resets to public, and the password change, GET /users/me and the
// addresses under /account/addresses to signedIn, which must authenticate its requests with the access tokens the
// module issues.
func (m *Module) RegisterRoutes(public, signedIn *httpserver.Router) {
	m.rest.Routes(public, signedIn)
}

// Provision stores a new user with the given roles whose email is already verified. No endpoint grants a role:
// the development seed data creates its staff account with Provision, and in production an operator grants the
// staff role to a registered user with SQL. Its errors are those of usecase.UserUsecase.Provision,
// domain.ErrEmailTaken among them.
func (m *Module) Provision(ctx context.Context, input usecase.ProvisionInput) (usecase.UserView, error) {
	return m.useCases.Provision(ctx, input)
}
