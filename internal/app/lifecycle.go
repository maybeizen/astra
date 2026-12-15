package app

import (
	"context"
	"errors"
	"os/signal"
	"syscall"

	"github.com/disgoorg/disgo/bot"
	disgoevents "github.com/disgoorg/disgo/events"

	"github.com/maybeizen/astra/internal/apperr"
)

// Run executes the complete application lifecycle:
// 1. Initializes modules in dependency order.
// 2. Constructs the Discord client with minimal required intents and event listeners.
// 3. Opens the Discord gateway connection.
// 4. Waits until ctx is canceled.
// 5. Performs controlled graceful shutdown within Config.ShutdownTimeout.
func (a *App) Run(ctx context.Context) error {
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	a.logger.InfoContext(runCtx, "starting astra")

	if err := a.modules.InitAll(runCtx); err != nil {
		return err
	}

	listeners := a.events.DisgoListeners(runCtx)
	listeners = append(listeners, bot.NewListenerFunc(func(e *disgoevents.ApplicationCommandInteractionCreate) {
		a.router.HandleDisgoEvent(runCtx, e)
	}))

	client, err := a.clientBuilder(a.cfg, a.logger, a.RequiredIntents(), listeners...)
	if err != nil {
		_ = a.shutdownModules(context.WithoutCancel(ctx))
		return apperr.Wrap(apperr.CategoryExternalAPI, "initialize discord client", err)
	}
	a.client = client

	if err := client.OpenGateway(runCtx); err != nil {
		_ = a.shutdown(context.WithoutCancel(ctx))
		return err
	}

	a.logger.InfoContext(runCtx, "astra started and awaiting shutdown signal")
	<-runCtx.Done()

	return a.shutdown(context.WithoutCancel(ctx))
}

// RunWithSignals runs Astra until SIGINT or SIGTERM is received or parentCtx is canceled.
func (a *App) RunWithSignals(parentCtx context.Context) error {
	sigCtx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return a.Run(sigCtx)
}

func (a *App) shutdown(parentCtx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(parentCtx, a.cfg.ShutdownTimeout)
	defer cancel()

	a.logger.InfoContext(shutdownCtx, "shutting down astra")

	var errs []error
	if a.client != nil {
		a.client.Close(shutdownCtx)
	}
	if err := a.events.Wait(shutdownCtx); err != nil {
		errs = append(errs, apperr.Wrap(apperr.CategoryTimeout, "wait for in-flight event handlers", err))
	}
	if err := a.shutdownModules(shutdownCtx); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

func (a *App) shutdownModules(ctx context.Context) error {
	return a.modules.ShutdownAll(ctx)
}
