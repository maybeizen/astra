package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/app"
	"github.com/maybeizen/astra/internal/config"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

type fakeRestApps struct {
	rest.Applications
}

func (fakeRestApps) GetGlobalCommands(snowflake.ID, bool, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}
func (fakeRestApps) SetGlobalCommands(snowflake.ID, []discord.ApplicationCommandCreate, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}
func (fakeRestApps) GetGuildCommands(snowflake.ID, snowflake.ID, bool, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}
func (fakeRestApps) SetGuildCommands(snowflake.ID, snowflake.ID, []discord.ApplicationCommandCreate, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return nil, nil
}

type fakeClient struct{}

func (fakeClient) AddEventListeners(...bot.EventListener) {}
func (fakeClient) OpenGateway(context.Context) error      { return nil }
func (fakeClient) Close(context.Context)                  {}
func (fakeClient) ApplicationID() snowflake.ID            { return snowflake.ID(12345) }
func (fakeClient) Applications() rest.Applications        { return fakeRestApps{} }

func validCfg() config.Config {
	return config.Config{
		DiscordToken:         config.Secret("test-tok"),
		DiscordApplicationID: snowflake.ID(12345),
		Environment:          config.EnvTest,
		LogLevel:             config.LogLevelInfo,
		LogFormat:            config.LogFormatText,
		ShutdownTimeout:      config.DefaultShutdownTimeout,
		CommandTimeout:       config.DefaultCommandTimeout,
		EventTimeout:         config.DefaultEventTimeout,
	}
}

func TestMainAndRunModes(t *testing.T) {
	origExit := osExit
	origLoad := loadConfig
	origBuilder := clientBuilder
	origRunBot := runBotApp
	origArgs := os.Args
	defer func() {
		osExit = origExit
		loadConfig = origLoad
		clientBuilder = origBuilder
		runBotApp = origRunBot
		os.Args = origArgs
	}()

	var out, errBuf bytes.Buffer

	// Default loadConfig call (fails without env, exercises closure).
	_, _ = origLoad()

	// Invalid flag.
	if code := run(context.Background(), []string{"--unknown"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for unknown flag, got %d", code)
	}

	// Config load error.
	loadConfig = func() (config.Config, error) { return config.Config{}, errors.New("no token") }
	if code := run(context.Background(), nil, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for config error, got %d", code)
	}

	// Bootstrap error (invalid config returned by loader).
	loadConfig = func() (config.Config, error) { return config.Config{}, nil }
	if code := run(context.Background(), nil, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for bootstrap error, got %d", code)
	}

	// Normal run success + runtime error.
	loadConfig = func() (config.Config, error) { return validCfg(), nil }
	clientBuilder = func(config.Config, *slog.Logger, gateway.Intents, ...bot.EventListener) (platformdiscord.Client, error) {
		return fakeClient{}, nil
	}

	// Exercise default runBotApp with already-canceled context.
	ctxDone, cancel := context.WithCancel(context.Background())
	cancel()
	if code := run(ctxDone, nil, &out, &errBuf); code != 0 {
		t.Fatalf("expected exit 0 on canceled run, got %d (%s)", code, errBuf.String())
	}

	runBotApp = func(context.Context, *app.App) error { return errors.New("boom") }
	if code := run(context.Background(), nil, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on runtime error, got %d", code)
	}

	// Sync mode: invalid guild ID, client error, sync error (unconfirmed global), and success.
	if code := run(context.Background(), []string{"--sync", "--sync-guild", "not-a-snowflake"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for bad guild ID, got %d", code)
	}
	clientBuilder = func(config.Config, *slog.Logger, gateway.Intents, ...bot.EventListener) (platformdiscord.Client, error) {
		return nil, errors.New("client fail")
	}
	if code := run(context.Background(), []string{"--sync", "--sync-guild", "999", "--dry-run"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for client error, got %d", code)
	}
	clientBuilder = func(config.Config, *slog.Logger, gateway.Intents, ...bot.EventListener) (platformdiscord.Client, error) {
		return fakeClient{}, nil
	}
	if code := run(context.Background(), []string{"--sync", "--sync-global"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 for unconfirmed global sync, got %d", code)
	}
	out.Reset()
	if code := run(context.Background(), []string{"--sync", "--sync-guild", "999", "--dry-run"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "Sync complete") {
		t.Fatalf("expected exit 0 for dry-run sync, got %d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// main() invocation.
	gotCode := -1
	os.Args = []string{"astra", "--sync", "--sync-guild", "999", "--dry-run"}
	osExit = func(code int) { gotCode = code }
	main()
	if gotCode != 0 {
		t.Fatalf("main() exit code = %d, want 0", gotCode)
	}
}
