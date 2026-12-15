package interactions

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/middleware"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

type spyTransport struct {
	createErr error
	deferErr  error
	created   []discord.MessageCreate
	deferred  int
	updated   []discord.MessageUpdate
	followups []discord.MessageCreate
}

func (s *spyTransport) CreateMessage(_ context.Context, msg discord.MessageCreate) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.created = append(s.created, msg)
	return nil
}

func (s *spyTransport) DeferCreateMessage(_ context.Context, _ bool) error {
	if s.deferErr != nil {
		return s.deferErr
	}
	s.deferred++
	return nil
}

func (s *spyTransport) UpdateOriginal(_ context.Context, msg discord.MessageUpdate) (*discord.Message, error) {
	s.updated = append(s.updated, msg)
	return &discord.Message{}, nil
}

func (s *spyTransport) CreateFollowup(_ context.Context, msg discord.MessageCreate) (*discord.Message, error) {
	s.followups = append(s.followups, msg)
	return &discord.Message{}, nil
}

func makeSlashInteraction(t *testing.T, rawJSON string) discord.ApplicationCommandInteraction {
	t.Helper()
	var interaction discord.ApplicationCommandInteraction
	if err := json.Unmarshal([]byte(rawJSON), &interaction); err != nil {
		t.Fatalf("unmarshal interaction: %v", err)
	}
	return interaction
}

func TestRouterSuccessSubcommandsAndHooks(t *testing.T) {
	t.Parallel()

	cmdReg := commands.NewRegistry()
	mwReg := middleware.NewRegistry()

	var capturedPath string
	if err := cmdReg.Register(commands.Command{
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "warning", Description: "Warnings"},
		Config:   commands.Config{Enabled: true, Timeout: 2 * time.Second},
		Execute: func(ctx *commands.Context) error {
			capturedPath = ctx.Path
			return ctx.Responder.Reply(ctx.Context, "ok", true)
		},
	}); err != nil {
		t.Fatalf("register: %v", err)
	}

	var recorded ExecutionRecord
	router := NewRouter(cmdReg, mwReg, nil, 0, func(_ context.Context, rec ExecutionRecord) {
		recorded = rec
	})

	// Subcommand group + subcommand path extraction.
	interaction := makeSlashInteraction(t, `{
		"id":"1","application_id":"2","guild_id":"3","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,
		"member":{"user":{"id":"5","username":"u"}},
		"data":{"id":"6","name":"warning","type":1,"options":[{"name":"mod","type":2,"options":[{"name":"add","type":1}]}]}
	}`)
	tr := &spyTransport{}
	router.HandleInteraction(context.Background(), interaction, platformdiscord.NewResponseManager(tr))

	if capturedPath != "warning mod add" || recorded.Path != "warning mod add" || recorded.Err != nil {
		t.Fatalf("unexpected path/record: path=%q rec=%+v", capturedPath, recorded)
	}
	if len(tr.created) != 1 || tr.created[0].Content != "ok" {
		t.Fatalf("expected reply ok, got %+v", tr.created)
	}

	// Subcommand only path + non-slash user command path.
	subOnly := makeSlashInteraction(t, `{
		"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,
		"user":{"id":"5","username":"u"},
		"data":{"id":"6","name":"warning","type":1,"options":[{"name":"list","type":1}]}
	}`)
	_, _, p1 := extractCommandPath(subOnly.Data)
	if p1 != "warning list" {
		t.Fatalf("path = %q, want 'warning list'", p1)
	}

	userCmd := makeSlashInteraction(t, `{
		"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,
		"user":{"id":"5","username":"u"},
		"data":{"id":"6","name":"inspect","type":2}
	}`)
	_, _, p2 := extractCommandPath(userCmd.Data)
	if p2 != "inspect" {
		t.Fatalf("path = %q, want 'inspect'", p2)
	}
}

func TestRouterUnregisteredPanicAutoDeferMiddlewareAndConcurrency(t *testing.T) {
	t.Parallel()

	cmdReg := commands.NewRegistry()
	mwReg := middleware.NewRegistry()

	_ = mwReg.Register(middleware.Registration{
		ID:    "deny",
		Scope: middleware.ScopeCommand,
		Handler: middleware.Func{
			MiddlewareName: "deny",
			Fn: func(*commands.Context) error {
				return apperr.NewUser(apperr.CategoryPermission, "nope")
			},
		},
	})

	block := make(chan struct{})
	started := make(chan struct{})
	_ = cmdReg.Register(commands.Command{
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "slow", Description: "Slow"},
		Config:   commands.Config{Enabled: true, MaxConcurrency: 1},
		Execute: func(ctx *commands.Context) error {
			close(started)
			<-block
			return ctx.Responder.Reply(ctx.Context, "done", false)
		},
	})
	_ = cmdReg.Register(commands.Command{
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "panic", Description: "Panic"},
		Config:   commands.Config{Enabled: true, AutoDefer: true, Ephemeral: true},
		Execute: func(*commands.Context) error {
			panic("boom")
		},
	})
	_ = cmdReg.Register(commands.Command{
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "denied", Description: "Denied"},
		Config:   commands.Config{Enabled: true, AutoDefer: true, Middleware: []string{"deny"}},
		Execute:  func(*commands.Context) error { return nil },
	})
	_ = cmdReg.Register(commands.Command{
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "brokenmw", Description: "Broken MW"},
		Config:   commands.Config{Enabled: true, Middleware: []string{"missing-mw"}},
		Execute:  func(*commands.Context) error { return nil },
	})

	router := NewRouter(cmdReg, mwReg, nil, 5*time.Second)

	// 1. Unregistered command + failing reply transport logs safely.
	unknown := makeSlashInteraction(t, `{"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"5","username":"u"},"data":{"id":"6","name":"missing","type":1}}`)
	trErr := &spyTransport{createErr: errors.New("discord down")}
	router.HandleInteraction(context.Background(), unknown, platformdiscord.NewResponseManager(trErr))

	// 2. Panic recovery after AutoDefer sends safe default message via EditReply.
	panicInt := makeSlashInteraction(t, `{"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"5","username":"u"},"data":{"id":"6","name":"panic","type":1}}`)
	trPanic := &spyTransport{}
	router.HandleInteraction(context.Background(), panicInt, platformdiscord.NewResponseManager(trPanic))
	if trPanic.deferred != 1 || len(trPanic.updated) != 1 || *trPanic.updated[0].Content != apperr.DefaultUserMessage {
		t.Fatalf("unexpected panic response: deferred=%d updated=%+v", trPanic.deferred, trPanic.updated)
	}

	// 3. AutoDefer failure stops execution cleanly.
	trDeferFail := &spyTransport{deferErr: errors.New("defer failed")}
	router.HandleInteraction(context.Background(), panicInt, platformdiscord.NewResponseManager(trDeferFail))

	// 4. Middleware rejection after AutoDefer edits deferred response with user message.
	deniedInt := makeSlashInteraction(t, `{"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"5","username":"u"},"data":{"id":"6","name":"denied","type":1}}`)
	trDenied := &spyTransport{}
	router.HandleInteraction(context.Background(), deniedInt, platformdiscord.NewResponseManager(trDenied))
	if len(trDenied.updated) != 1 || *trDenied.updated[0].Content != "nope" {
		t.Fatalf("expected middleware rejection edited onto deferred reply, got %+v", trDenied.updated)
	}

	// 5. Missing middleware pipeline build error.
	brokenInt := makeSlashInteraction(t, `{"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"5","username":"u"},"data":{"id":"6","name":"brokenmw","type":1}}`)
	trBroken := &spyTransport{}
	router.HandleInteraction(context.Background(), brokenInt, platformdiscord.NewResponseManager(trBroken))
	if len(trBroken.created) != 1 {
		t.Fatalf("expected error reply for broken middleware pipeline")
	}

	// 6. MaxConcurrency=1 rejects second concurrent invocation.
	slowInt := makeSlashInteraction(t, `{"id":"1","application_id":"2","channel":{"id":"4","type":0},"type":2,"token":"t","version":1,"user":{"id":"5","username":"u"},"data":{"id":"6","name":"slow","type":1}}`)
	trSlow1 := &spyTransport{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		router.HandleInteraction(context.Background(), slowInt, platformdiscord.NewResponseManager(trSlow1))
	}()
	<-started
	trSlow2 := &spyTransport{}
	router.HandleInteraction(context.Background(), slowInt, platformdiscord.NewResponseManager(trSlow2))
	if len(trSlow2.created) != 1 || trSlow2.created[0].Content != "This command is currently busy. Please try again shortly." {
		t.Fatalf("expected busy rejection, got %+v", trSlow2.created)
	}
	close(block)
	<-done

	// 7. HandleDisgoEvent adapter coverage.
	client := &bot.Client{Rest: rest.New(nil)}
	disgoEv := &events.ApplicationCommandInteractionCreate{
		GenericEvent:                  events.NewGenericEvent(client, 0, 0),
		ApplicationCommandInteraction: unknown,
		Respond: func(discord.InteractionResponseType, discord.InteractionResponseData, ...rest.RequestOpt) error {
			return nil
		},
	}
	router.HandleDisgoEvent(context.Background(), disgoEv)
}
