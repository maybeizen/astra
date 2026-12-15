package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	disgoevents "github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/config"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/events"
	"github.com/maybeizen/astra/internal/framework/modules"
	"github.com/maybeizen/astra/internal/logging"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

func validTestConfig() config.Config {
	return config.Config{
		DiscordToken:         config.Secret("test-token"),
		DiscordApplicationID: snowflake.ID(12345),
		Environment:          config.EnvTest,
		LogLevel:             config.LogLevelDebug,
		LogFormat:            config.LogFormatText,
		ShutdownTimeout:      2 * time.Second,
		CommandTimeout:       2 * time.Second,
		EventTimeout:         2 * time.Second,
	}
}

type fakeClient struct {
	listeners []bot.EventListener
	openErr   error
	opened    bool
	closed    bool
	onOpen    func()
}

func (f *fakeClient) AddEventListeners(listeners ...bot.EventListener) {
	f.listeners = append(f.listeners, listeners...)
}

func (f *fakeClient) OpenGateway(_ context.Context) error {
	if f.openErr != nil {
		return f.openErr
	}
	f.opened = true
	if f.onOpen != nil {
		f.onOpen()
	}
	return nil
}

func (f *fakeClient) Close(_ context.Context) { f.closed = true }
func (f *fakeClient) ApplicationID() snowflake.ID {
	return snowflake.ID(12345)
}
func (f *fakeClient) Applications() rest.Applications { return nil }

type testModule struct {
	id          string
	deps        []string
	initErr     error
	shutdownErr error
}

func (m *testModule) ID() string                 { return m.id }
func (m *testModule) Metadata() modules.Metadata { return modules.Metadata{Name: m.id} }
func (m *testModule) Dependencies() []string     { return m.deps }
func (m *testModule) Intents() gateway.Intents   { return gateway.IntentGuilds }
func (m *testModule) Init(context.Context) error {
	return m.initErr
}
func (m *testModule) Shutdown(context.Context) error {
	return m.shutdownErr
}

type fakeSyncClient struct{}

func (fakeSyncClient) GetGlobalCommands(snowflake.ID, bool, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}
func (fakeSyncClient) SetGlobalCommands(snowflake.ID, []discord.ApplicationCommandCreate, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}
func (fakeSyncClient) GetGuildCommands(snowflake.ID, snowflake.ID, bool, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}
func (fakeSyncClient) SetGuildCommands(snowflake.ID, snowflake.ID, []discord.ApplicationCommandCreate, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}

func TestBootstrapValidationAndAccessors(t *testing.T) {
	t.Parallel()

	// Invalid config fails.
	if _, err := New(Options{}); !apperr.IsCategory(err, apperr.CategoryConfig) {
		t.Fatalf("expected config error, got %v", err)
	}

	// Registrar error fails.
	if _, err := New(Options{
		Config: validTestConfig(),
		Registrar: func(Targets) error {
			return errors.New("reg fail")
		},
	}); !apperr.IsCategory(err, apperr.CategoryRegistration) {
		t.Fatalf("expected registration error, got %v", err)
	}

	// Missing command middleware fails.
	if _, err := New(Options{
		Config: validTestConfig(),
		Registrar: func(targets Targets) error {
			return targets.Commands.Register(commands.Command{
				Category: commands.CategoryGeneral,
				Data:     discord.SlashCommandCreate{Name: "x", Description: "x"},
				Config:   commands.Config{Enabled: true, Middleware: []string{"unknown"}},
				Execute:  func(*commands.Context) error { return nil },
			})
		},
	}); !apperr.IsCategory(err, apperr.CategoryRegistration) {
		t.Fatalf("expected missing middleware error, got %v", err)
	}

	// Missing module dependency fails.
	if _, err := New(Options{
		Config: validTestConfig(),
		Registrar: func(targets Targets) error {
			return targets.Modules.Register(&testModule{id: "a", deps: []string{"missing"}})
		},
	}); !apperr.IsCategory(err, apperr.CategoryRegistration) {
		t.Fatalf("expected module dep error, got %v", err)
	}

	// Valid bootstrap with defaults.
	application, err := New(Options{Config: validTestConfig()})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if application.Commands() == nil || application.Events() == nil || application.Middleware() == nil || application.Modules() == nil || application.Router() == nil {
		t.Fatalf("expected all accessors to be non-nil")
	}

	// SyncCommands dry-run (global + guild) and apply.
	if _, _, err := application.SyncCommands(context.Background(), fakeSyncClient{}, 0, true, false); err != nil {
		t.Fatalf("SyncCommands(global dry-run) error: %v", err)
	}
	if _, _, err := application.SyncCommands(context.Background(), fakeSyncClient{}, 999, true, false); err != nil {
		t.Fatalf("SyncCommands(guild dry-run) error: %v", err)
	}
	if _, _, err := application.SyncCommands(context.Background(), fakeSyncClient{}, 999, false, true); err != nil {
		t.Fatalf("SyncCommands(guild apply) error: %v", err)
	}
}

func TestAppRunLifecycleAndFailures(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	logger := logging.New(validTestConfig(), &logBuf)

	// 1. Normal startup, interaction listener invocation, and clean signal shutdown.
	ctx, cancel := context.WithCancel(context.Background())
	fc := &fakeClient{
		onOpen: func() {
			cancel()
		},
	}
	var capturedListeners []bot.EventListener
	application, err := New(Options{
		Config: validTestConfig(),
		Logger: logger,
		Registrar: func(targets Targets) error {
			return targets.Modules.Register(&testModule{id: "core"})
		},
		ClientBuilder: func(_ config.Config, _ *slog.Logger, _ gateway.Intents, listeners ...bot.EventListener) (platformdiscord.Client, error) {
			capturedListeners = listeners
			return fc, nil
		},
	})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if err := application.RunWithSignals(ctx); err != nil {
		t.Fatalf("RunWithSignals() error: %v", err)
	}
	if !fc.opened || !fc.closed {
		t.Fatalf("expected gateway opened and closed")
	}
	// Invoke the registered interaction listener to verify wiring.
	if len(capturedListeners) != 4 {
		t.Fatalf("expected 4 listeners (3 event + 1 interaction), got %d", len(capturedListeners))
	}
	var interaction discord.ApplicationCommandInteraction
	raw := `{"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"5","username":"u"},"data":{"id":"6","name":"ping","type":1}}`
	if err := json.Unmarshal([]byte(raw), &interaction); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	capturedListeners[3].OnEvent(&disgoevents.ApplicationCommandInteractionCreate{
		GenericEvent:                  disgoevents.NewGenericEvent(&bot.Client{Rest: rest.New(nil)}, 0, 0),
		ApplicationCommandInteraction: interaction,
		Respond: func(discord.InteractionResponseType, discord.InteractionResponseData, ...rest.RequestOpt) error {
			return nil
		},
	})

	// 2. Module init failure stops startup.
	appModFail, _ := New(Options{
		Config: validTestConfig(),
		Logger: logger,
		Registrar: func(targets Targets) error {
			return targets.Modules.Register(&testModule{id: "bad", initErr: errors.New("init err")})
		},
	})
	if err := appModFail.Run(context.Background()); err == nil {
		t.Fatalf("expected module init error")
	}

	// 3. Client builder failure rolls back modules.
	appClientFail, _ := New(Options{
		Config: validTestConfig(),
		Logger: logger,
		ClientBuilder: func(config.Config, *slog.Logger, gateway.Intents, ...bot.EventListener) (platformdiscord.Client, error) {
			return nil, errors.New("client fail")
		},
	})
	if err := appClientFail.Run(context.Background()); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api error, got %v", err)
	}

	// 4. OpenGateway failure triggers clean shutdown.
	appOpenFail, _ := New(Options{
		Config: validTestConfig(),
		Logger: logger,
		ClientBuilder: func(config.Config, *slog.Logger, gateway.Intents, ...bot.EventListener) (platformdiscord.Client, error) {
			return &fakeClient{openErr: errors.New("ws fail")}, nil
		},
	})
	if err := appOpenFail.Run(context.Background()); err == nil {
		t.Fatalf("expected OpenGateway error")
	}

	// 5. Shutdown errors (module shutdown failure + wait timeout) are aggregated.
	cfgShort := validTestConfig()
	cfgShort.ShutdownTimeout = 10 * time.Millisecond
	blockEvent := make(chan struct{})
	eventStarted := make(chan struct{})
	appShutErr, _ := New(Options{
		Config: cfgShort,
		Logger: logger,
		Registrar: func(targets Targets) error {
			if err := events.Register(targets.Events, events.Handler[string]{
				Name:   "slow",
				Event:  "slow",
				Order:  1,
				Config: events.Config{Enabled: true},
				Execute: func(*events.Context[string]) error {
					close(eventStarted)
					<-blockEvent
					return nil
				},
			}); err != nil {
				return err
			}
			return targets.Modules.Register(&testModule{id: "m", shutdownErr: errors.New("shut fail")})
		},
		ClientBuilder: func(config.Config, *slog.Logger, gateway.Intents, ...bot.EventListener) (platformdiscord.Client, error) {
			return &fakeClient{}, nil
		},
	})
	_ = events.DispatchAsync(context.Background(), appShutErr.Events(), "slow", "x")
	<-eventStarted
	ctxDone, cancelDone := context.WithCancel(context.Background())
	cancelDone()
	if err := appShutErr.Run(ctxDone); err == nil {
		t.Fatalf("expected shutdown error")
	}
	close(blockEvent)
	_ = appShutErr.Events().Wait(context.Background())
}
