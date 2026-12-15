package commands

import (
	"context"
	"fmt"
	"sort"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

// SyncPlan summarizes the difference between local command definitions and remote Discord commands.
type SyncPlan struct {
	ToCreate  []Key
	ToUpdate  []Key
	ToDelete  []Key
	Unchanged []Key
}

// HasDeletions reports whether applying this plan would remove one or more remote commands.
func (p SyncPlan) HasDeletions() bool {
	return len(p.ToDelete) > 0
}

// PlanSync fetches remote Discord commands (guild-scoped when guildID != 0, global otherwise)
// and computes a deterministic SyncPlan without mutating remote state.
func PlanSync(
	ctx context.Context,
	client platformdiscord.CommandSyncClient,
	appID snowflake.ID,
	guildID snowflake.ID,
	local []discord.ApplicationCommandCreate,
) (SyncPlan, error) {
	if client == nil {
		return SyncPlan{}, apperr.New(apperr.CategoryValidation, "discord sync client is required")
	}
	if appID == 0 {
		return SyncPlan{}, apperr.New(apperr.CategoryValidation, "discord application ID is required")
	}

	var (
		remote []discord.ApplicationCommand
		err    error
	)
	if guildID != 0 {
		remote, err = client.GetGuildCommands(appID, guildID, false, rest.WithCtx(ctx))
	} else {
		remote, err = client.GetGlobalCommands(appID, false, rest.WithCtx(ctx))
	}
	if err != nil {
		return SyncPlan{}, apperr.Wrap(apperr.CategoryExternalAPI, "fetch remote discord commands", err)
	}

	remoteMap := make(map[Key]discord.ApplicationCommand, len(remote))
	for _, rc := range remote {
		remoteMap[Key{Type: rc.Type(), Name: rc.Name()}] = rc
	}

	localMap := make(map[Key]discord.ApplicationCommandCreate, len(local))
	for _, lc := range local {
		localMap[Key{Type: lc.Type(), Name: lc.CommandName()}] = lc
	}

	var plan SyncPlan
	for k, lc := range localMap {
		rc, exists := remoteMap[k]
		if !exists {
			plan.ToCreate = append(plan.ToCreate, k)
			continue
		}
		if commandChanged(lc, rc) {
			plan.ToUpdate = append(plan.ToUpdate, k)
		} else {
			plan.Unchanged = append(plan.Unchanged, k)
		}
	}
	for k := range remoteMap {
		if _, exists := localMap[k]; !exists {
			plan.ToDelete = append(plan.ToDelete, k)
		}
	}

	sortKeys(plan.ToCreate)
	sortKeys(plan.ToUpdate)
	sortKeys(plan.ToDelete)
	sortKeys(plan.Unchanged)
	return plan, nil
}

// ApplySync synchronizes local command definitions with Discord.
// Destructive updates (deleting remote commands) or global sync require confirmed == true.
func ApplySync(
	ctx context.Context,
	client platformdiscord.CommandSyncClient,
	appID snowflake.ID,
	guildID snowflake.ID,
	local []discord.ApplicationCommandCreate,
	confirmed bool,
) (SyncPlan, []discord.ApplicationCommand, error) {
	plan, err := PlanSync(ctx, client, appID, guildID, local)
	if err != nil {
		return SyncPlan{}, nil, err
	}
	if (plan.HasDeletions() || guildID == 0) && !confirmed {
		return plan, nil, apperr.New(
			apperr.CategoryValidation,
			fmt.Sprintf("explicit confirmation required to apply sync (global=%t, deletions=%d)", guildID == 0, len(plan.ToDelete)),
		)
	}

	var synced []discord.ApplicationCommand
	if guildID != 0 {
		synced, err = client.SetGuildCommands(appID, guildID, local, rest.WithCtx(ctx))
	} else {
		synced, err = client.SetGlobalCommands(appID, local, rest.WithCtx(ctx))
	}
	if err != nil {
		return plan, nil, apperr.Wrap(apperr.CategoryExternalAPI, "apply remote discord commands", err)
	}
	return plan, synced, nil
}

func commandChanged(local discord.ApplicationCommandCreate, remote discord.ApplicationCommand) bool {
	if lSlash, ok := local.(discord.SlashCommandCreate); ok {
		if rSlash, ok := remote.(discord.SlashCommand); ok {
			return lSlash.Description != rSlash.Description || len(lSlash.Options) != len(rSlash.Options)
		}
	}
	return false
}

func sortKeys(keys []Key) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Type != keys[j].Type {
			return keys[i].Type < keys[j].Type
		}
		return keys[i].Name < keys[j].Name
	})
}
