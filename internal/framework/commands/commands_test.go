package commands

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
)

func noopExec(*Context) error { return nil }

func TestCommandValidationAndRegistry(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()
	if reg.IsFrozen() {
		t.Fatalf("new registry should not be frozen")
	}

	// Missing Data, empty name, mismatched name, missing slash desc, mismatched desc, invalid category, invalid config, nil execute.
	invalidCmds := []Command{
		{},
		{Data: discord.SlashCommandCreate{Name: "", Description: "d"}, Category: CategoryGeneral, Execute: noopExec},
		{Name: "other", Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: CategoryGeneral, Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: ""}, Category: CategoryGeneral, Execute: noopExec},
		{Description: "wrong", Data: discord.SlashCommandCreate{Name: "ping", Description: "right"}, Category: CategoryGeneral, Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: Category("INVALID!"), Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: CategoryGeneral, Config: Config{GuildOnly: true, AllowDM: true}, Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: CategoryGeneral, Config: Config{Cooldown: -time.Second}, Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: CategoryGeneral, Config: Config{Timeout: -time.Second}, Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: CategoryGeneral, Config: Config{MaxConcurrency: -1}, Execute: noopExec},
		{Data: discord.SlashCommandCreate{Name: "ping", Description: "d"}, Category: CategoryGeneral},
	}
	for i, cmd := range invalidCmds {
		if err := reg.Register(cmd); err == nil {
			t.Fatalf("case %d: expected error, got nil", i)
		}
	}

	// Key with nil Data returns Name-only key.
	if got := (Command{Name: "x"}).Key().Name; got != "x" {
		t.Fatalf("unexpected nil-data key: %q", got)
	}

	// Register slash and user context menu commands with the SAME name (distinct types!).
	slashPing := Command{
		Category: CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "ping", Description: "Ping"},
		Config:   Config{Enabled: true, Middleware: []string{"mw-1"}},
		Execute:  noopExec,
	}
	userPing := Command{
		Category: CategoryUtility,
		Data:     discord.UserCommandCreate{Name: "ping"},
		Config:   Config{Enabled: false},
		Execute:  noopExec,
	}
	slashAlpha := Command{
		Name:        "alpha",
		Description: "Alpha",
		Category:    CategoryGeneral,
		Data:        discord.SlashCommandCreate{Name: "alpha", Description: "Alpha"},
		Config:      Config{Enabled: true},
		Execute:     noopExec,
	}

	for _, c := range []Command{slashPing, userPing, slashAlpha} {
		if err := reg.Register(c); err != nil {
			t.Fatalf("Register(%s) error: %v", c.Data.CommandName(), err)
		}
	}

	// Duplicate fails.
	if err := reg.Register(slashPing); !apperr.IsCategory(err, apperr.CategoryRegistration) {
		t.Fatalf("expected duplicate registration error, got %v", err)
	}

	// Unregister nonexistent fails; unregister existing works before Freeze.
	if err := reg.Unregister(Key{Type: discord.ApplicationCommandTypeSlash, Name: "missing"}); err == nil {
		t.Fatalf("expected error unregistering missing command")
	}
	if err := reg.Unregister(slashAlpha.Key()); err != nil {
		t.Fatalf("Unregister() error: %v", err)
	}
	if err := reg.Register(slashAlpha); err != nil {
		t.Fatalf("re-register error: %v", err)
	}

	// ValidateMiddleware.
	if err := reg.ValidateMiddleware(func(id string) bool { return id == "mw-1" }); err != nil {
		t.Fatalf("ValidateMiddleware() unexpected error: %v", err)
	}
	if err := reg.ValidateMiddleware(func(string) bool { return false }); err == nil {
		t.Fatalf("expected missing middleware error")
	}

	// Deterministic list & payloads.
	listed := reg.List()
	if len(listed) != 3 || listed[0].Name != "alpha" || listed[1].Name != "ping" || listed[2].Key().Type != discord.ApplicationCommandTypeUser {
		t.Fatalf("unexpected deterministic order: %+v", listed)
	}
	if got := reg.ByCategory(CategoryGeneral); len(got) != 2 {
		t.Fatalf("ByCategory(general) len = %d, want 2", len(got))
	}
	if payloads := reg.DiscordPayloads(); len(payloads) != 2 {
		t.Fatalf("DiscordPayloads() len = %d, want 2 (disabled excluded)", len(payloads))
	}
	if _, ok := reg.Get(slashPing.Key()); !ok {
		t.Fatalf("Get(slashPing) not found")
	}

	// Freeze blocks mutations.
	reg.Freeze()
	if !reg.IsFrozen() {
		t.Fatalf("expected frozen")
	}
	if err := reg.Register(slashPing); err == nil {
		t.Fatalf("expected register error when frozen")
	}
	if err := reg.Unregister(slashPing.Key()); err == nil {
		t.Fatalf("expected unregister error when frozen")
	}
}

func TestContextHelpers(t *testing.T) {
	t.Parallel()

	guildID := snowflake.ID(42)
	var interaction discord.ApplicationCommandInteraction
	raw := `{"id":"1","application_id":"2","type":2,"token":"t","version":1,"data":{"id":"3","name":"ping","type":1}}`
	if err := json.Unmarshal([]byte(raw), &interaction); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	c := &Context{Interaction: interaction}
	if c.InGuild() {
		t.Fatalf("expected InGuild() == false when GuildID is nil")
	}
	c.GuildID = &guildID
	if !c.InGuild() {
		t.Fatalf("expected InGuild() == true when GuildID set")
	}
	if data, ok := c.SlashData(); !ok || data.CommandName() != "ping" {
		t.Fatalf("expected SlashData() to return ping")
	}
}

type fakeSyncClient struct {
	remote   []discord.ApplicationCommand
	getErr   error
	setErr   error
	setCalls int
}

func (f *fakeSyncClient) GetGlobalCommands(snowflake.ID, bool, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return f.remote, f.getErr
}

func makeRemoteSlash(name, desc string) discord.ApplicationCommand {
	var cmd discord.SlashCommand
	raw, _ := json.Marshal(map[string]any{"id": "1", "type": 1, "name": name, "description": desc})
	_ = json.Unmarshal(raw, &cmd)
	return cmd
}

func makeRemoteUser(name string) discord.ApplicationCommand {
	var cmd discord.UserCommand
	raw, _ := json.Marshal(map[string]any{"id": "2", "type": 2, "name": name})
	_ = json.Unmarshal(raw, &cmd)
	return cmd
}

func (f *fakeSyncClient) SetGlobalCommands(_ snowflake.ID, cmds []discord.ApplicationCommandCreate, _ ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	f.setCalls++
	if f.setErr != nil {
		return nil, f.setErr
	}
	out := make([]discord.ApplicationCommand, 0, len(cmds))
	for _, c := range cmds {
		out = append(out, makeRemoteSlash(c.CommandName(), ""))
	}
	return out, nil
}

func (f *fakeSyncClient) GetGuildCommands(snowflake.ID, snowflake.ID, bool, ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	return f.remote, f.getErr
}

func (f *fakeSyncClient) SetGuildCommands(_ snowflake.ID, _ snowflake.ID, cmds []discord.ApplicationCommandCreate, _ ...rest.RequestOpt) ([]discord.ApplicationCommand, error) {
	f.setCalls++
	if f.setErr != nil {
		return nil, f.setErr
	}
	out := make([]discord.ApplicationCommand, 0, len(cmds))
	for _, c := range cmds {
		out = append(out, makeRemoteSlash(c.CommandName(), ""))
	}
	return out, nil
}

func TestSyncPlanAndApply(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	appID := snowflake.ID(100)
	guildID := snowflake.ID(200)

	// Input validation.
	if _, err := PlanSync(ctx, nil, appID, guildID, nil); err == nil {
		t.Fatalf("expected error for nil client")
	}
	if _, err := PlanSync(ctx, &fakeSyncClient{}, 0, guildID, nil); err == nil {
		t.Fatalf("expected error for zero appID")
	}

	// Fetch error.
	if _, _, err := ApplySync(ctx, &fakeSyncClient{getErr: errors.New("boom")}, appID, guildID, nil, true); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api error, got %v", err)
	}

	client := &fakeSyncClient{
		remote: []discord.ApplicationCommand{
			makeRemoteSlash("unchanged", "same"),
			makeRemoteSlash("updated", "old"),
			makeRemoteSlash("obsolete", "remove"),
			makeRemoteUser("ctxuser"),
		},
	}
	local := []discord.ApplicationCommandCreate{
		discord.SlashCommandCreate{Name: "unchanged", Description: "same"},
		discord.SlashCommandCreate{Name: "updated", Description: "new"},
		discord.SlashCommandCreate{Name: "created", Description: "brand new"},
		discord.UserCommandCreate{Name: "ctxuser"},
		discord.MessageCommandCreate{Name: "ctxmsg"},
	}

	// Unconfirmed guild sync with deletion fails closed.
	plan, _, err := ApplySync(ctx, client, appID, guildID, local, false)
	if !apperr.IsCategory(err, apperr.CategoryValidation) {
		t.Fatalf("expected confirmation validation error, got %v", err)
	}
	if len(plan.ToCreate) != 2 || len(plan.ToUpdate) != 1 || len(plan.ToDelete) != 1 || len(plan.Unchanged) != 2 {
		t.Fatalf("unexpected sync plan: %+v", plan)
	}

	// Confirmed guild sync succeeds.
	_, synced, err := ApplySync(ctx, client, appID, guildID, local, true)
	if err != nil || len(synced) != 5 {
		t.Fatalf("ApplySync(guild) failed: %v, len=%d", err, len(synced))
	}

	// Confirmed global sync succeeds.
	_, syncedGlobal, err := ApplySync(ctx, client, appID, 0, local, true)
	if err != nil || len(syncedGlobal) != 5 {
		t.Fatalf("ApplySync(global) failed: %v", err)
	}

	// Set error propagates.
	client.setErr = errors.New("discord 500")
	if _, _, err := ApplySync(ctx, client, appID, guildID, local, true); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api on set error, got %v", err)
	}

	// Test sortKeys tie-break by Name within same Type.
	keys := []Key{
		{Type: discord.ApplicationCommandTypeUser, Name: "b"},
		{Type: discord.ApplicationCommandTypeSlash, Name: "z"},
		{Type: discord.ApplicationCommandTypeSlash, Name: "a"},
	}
	sortKeys(keys)
	if keys[0].Name != "a" || keys[1].Name != "z" || keys[2].Name != "b" {
		t.Fatalf("unexpected sortKeys order: %+v", keys)
	}
}
