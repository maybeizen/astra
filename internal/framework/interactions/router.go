// Package interactions routes incoming Discord application command interactions
// through Astra's command registry, middleware pipeline, deadline enforcement,
// concurrency limits, panic recovery, and centralized response management.
package interactions

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/middleware"
	"github.com/maybeizen/astra/internal/logging"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

// ExecutionRecord summarizes a completed command execution for observability hooks.
type ExecutionRecord struct {
	Command  commands.Key
	Path     string
	Duration time.Duration
	Err      error
}

// ExecutionHook receives post-execution diagnostics for timing and observability.
type ExecutionHook func(ctx context.Context, rec ExecutionRecord)

// Router dispatches Discord application command interactions to registered commands.
type Router struct {
	commands       *commands.Registry
	middleware     *middleware.Registry
	logger         *slog.Logger
	defaultTimeout time.Duration
	hooks          []ExecutionHook

	semMu sync.Mutex
	sems  map[commands.Key]chan struct{}
}

// NewRouter creates a command interaction Router.
func NewRouter(
	cmdReg *commands.Registry,
	mwReg *middleware.Registry,
	logger *slog.Logger,
	defaultTimeout time.Duration,
	hooks ...ExecutionHook,
) *Router {
	if logger == nil {
		logger = slog.Default()
	}
	if defaultTimeout <= 0 {
		defaultTimeout = 30 * time.Second
	}
	return &Router{
		commands:       cmdReg,
		middleware:     mwReg,
		logger:         logging.WithComponent(logger, "interaction_router"),
		defaultTimeout: defaultTimeout,
		hooks:          hooks,
		sems:           make(map[commands.Key]chan struct{}),
	}
}

// HandleDisgoEvent adapts a Disgo ApplicationCommandInteractionCreate event into HandleInteraction.
func (r *Router) HandleDisgoEvent(ctx context.Context, e *events.ApplicationCommandInteractionCreate) {
	responder := platformdiscord.NewResponseManager(platformdiscord.NewDisgoInteractionTransport(e))
	r.HandleInteraction(ctx, e.ApplicationCommandInteraction, responder)
}

// HandleInteraction resolves, validates, and executes a Discord application command interaction.
func (r *Router) HandleInteraction(
	parentCtx context.Context,
	interaction discord.ApplicationCommandInteraction,
	responder platformdiscord.Responder,
) {
	start := time.Now()
	key := commands.Key{
		Type: interaction.Data.Type(),
		Name: interaction.Data.CommandName(),
	}
	group, sub, path := extractCommandPath(interaction.Data)

	var guildID snowflake.ID
	if gid := interaction.GuildID(); gid != nil {
		guildID = *gid
	}
	logger := logging.WithInteraction(
		logging.WithCommand(r.logger, path),
		interaction.ID(),
		guildID,
		interaction.Channel().ID(),
	)

	cmd, ok := r.commands.Get(key)
	if !ok {
		err := apperr.NewUser(apperr.CategoryUser, "That command is not recognized.")
		logger.WarnContext(parentCtx, "unregistered command invoked")
		r.replySafely(parentCtx, logger, responder, err, true)
		r.notifyHooks(parentCtx, ExecutionRecord{Command: key, Path: path, Duration: time.Since(start), Err: err})
		return
	}

	timeout := cmd.Config.Timeout
	if timeout <= 0 {
		timeout = r.defaultTimeout
	}
	execCtx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	cmdCtx := &commands.Context{
		Context:         execCtx,
		Interaction:     interaction,
		Command:         cmd,
		SubcommandGroup: group,
		Subcommand:      sub,
		Path:            path,
		User:            interaction.User(),
		GuildID:         interaction.GuildID(),
		ChannelID:       interaction.Channel().ID(),
		Member:          interaction.Member(),
		Logger:          logger,
		Responder:       responder,
	}

	if cmd.Config.MaxConcurrency > 0 {
		sem := r.semaphoreFor(key, cmd.Config.MaxConcurrency)
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		default:
			err := apperr.NewUser(apperr.CategoryUser, "This command is currently busy. Please try again shortly.")
			r.replySafely(execCtx, logger, responder, err, true)
			r.notifyHooks(execCtx, ExecutionRecord{Command: key, Path: path, Duration: time.Since(start), Err: err})
			return
		}
	}

	if cmd.Config.AutoDefer {
		if err := responder.Defer(execCtx, cmd.Config.Ephemeral); err != nil {
			logger.ErrorContext(execCtx, "auto-defer failed", logging.ErrorAttrs(err, time.Since(start))...)
			r.notifyHooks(execCtx, ExecutionRecord{Command: key, Path: path, Duration: time.Since(start), Err: err})
			return
		}
	}

	err := r.executeWithRecovery(cmdCtx)
	duration := time.Since(start)
	if err != nil {
		logger.ErrorContext(execCtx, "command execution failed", logging.ErrorAttrs(err, duration)...)
		r.replySafely(execCtx, logger, responder, err, true)
	} else {
		logger.InfoContext(execCtx, "command executed", slog.Duration("duration", duration))
	}
	r.notifyHooks(execCtx, ExecutionRecord{Command: key, Path: path, Duration: duration, Err: err})
}

func (r *Router) executeWithRecovery(cmdCtx *commands.Context) (retErr error) {
	defer func() {
		if rec := recover(); rec != nil {
			retErr = apperr.New(apperr.CategoryInternal, fmt.Sprintf("command panic recovered: %v", rec))
		}
	}()

	pipeline, err := r.middleware.BuildPipeline(cmdCtx.Command)
	if err != nil {
		return err
	}
	if err := middleware.Execute(cmdCtx, pipeline); err != nil {
		return err
	}
	return cmdCtx.Command.Execute(cmdCtx)
}

func (r *Router) replySafely(ctx context.Context, logger *slog.Logger, responder platformdiscord.Responder, err error, ephemeral bool) {
	if replyErr := responder.ReplyError(ctx, apperr.UserMessageOf(err), ephemeral); replyErr != nil {
		logger.ErrorContext(ctx, "failed to send error response", slog.Any("error", replyErr))
	}
}

func (r *Router) notifyHooks(ctx context.Context, rec ExecutionRecord) {
	for _, hook := range r.hooks {
		if hook != nil {
			hook(ctx, rec)
		}
	}
}

func (r *Router) semaphoreFor(key commands.Key, limit int) chan struct{} {
	r.semMu.Lock()
	defer r.semMu.Unlock()
	sem, ok := r.sems[key]
	if !ok {
		sem = make(chan struct{}, limit)
		r.sems[key] = sem
	}
	return sem
}

func extractCommandPath(data discord.ApplicationCommandInteractionData) (group, sub, path string) {
	name := data.CommandName()
	slash, ok := data.(discord.SlashCommandInteractionData)
	if !ok {
		return "", "", name
	}
	if slash.SubCommandGroupName != nil {
		group = *slash.SubCommandGroupName
	}
	if slash.SubCommandName != nil {
		sub = *slash.SubCommandName
	}
	switch {
	case group != "" && sub != "":
		return group, sub, name + " " + group + " " + sub
	case sub != "":
		return "", sub, name + " " + sub
	default:
		return "", "", name
	}
}
