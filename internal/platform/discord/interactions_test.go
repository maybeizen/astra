package discord

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/disgoorg/disgo/bot"
	disgodiscord "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
)

type fakeTransport struct {
	mu           sync.Mutex
	createErr    error
	deferErr     error
	updateErr    error
	followupErr  error
	createdMsgs  []disgodiscord.MessageCreate
	deferred     []bool
	updatedMsgs  []disgodiscord.MessageUpdate
	followupMsgs []disgodiscord.MessageCreate
	blockCh      chan struct{}
}

func (f *fakeTransport) CreateMessage(_ context.Context, msg disgodiscord.MessageCreate) error {
	if f.blockCh != nil {
		<-f.blockCh
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return f.createErr
	}
	f.createdMsgs = append(f.createdMsgs, msg)
	return nil
}

func (f *fakeTransport) DeferCreateMessage(_ context.Context, ephemeral bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deferErr != nil {
		return f.deferErr
	}
	f.deferred = append(f.deferred, ephemeral)
	return nil
}

func (f *fakeTransport) UpdateOriginal(_ context.Context, msg disgodiscord.MessageUpdate) (*disgodiscord.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	f.updatedMsgs = append(f.updatedMsgs, msg)
	return &disgodiscord.Message{ID: snowflake.ID(1)}, nil
}

func (f *fakeTransport) CreateFollowup(_ context.Context, msg disgodiscord.MessageCreate) (*disgodiscord.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.followupErr != nil {
		return nil, f.followupErr
	}
	f.followupMsgs = append(f.followupMsgs, msg)
	return &disgodiscord.Message{ID: snowflake.ID(2)}, nil
}

func TestResponseManagerLifecycle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tr := &fakeTransport{}
	rm := NewResponseManager(tr)

	if rm.State() != StateInitial {
		t.Fatalf("expected StateInitial")
	}

	// EditReply and FollowUp rejected before acknowledgment.
	if _, err := rm.EditReply(ctx, disgodiscord.NewMessageUpdate().WithContent("x")); !apperr.IsCategory(err, apperr.CategoryValidation) {
		t.Fatalf("expected validation error on EditReply before ack, got %v", err)
	}
	if _, err := rm.FollowUp(ctx, disgodiscord.NewMessageCreate().WithContent("x")); !apperr.IsCategory(err, apperr.CategoryValidation) {
		t.Fatalf("expected validation error on FollowUp before ack, got %v", err)
	}

	// Reply succeeds and transitions to StateResponded.
	if err := rm.Reply(ctx, "pong", true); err != nil {
		t.Fatalf("Reply() error: %v", err)
	}
	if rm.State() != StateResponded {
		t.Fatalf("expected StateResponded")
	}

	// Duplicate initial ack or defer fails.
	if err := rm.ReplyMessage(ctx, disgodiscord.NewMessageCreate().WithContent("dup")); !apperr.IsCategory(err, apperr.CategoryValidation) {
		t.Fatalf("expected duplicate ack error, got %v", err)
	}
	if err := rm.Defer(ctx, false); !apperr.IsCategory(err, apperr.CategoryValidation) {
		t.Fatalf("expected duplicate defer error, got %v", err)
	}

	// FollowUp and ReplyError (when already responded) use follow-up.
	if _, err := rm.FollowUp(ctx, disgodiscord.NewMessageCreate().WithContent("more")); err != nil {
		t.Fatalf("FollowUp() error: %v", err)
	}
	if err := rm.ReplyError(ctx, "oops", true); err != nil {
		t.Fatalf("ReplyError() after responded error: %v", err)
	}
	if len(tr.followupMsgs) != 2 {
		t.Fatalf("expected 2 follow-ups, got %d", len(tr.followupMsgs))
	}
}

func TestResponseManagerDeferAndErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Defer -> Reply (edits original).
	tr := &fakeTransport{}
	rm := NewResponseManager(tr)
	if err := rm.Defer(ctx, true); err != nil {
		t.Fatalf("Defer() error: %v", err)
	}
	if rm.State() != StateDeferred {
		t.Fatalf("expected StateDeferred")
	}
	if err := rm.Reply(ctx, "done", true); err != nil {
		t.Fatalf("Reply() after Defer error: %v", err)
	}
	if rm.State() != StateResponded || len(tr.updatedMsgs) != 1 {
		t.Fatalf("expected EditReply after Defer")
	}

	// ReplyError when initial and when deferred.
	trInitial := &fakeTransport{}
	rmInitial := NewResponseManager(trInitial)
	if err := rmInitial.ReplyError(ctx, "err1", true); err != nil || len(trInitial.createdMsgs) != 1 {
		t.Fatalf("ReplyError initial failed: %v", err)
	}

	trDeferred := &fakeTransport{}
	rmDeferred := NewResponseManager(trDeferred)
	_ = rmDeferred.Defer(ctx, true)
	if err := rmDeferred.ReplyError(ctx, "err2", true); err != nil || len(trDeferred.updatedMsgs) != 1 {
		t.Fatalf("ReplyError deferred failed: %v", err)
	}

	// Transport failures return ExternalAPI and keep state intact for initial/defer.
	trFail := &fakeTransport{
		createErr:   errors.New("net err"),
		deferErr:    errors.New("net err"),
		updateErr:   errors.New("net err"),
		followupErr: errors.New("net err"),
	}
	rmFail := NewResponseManager(trFail)
	if err := rmFail.ReplyMessage(ctx, disgodiscord.NewMessageCreate()); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api on create fail, got %v", err)
	}
	if rmFail.State() != StateInitial {
		t.Fatalf("state should remain StateInitial after failed reply")
	}
	if err := rmFail.Defer(ctx, false); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api on defer fail, got %v", err)
	}
	trFail.deferErr = nil
	_ = rmFail.Defer(ctx, false)
	if _, err := rmFail.EditReply(ctx, disgodiscord.NewMessageUpdate()); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api on edit fail, got %v", err)
	}
	if _, err := rmFail.FollowUp(ctx, disgodiscord.NewMessageCreate()); !apperr.IsCategory(err, apperr.CategoryExternalAPI) {
		t.Fatalf("expected external_api on followup fail, got %v", err)
	}
}

func TestResponseManagerConcurrentInitialAck(t *testing.T) {
	t.Parallel()

	block := make(chan struct{})
	tr := &fakeTransport{blockCh: block}
	rm := NewResponseManager(tr)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- rm.ReplyMessage(context.Background(), disgodiscord.NewMessageCreate().WithContent("hi"))
		}()
	}

	close(block)
	wg.Wait()
	close(errs)

	successes := 0
	failures := 0
	for err := range errs {
		if err == nil {
			successes++
		} else {
			failures++
		}
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("expected 1 success and 1 duplicate rejection, got %d/%d", successes, failures)
	}
}

type fakeRestInteractions struct {
	rest.Interactions
	updated  bool
	followed bool
}

func (f *fakeRestInteractions) UpdateInteractionResponse(snowflake.ID, string, disgodiscord.MessageUpdate, ...rest.RequestOpt) (*disgodiscord.Message, error) {
	f.updated = true
	return &disgodiscord.Message{}, nil
}

func (f *fakeRestInteractions) CreateFollowupMessage(snowflake.ID, string, disgodiscord.MessageCreate, ...rest.RequestOpt) (*disgodiscord.Message, error) {
	f.followed = true
	return &disgodiscord.Message{}, nil
}

func TestDisgoInteractionTransport(t *testing.T) {
	t.Parallel()

	fakeRest := &fakeRestInteractions{}
	client := &bot.Client{Rest: rest.New(nil)}

	var interaction disgodiscord.ApplicationCommandInteraction
	raw := `{"id":"1","application_id":"100","type":2,"token":"tok","version":1,"data":{"id":"2","name":"ping","type":1}}`
	if err := json.Unmarshal([]byte(raw), &interaction); err != nil {
		t.Fatalf("unmarshal interaction: %v", err)
	}

	ev := &events.ApplicationCommandInteractionCreate{
		GenericEvent:                  events.NewGenericEvent(client, 0, 0),
		ApplicationCommandInteraction: interaction,
		Respond: func(_ disgodiscord.InteractionResponseType, _ disgodiscord.InteractionResponseData, _ ...rest.RequestOpt) error {
			return nil
		},
	}

	transport := NewDisgoInteractionTransport(ev)
	transport.interactions = fakeRest

	ctx := context.Background()
	if err := transport.CreateMessage(ctx, disgodiscord.NewMessageCreate().WithContent("ok")); err != nil {
		t.Fatalf("CreateMessage() error: %v", err)
	}
	if err := transport.DeferCreateMessage(ctx, true); err != nil {
		t.Fatalf("DeferCreateMessage() error: %v", err)
	}
	if _, err := transport.UpdateOriginal(ctx, disgodiscord.NewMessageUpdate().WithContent("edit")); err != nil || !fakeRest.updated {
		t.Fatalf("UpdateOriginal() failed: %v", err)
	}
	if _, err := transport.CreateFollowup(ctx, disgodiscord.NewMessageCreate().WithContent("follow")); err != nil || !fakeRest.followed {
		t.Fatalf("CreateFollowup() failed: %v", err)
	}
}
