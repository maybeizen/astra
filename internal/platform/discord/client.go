// Package discord wraps Disgo's bot client, gateway lifecycle, REST command operations,
// and centralized interaction response state management.
package discord

import (
	"context"
	"log/slog"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	disgodiscord "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/config"
)

// Client is the minimal Discord platform interface required by Astra's application lifecycle.
type Client interface {
	AddEventListeners(listeners ...bot.EventListener)
	OpenGateway(ctx context.Context) error
	Close(ctx context.Context)
	ApplicationID() snowflake.ID
	Applications() rest.Applications
}

// CommandSyncClient defines the subset of Discord REST operations required to synchronize
// application commands with Discord.
type CommandSyncClient interface {
	GetGlobalCommands(applicationID snowflake.ID, withLocalizations bool, opts ...rest.RequestOpt) ([]disgodiscord.ApplicationCommand, error)
	SetGlobalCommands(applicationID snowflake.ID, commands []disgodiscord.ApplicationCommandCreate, opts ...rest.RequestOpt) ([]disgodiscord.ApplicationCommand, error)
	GetGuildCommands(applicationID snowflake.ID, guildID snowflake.ID, withLocalizations bool, opts ...rest.RequestOpt) ([]disgodiscord.ApplicationCommand, error)
	SetGuildCommands(applicationID snowflake.ID, guildID snowflake.ID, commands []disgodiscord.ApplicationCommandCreate, opts ...rest.RequestOpt) ([]disgodiscord.ApplicationCommand, error)
}

// ClientBuilder constructs a Client from validated application configuration, logger, and intents.
type ClientBuilder func(cfg config.Config, logger *slog.Logger, intents gateway.Intents, listeners ...bot.EventListener) (Client, error)

// botHandle abstracts the methods on *bot.Client used by DisgoClient so lifecycle wiring is
// fully testable without opening live Discord connections.
type botHandle interface {
	AddEventListeners(listeners ...bot.EventListener)
	OpenGateway(ctx context.Context) error
	Close(ctx context.Context)
	ID() snowflake.ID
	Rest() rest.Rest
}

type disgoNewFunc func(token string, opts ...bot.ConfigOpt) (botHandle, error)

// DisgoClient adapts Disgo's *bot.Client to Astra's Client interface.
type DisgoClient struct {
	handle botHandle
	appID  snowflake.ID
	logger *slog.Logger
}

// NewClient constructs a DisgoClient using disgo.New with minimal required intents and structured logging.
func NewClient(cfg config.Config, logger *slog.Logger, intents gateway.Intents, listeners ...bot.EventListener) (Client, error) {
	return newClientWithFactory(defaultDisgoNew, cfg, logger, intents, listeners...)
}

type disgoBotAdapter struct {
	*bot.Client
}

func (a disgoBotAdapter) Rest() rest.Rest {
	return a.Client.Rest
}

func defaultDisgoNew(token string, opts ...bot.ConfigOpt) (botHandle, error) {
	client, err := disgo.New(token, opts...)
	if err != nil {
		return nil, err
	}
	return disgoBotAdapter{Client: client}, nil
}

func newClientWithFactory(factory disgoNewFunc, cfg config.Config, logger *slog.Logger, intents gateway.Intents, listeners ...bot.EventListener) (*DisgoClient, error) {
	if cfg.DiscordToken.IsEmpty() {
		return nil, apperr.New(apperr.CategoryConfig, "discord token is required to create client")
	}
	if logger == nil {
		logger = slog.Default()
	}

	opts := []bot.ConfigOpt{
		bot.WithLogger(logger),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(intents),
		),
	}
	if len(listeners) > 0 {
		opts = append(opts, bot.WithEventListeners(listeners...))
	}

	handle, err := factory(cfg.DiscordToken.Value(), opts...)
	if err != nil {
		return nil, apperr.Wrap(apperr.CategoryExternalAPI, "create disgo client", err)
	}

	appID := cfg.DiscordApplicationID
	if appID == 0 {
		appID = handle.ID()
	}

	return &DisgoClient{
		handle: handle,
		appID:  appID,
		logger: logger,
	}, nil
}

// AddEventListeners registers Disgo event listeners on the underlying client.
func (c *DisgoClient) AddEventListeners(listeners ...bot.EventListener) {
	c.handle.AddEventListeners(listeners...)
}

// ApplicationID returns the configured Discord application snowflake ID.
func (c *DisgoClient) ApplicationID() snowflake.ID {
	return c.appID
}

// Applications returns the Disgo REST Applications client.
func (c *DisgoClient) Applications() rest.Applications {
	return c.handle.Rest()
}
