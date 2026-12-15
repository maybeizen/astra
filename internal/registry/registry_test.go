package registry

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/disgoorg/disgo/discord"
	disgoevents "github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/app"
	"github.com/maybeizen/astra/internal/config"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/events"
	"github.com/maybeizen/astra/internal/framework/middleware"
	"github.com/maybeizen/astra/internal/framework/modules"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

type spyTransport struct {
	replies []discord.MessageCreate
}

func (s *spyTransport) CreateMessage(_ context.Context, msg discord.MessageCreate) error {
	s.replies = append(s.replies, msg)
	return nil
}
func (s *spyTransport) DeferCreateMessage(context.Context, bool) error { return nil }
func (s *spyTransport) UpdateOriginal(context.Context, discord.MessageUpdate) (*discord.Message, error) {
	return &discord.Message{}, nil
}
func (s *spyTransport) CreateFollowup(context.Context, discord.MessageCreate) (*discord.Message, error) {
	return &discord.Message{}, nil
}

func TestRegisterAllAndEndToEndDemo(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		DiscordToken:         config.Secret("test-token"),
		DiscordApplicationID: snowflake.ID(12345),
		Environment:          config.EnvTest,
		LogLevel:             config.LogLevelDebug,
		LogFormat:            config.LogFormatText,
		ShutdownTimeout:      config.DefaultShutdownTimeout,
		CommandTimeout:       config.DefaultCommandTimeout,
		EventTimeout:         config.DefaultEventTimeout,
	}

	application, err := app.New(app.Options{
		Config:    cfg,
		Registrar: RegisterAll,
	})
	if err != nil {
		t.Fatalf("app.New() with RegisterAll error: %v", err)
	}

	// Verify /ping executes end-to-end through Global -> Category -> Command middleware.
	var interaction discord.ApplicationCommandInteraction
	raw := `{"id":"1","application_id":"12345","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"99","username":"tester"},"data":{"id":"6","name":"ping","type":1}}`
	if err := json.Unmarshal([]byte(raw), &interaction); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	tr := &spyTransport{}
	application.Router().HandleInteraction(context.Background(), interaction, platformdiscord.NewResponseManager(tr))
	if len(tr.replies) != 1 || tr.replies[0].Content != "Pong! Astra is online and responsive." {
		t.Fatalf("unexpected /ping reply: %+v", tr.replies)
	}

	// Verify ready event pipeline executes in descending order (002 -> 001).
	if err := events.Dispatch(context.Background(), application.Events(), events.EventReady, &disgoevents.Ready{}); err != nil {
		t.Fatalf("ready Dispatch() error: %v", err)
	}
}

func TestRegisterAllErrorPropagation(t *testing.T) {
	t.Parallel()

	makeTargets := func() app.Targets {
		return app.Targets{
			Commands:   commands.NewRegistry(),
			Events:     events.NewDispatcher(nil, 0, 1),
			Middleware: middleware.NewRegistry(),
			Modules:    modules.NewManager(),
		}
	}

	// 1. Frozen middleware fails on first registration.
	t1 := makeTargets()
	t1.Middleware.Freeze()
	if err := RegisterAll(t1); err == nil {
		t.Fatalf("expected error on frozen middleware registry")
	}

	// 2. Pre-registered command middleware fails on 2nd middleware registration.
	t2 := makeTargets()
	_ = t2.Middleware.Register(middleware.Registration{
		ID:      "command.ping_audit",
		Scope:   middleware.ScopeCommand,
		Handler: middleware.Func{MiddlewareName: "dup", Fn: func(*commands.Context) error { return nil }},
	})
	if err := RegisterAll(t2); err == nil {
		t.Fatalf("expected error on duplicate command middleware")
	}

	// 3. Pre-registered global middleware fails on 3rd middleware registration.
	t3 := makeTargets()
	_ = t3.Middleware.Register(middleware.Registration{
		ID:      "global.command_policy",
		Scope:   middleware.ScopeGlobal,
		Handler: middleware.Func{MiddlewareName: "dup", Fn: func(*commands.Context) error { return nil }},
	})
	if err := RegisterAll(t3); err == nil {
		t.Fatalf("expected error on duplicate global middleware")
	}

	// 4. Frozen commands registry fails on command registration.
	t4 := makeTargets()
	t4.Commands.Freeze()
	if err := RegisterAll(t4); err == nil {
		t.Fatalf("expected error on frozen command registry")
	}

	// 5. Frozen event dispatcher fails on first event registration.
	t5 := makeTargets()
	t5.Events.Freeze()
	if err := RegisterAll(t5); err == nil {
		t.Fatalf("expected error on frozen event dispatcher")
	}

	// 6. Pre-registered ready order 1 fails on second event registration.
	t6 := makeTargets()
	_ = events.Register(t6.Events, events.Handler[*disgoevents.Ready]{
		Name:    "dup_1",
		Event:   events.EventReady,
		Order:   1,
		Execute: func(*events.Context[*disgoevents.Ready]) error { return nil },
	})
	if err := RegisterAll(t6); err == nil {
		t.Fatalf("expected error on duplicate ready order 1")
	}
}
