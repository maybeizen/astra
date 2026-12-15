package discord

import (
	"context"
	"errors"
	"testing"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/config"
)

type fakeBotHandle struct {
	id           snowflake.ID
	listeners    []bot.EventListener
	openErr      error
	opened       bool
	closed       bool
	restInstance rest.Rest
}

func (f *fakeBotHandle) AddEventListeners(listeners ...bot.EventListener) {
	f.listeners = append(f.listeners, listeners...)
}

func (f *fakeBotHandle) OpenGateway(_ context.Context) error {
	if f.openErr != nil {
		return f.openErr
	}
	f.opened = true
	return nil
}

func (f *fakeBotHandle) Close(_ context.Context) {
	f.closed = true
}

func (f *fakeBotHandle) ID() snowflake.ID {
	return f.id
}

func (f *fakeBotHandle) Rest() rest.Rest {
	return f.restInstance
}

func TestNewClientWithFactoryAndGatewayLifecycle(t *testing.T) {
	t.Parallel()

	// Empty token rejected before factory call.
	_, err := NewClient(config.Config{}, nil, gateway.IntentsNone)
	if !apperr.IsCategory(err, apperr.CategoryConfig) {
		t.Fatalf("expected config error for empty token, got %v", err)
	}

	// Factory error wrapped as ExternalAPI.
	_, err = newClientWithFactory(
		func(string, ...bot.ConfigOpt) (botHandle, error) {
			return nil, errors.New("boom")
		},
		config.Config{DiscordToken: config.Secret("tok")},
		nil,
		gateway.IntentGuilds,
	)
	if !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api error, got %v", err)
	}

	// Success with fallback app ID from handle and listener registration.
	handle := &fakeBotHandle{id: snowflake.ID(777)}
	listener := bot.NewListenerFunc(func(_ bot.Event) {})
	client, err := newClientWithFactory(
		func(string, ...bot.ConfigOpt) (botHandle, error) {
			return handle, nil
		},
		config.Config{DiscordToken: config.Secret("tok")},
		nil,
		gateway.IntentGuilds,
		listener,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.ApplicationID() != snowflake.ID(777) {
		t.Fatalf("ApplicationID() = %v, want 777", client.ApplicationID())
	}
	client.AddEventListeners(listener)
	if len(handle.listeners) != 1 {
		t.Fatalf("expected 1 listener added, got %d", len(handle.listeners))
	}
	_ = client.Applications()

	if err := client.OpenGateway(context.Background()); err != nil {
		t.Fatalf("OpenGateway() error: %v", err)
	}
	if !handle.opened {
		t.Fatalf("expected handle.opened == true")
	}

	client.Close(context.Background())
	if !handle.closed {
		t.Fatalf("expected handle.closed == true")
	}

	// OpenGateway failure propagation.
	handle.openErr = errors.New("gateway down")
	if err := client.OpenGateway(context.Background()); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api error on OpenGateway failure, got %v", err)
	}
}

func TestDefaultDisgoNew(t *testing.T) {
	t.Parallel()

	// Empty token fails locally inside disgo.New without network calls.
	if _, err := defaultDisgoNew(""); err == nil {
		t.Fatalf("expected error from defaultDisgoNew with empty token")
	}

	// Validly shaped token without gateway creation constructs a client locally with zero network I/O.
	handle, err := defaultDisgoNew("MTIzNDU2Nzg5MDEyMzQ1Njc4.fake.signature")
	if err != nil {
		t.Fatalf("defaultDisgoNew() unexpected error: %v", err)
	}
	if handle.Rest() == nil {
		t.Fatalf("expected non-nil Rest client")
	}
}
