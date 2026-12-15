package app

import (
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/events"
	"github.com/maybeizen/astra/internal/framework/interactions"
	"github.com/maybeizen/astra/internal/framework/middleware"
	"github.com/maybeizen/astra/internal/framework/modules"
	"github.com/maybeizen/astra/internal/logging"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

// New bootstraps Astra's registries, validates cross-registry references, freezes registries,
// and wires the command router without establishing a live Discord connection.
func New(opts Options) (*App, error) {
	if err := opts.Config.Validate(); err != nil {
		return nil, err
	}

	logger := opts.Logger
	if logger == nil {
		logger = logging.New(opts.Config, nil)
	}

	clientBuilder := opts.ClientBuilder
	if clientBuilder == nil {
		clientBuilder = platformdiscord.NewClient
	}

	cmdReg := commands.NewRegistry()
	evDisp := events.NewDispatcher(logger, opts.Config.EventTimeout, 32)
	mwReg := middleware.NewRegistry()
	modMgr := modules.NewManager()

	if opts.Registrar != nil {
		err := opts.Registrar(Targets{
			Commands:   cmdReg,
			Events:     evDisp,
			Middleware: mwReg,
			Modules:    modMgr,
		})
		if err != nil {
			return nil, apperr.Wrap(apperr.CategoryRegistration, "register application components", err)
		}
	}

	if err := cmdReg.ValidateMiddleware(mwReg.HasCommandMiddleware); err != nil {
		return nil, err
	}
	if _, err := modMgr.ResolveOrder(); err != nil {
		return nil, err
	}

	cmdReg.Freeze()
	evDisp.Freeze()
	mwReg.Freeze()

	router := interactions.NewRouter(cmdReg, mwReg, logger, opts.Config.CommandTimeout, opts.Hooks...)

	return &App{
		cfg:           opts.Config,
		logger:        logging.WithComponent(logger, "app"),
		commands:      cmdReg,
		events:        evDisp,
		middleware:    mwReg,
		modules:       modMgr,
		router:        router,
		clientBuilder: clientBuilder,
		baseIntents:   opts.BaseIntents,
	}, nil
}

// RequiredIntents computes the minimal Discord gateway intents required by base configuration,
// enabled event handlers, and registered modules.
func (a *App) RequiredIntents() gateway.Intents {
	return a.baseIntents | a.events.RequiredIntents() | a.modules.RequiredIntents()
}

func snowflakeFromUint64(id uint64) snowflake.ID {
	return snowflake.ID(id)
}
