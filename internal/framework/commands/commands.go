// Package commands defines Astra's strongly typed application command model,
// programmatic command configuration, registry, and Discord command synchronization.
package commands

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

// Category identifies a logical command category.
type Category string

const (
	// CategoryGeneral groups core informational and diagnostic commands.
	CategoryGeneral Category = "general"
	// CategoryModeration groups server moderation commands.
	CategoryModeration Category = "moderation"
	// CategoryUtility groups general-purpose utility commands.
	CategoryUtility Category = "utility"
	// CategoryAdmin groups administrative commands.
	CategoryAdmin Category = "admin"
	// CategoryDeveloper groups developer-only diagnostic commands.
	CategoryDeveloper Category = "developer"
)

var validCategoryPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// ValidateCategory checks that a category identifier is non-empty and well-formed.
func ValidateCategory(c Category) error {
	if !validCategoryPattern.MatchString(string(c)) {
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("invalid command category %q", c))
	}
	return nil
}

// Key uniquely identifies a registered Discord application command by type and canonical name.
type Key struct {
	Type discord.ApplicationCommandType
	Name string
}

// String returns a deterministic human-readable representation of Key.
func (k Key) String() string {
	return fmt.Sprintf("%d:%s", k.Type, k.Name)
}

// Config holds programmatic runtime policies for a command.
// Programmatic Config is intentionally distinct from future persistent per-guild settings.
type Config struct {
	Enabled                 bool
	GuildOnly               bool
	AllowDM                 bool
	DeveloperOnly           bool
	RequiredUserPermissions discord.Permissions
	RequiredBotPermissions  discord.Permissions
	Cooldown                time.Duration
	Timeout                 time.Duration
	Ephemeral               bool
	AutoDefer               bool
	Middleware              []string
	MaxConcurrency          int
}

// Validate checks programmatic command configuration invariants.
func (c Config) Validate() error {
	if c.GuildOnly && c.AllowDM {
		return apperr.New(apperr.CategoryValidation, "command config cannot set both GuildOnly and AllowDM")
	}
	if c.Cooldown < 0 {
		return apperr.New(apperr.CategoryValidation, "command cooldown cannot be negative")
	}
	if c.Timeout < 0 {
		return apperr.New(apperr.CategoryValidation, "command timeout cannot be negative")
	}
	if c.MaxConcurrency < 0 {
		return apperr.New(apperr.CategoryValidation, "command max concurrency cannot be negative")
	}
	return nil
}

// Executor executes a command using its strongly typed Context.
type Executor func(ctx *Context) error

// Command defines an independently registerable Astra application command backed by Disgo's
// native discord.ApplicationCommandCreate payload.
type Command struct {
	Name        string
	Description string
	Category    Category
	Data        discord.ApplicationCommandCreate
	Config      Config
	Execute     Executor
}

// Key returns the canonical command Key derived from Data.
func (c Command) Key() Key {
	if c.Data == nil {
		return Key{Name: c.Name}
	}
	return Key{
		Type: c.Data.Type(),
		Name: c.Data.CommandName(),
	}
}

// NormalizeAndValidate fills derived metadata from Data where omitted and validates consistency.
func (c Command) NormalizeAndValidate() (Command, error) {
	if c.Data == nil {
		return Command{}, apperr.New(apperr.CategoryRegistration, "command Data is required")
	}
	dataName := strings.TrimSpace(c.Data.CommandName())
	if dataName == "" {
		return Command{}, apperr.New(apperr.CategoryRegistration, "command Data.CommandName() must not be empty")
	}
	if c.Name == "" {
		c.Name = dataName
	} else if c.Name != dataName {
		return Command{}, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command Name %q does not match Data.CommandName() %q", c.Name, dataName))
	}

	if slash, ok := c.Data.(discord.SlashCommandCreate); ok {
		if strings.TrimSpace(slash.Description) == "" {
			return Command{}, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("slash command %q requires a description", c.Name))
		}
		if c.Description == "" {
			c.Description = slash.Description
		} else if c.Description != slash.Description {
			return Command{}, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command %q Description does not match SlashCommandCreate.Description", c.Name))
		}
	}

	if err := ValidateCategory(c.Category); err != nil {
		return Command{}, err
	}
	if err := c.Config.Validate(); err != nil {
		return Command{}, err
	}
	if c.Execute == nil {
		return Command{}, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command %q Execute function is required", c.Name))
	}
	return c, nil
}

// Context is the strongly typed execution context passed to middleware and command executors.
type Context struct {
	Context         context.Context
	Interaction     discord.ApplicationCommandInteraction
	Command         Command
	SubcommandGroup string
	Subcommand      string
	Path            string
	User            discord.User
	GuildID         *snowflake.ID
	ChannelID       snowflake.ID
	Member          *discord.ResolvedMember
	Logger          *slog.Logger
	Responder       platformdiscord.Responder
}

// InGuild reports whether the interaction occurred inside a Discord guild.
func (c *Context) InGuild() bool {
	return c.GuildID != nil && *c.GuildID != 0
}

// SlashData returns typed slash command interaction data when the interaction is a slash command.
func (c *Context) SlashData() (discord.SlashCommandInteractionData, bool) {
	data, ok := c.Interaction.Data.(discord.SlashCommandInteractionData)
	return data, ok
}

// Registry owns registered application commands with deterministic enumeration and freeze support.
type Registry struct {
	mu       sync.RWMutex
	frozen   bool
	commands map[Key]Command
}

// NewRegistry creates an empty, unfrozen command Registry.
func NewRegistry() *Registry {
	return &Registry{
		commands: make(map[Key]Command),
	}
}

// Register validates and registers a command definition.
func (r *Registry) Register(cmd Command) error {
	normalized, err := cmd.NormalizeAndValidate()
	if err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.frozen {
		return apperr.New(apperr.CategoryRegistration, "command registry is frozen")
	}
	key := normalized.Key()
	if _, exists := r.commands[key]; exists {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate command registration for %s", key))
	}
	r.commands[key] = normalized
	return nil
}

// Unregister removes a registered command before the registry is frozen.
func (r *Registry) Unregister(key Key) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.frozen {
		return apperr.New(apperr.CategoryRegistration, "command registry is frozen")
	}
	if _, exists := r.commands[key]; !exists {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command %s not registered", key))
	}
	delete(r.commands, key)
	return nil
}

// Freeze locks the registry against further mutations.
func (r *Registry) Freeze() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frozen = true
}

// IsFrozen reports whether the registry has been frozen.
func (r *Registry) IsFrozen() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.frozen
}

// Get looks up a command by its canonical Key.
func (r *Registry) Get(key Key) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cmd, ok := r.commands[key]
	return cmd, ok
}

// List returns all registered commands in deterministic order sorted by type then name.
func (r *Registry) List() []Command {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Command, 0, len(r.commands))
	for _, cmd := range r.commands {
		out = append(out, cmd)
	}
	sort.Slice(out, func(i, j int) bool {
		ki, kj := out[i].Key(), out[j].Key()
		if ki.Type != kj.Type {
			return ki.Type < kj.Type
		}
		return ki.Name < kj.Name
	})
	return out
}

// ByCategory returns all commands belonging to the specified Category in deterministic order.
func (r *Registry) ByCategory(cat Category) []Command {
	all := r.List()
	var filtered []Command
	for _, cmd := range all {
		if cmd.Category == cat {
			filtered = append(filtered, cmd)
		}
	}
	return filtered
}

// DiscordPayloads returns native Disgo ApplicationCommandCreate payloads for all enabled commands.
func (r *Registry) DiscordPayloads() []discord.ApplicationCommandCreate {
	all := r.List()
	payloads := make([]discord.ApplicationCommandCreate, 0, len(all))
	for _, cmd := range all {
		if !cmd.Config.Enabled {
			continue
		}
		payloads = append(payloads, cmd.Data)
	}
	return payloads
}

// ValidateMiddleware verifies that every command-scoped middleware ID referenced by registered
// commands exists according to the provided lookup function.
func (r *Registry) ValidateMiddleware(exists func(id string) bool) error {
	for _, cmd := range r.List() {
		for _, mwID := range cmd.Config.Middleware {
			if !exists(mwID) {
				return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command %q references unknown middleware %q", cmd.Name, mwID))
			}
		}
	}
	return nil
}
