// Command astra is the primary entry point for the Astra Discord bot.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/app"
	"github.com/maybeizen/astra/internal/config"
	"github.com/maybeizen/astra/internal/logging"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
	"github.com/maybeizen/astra/internal/registry"
)

var (
	osExit        = os.Exit
	loadConfig    = func() (config.Config, error) { return config.Load() }
	clientBuilder = platformdiscord.NewClient
	runBotApp     = func(ctx context.Context, a *app.App) error { return a.RunWithSignals(ctx) }
)

func main() {
	osExit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("astra", flag.ContinueOnError)
	fs.SetOutput(stderr)
	syncMode := fs.Bool("sync", false, "synchronize registered application commands with Discord and exit")
	syncGuild := fs.String("sync-guild", "", "target guild snowflake ID for guild-scoped sync")
	syncGlobal := fs.Bool("sync-global", false, "synchronize application commands globally")
	dryRun := fs.Bool("dry-run", false, "preview synchronization changes without modifying Discord")
	yes := fs.Bool("yes", false, "confirm destructive or global synchronization")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	cfg, err := loadConfig()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "config error: %v\n", err)
		return 1
	}

	logger := logging.New(cfg, stdout)
	application, err := app.New(app.Options{
		Config:        cfg,
		Logger:        logger,
		Registrar:     registry.RegisterAll,
		ClientBuilder: clientBuilder,
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "bootstrap error: %v\n", err)
		return 1
	}

	if *syncMode {
		return runSync(ctx, application, cfg, logger, *syncGuild, *syncGlobal, *dryRun, *yes, stdout, stderr)
	}

	if err := runBotApp(ctx, application); err != nil {
		_, _ = fmt.Fprintf(stderr, "runtime error: %v\n", err)
		return 1
	}
	return 0
}

func runSync(
	ctx context.Context,
	application *app.App,
	cfg config.Config,
	logger interface{},
	syncGuild string,
	syncGlobal bool,
	dryRun bool,
	yes bool,
	stdout, stderr io.Writer,
) int {
	var guildID uint64
	if !syncGlobal && syncGuild != "" {
		parsed, err := snowflake.Parse(syncGuild)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "invalid --sync-guild ID: %v\n", err)
			return 1
		}
		guildID = uint64(parsed)
	}

	_ = logger
	client, err := clientBuilder(cfg, logging.New(cfg, stdout), gateway.IntentsNone)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "client error: %v\n", err)
		return 1
	}
	defer client.Close(context.WithoutCancel(ctx))

	plan, syncedCount, err := application.SyncCommands(ctx, client.Applications(), guildID, dryRun, yes)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "sync error: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(
		stdout,
		"Sync complete (dry_run=%t, create=%d, update=%d, delete=%d, unchanged=%d, applied=%d)\n",
		dryRun,
		len(plan.ToCreate),
		len(plan.ToUpdate),
		len(plan.ToDelete),
		len(plan.Unchanged),
		syncedCount,
	)
	return 0
}
