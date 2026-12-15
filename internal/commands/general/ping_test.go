package general

import (
	"context"
	"testing"

	"github.com/disgoorg/disgo/discord"

	"github.com/maybeizen/astra/internal/framework/commands"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

type pingFakeTransport struct {
	replies []discord.MessageCreate
}

func (f *pingFakeTransport) CreateMessage(_ context.Context, msg discord.MessageCreate) error {
	f.replies = append(f.replies, msg)
	return nil
}

func (f *pingFakeTransport) DeferCreateMessage(context.Context, bool) error { return nil }
func (f *pingFakeTransport) UpdateOriginal(context.Context, discord.MessageUpdate) (*discord.Message, error) {
	return &discord.Message{}, nil
}
func (f *pingFakeTransport) CreateFollowup(context.Context, discord.MessageCreate) (*discord.Message, error) {
	return &discord.Message{}, nil
}

func TestPingCommand(t *testing.T) {
	t.Parallel()

	cmd := Ping()
	normalized, err := cmd.NormalizeAndValidate()
	if err != nil {
		t.Fatalf("NormalizeAndValidate() error: %v", err)
	}
	if normalized.Name != "ping" || normalized.Category != commands.CategoryGeneral {
		t.Fatalf("unexpected ping metadata: %+v", normalized)
	}

	tr := &pingFakeTransport{}
	err = normalized.Execute(&commands.Context{
		Context:   context.Background(),
		Command:   normalized,
		Responder: platformdiscord.NewResponseManager(tr),
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if len(tr.replies) != 1 || tr.replies[0].Content != "Pong! Astra is online and responsive." {
		t.Fatalf("unexpected reply: %+v", tr.replies)
	}
}
