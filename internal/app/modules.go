package app

import (
	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/article"
	"github.com/snykk/go-rest-boilerplate/internal/platform/events"
)

// modules holds every feature module of the application.
type modules struct {
	article *article.Module
	account *account.Module
}

// newModules builds every module on the shared resources, one event bus and its own settings. A module that
// needs another one receives that module's API here, and a module that reacts to another's events subscribes
// here, so the dependencies between modules are all visible in one place. It returns an error when a module
// cannot be built.
func newModules(config Config, deps Deps) (modules, error) {
	bus := events.NewBus(deps.Log, deps.Telemetry.TracerProvider)
	accounts, err := NewAccount(config, deps)
	if err != nil {
		return modules{}, err
	}
	articles := article.New(article.Deps{
		Pool:   deps.Pool,
		Log:    deps.Log,
		Events: bus,
		Config: config.Article,
	})

	return modules{
		article: articles,
		account: accounts,
	}, nil
}

// NewAccount builds the account module as NewHandler builds the one it serves: on deps' pool, logger and mail
// queue, with config's service name and account settings. It returns the error of account.New, such as for
// JWT settings or a bcrypt cost the module refuses.
func NewAccount(config Config, deps Deps) (*account.Module, error) {
	return account.New(account.Deps{
		Pool:    deps.Pool,
		Log:     deps.Log,
		Mail:    deps.Mail,
		Service: config.Platform.Service,
		Config:  config.Account,
	})
}
