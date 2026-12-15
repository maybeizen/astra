package discord

import (
	"context"
	"sync"

	disgodiscord "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
)

// ResponseState tracks the Discord interaction acknowledgment lifecycle.
type ResponseState uint8

const (
	// StateInitial indicates the interaction has not yet been acknowledged.
	StateInitial ResponseState = iota
	// StateDeferred indicates the interaction was acknowledged with a deferred response.
	StateDeferred
	// StateResponded indicates an initial or edited response has been sent.
	StateResponded
)

// InteractionTransport abstracts the low-level Discord interaction HTTP/REST operations
// so ResponseManager can be unit-tested deterministically without live Discord API calls.
type InteractionTransport interface {
	CreateMessage(ctx context.Context, msg disgodiscord.MessageCreate) error
	DeferCreateMessage(ctx context.Context, ephemeral bool) error
	UpdateOriginal(ctx context.Context, msg disgodiscord.MessageUpdate) (*disgodiscord.Message, error)
	CreateFollowup(ctx context.Context, msg disgodiscord.MessageCreate) (*disgodiscord.Message, error)
}

// Responder provides safe, state-tracked Discord interaction response operations.
type Responder interface {
	State() ResponseState
	Reply(ctx context.Context, content string, ephemeral bool) error
	ReplyMessage(ctx context.Context, msg disgodiscord.MessageCreate) error
	Defer(ctx context.Context, ephemeral bool) error
	EditReply(ctx context.Context, msg disgodiscord.MessageUpdate) (*disgodiscord.Message, error)
	FollowUp(ctx context.Context, msg disgodiscord.MessageCreate) (*disgodiscord.Message, error)
	ReplyError(ctx context.Context, content string, ephemeral bool) error
}

// ResponseManager enforces Discord's interaction acknowledgment lifecycle and prevents
// duplicate initial acknowledgments or concurrent state corruption.
type ResponseManager struct {
	transport InteractionTransport

	mu       sync.Mutex
	state    ResponseState
	inFlight bool
}

// NewResponseManager creates a ResponseManager backed by the given InteractionTransport.
func NewResponseManager(transport InteractionTransport) *ResponseManager {
	return &ResponseManager{
		transport: transport,
		state:     StateInitial,
	}
}

// State returns the current ResponseState.
func (m *ResponseManager) State() ResponseState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Reply sends a text response, automatically choosing initial reply vs. editing a deferred reply.
func (m *ResponseManager) Reply(ctx context.Context, content string, ephemeral bool) error {
	if m.State() == StateDeferred {
		_, err := m.EditReply(ctx, disgodiscord.NewMessageUpdate().WithContent(content))
		return err
	}
	msg := disgodiscord.NewMessageCreate().WithContent(content).WithEphemeral(ephemeral)
	return m.ReplyMessage(ctx, msg)
}

// ReplyMessage sends an initial Discord interaction response message.
// It returns an error if the interaction has already been acknowledged.
func (m *ResponseManager) ReplyMessage(ctx context.Context, msg disgodiscord.MessageCreate) error {
	if err := m.beginInitialTransition(); err != nil {
		return err
	}

	err := m.transport.CreateMessage(ctx, msg)
	m.finishInitialTransition(err == nil, StateResponded)
	if err != nil {
		return apperr.Wrap(apperr.CategoryExternalAPI, "create interaction response", err)
	}
	return nil
}

// Defer acknowledges the interaction with a deferred "thinking" response.
// Calling Defer when already deferred or responded returns an error.
func (m *ResponseManager) Defer(ctx context.Context, ephemeral bool) error {
	if err := m.beginInitialTransition(); err != nil {
		return err
	}

	err := m.transport.DeferCreateMessage(ctx, ephemeral)
	m.finishInitialTransition(err == nil, StateDeferred)
	if err != nil {
		return apperr.Wrap(apperr.CategoryExternalAPI, "defer interaction response", err)
	}
	return nil
}

// EditReply updates the original interaction response (valid after Defer or initial Reply).
func (m *ResponseManager) EditReply(ctx context.Context, msg disgodiscord.MessageUpdate) (*disgodiscord.Message, error) {
	m.mu.Lock()
	state := m.state
	m.mu.Unlock()

	if state == StateInitial {
		return nil, apperr.New(apperr.CategoryValidation, "cannot edit interaction response before acknowledgment")
	}

	updated, err := m.transport.UpdateOriginal(ctx, msg)
	if err != nil {
		return nil, apperr.Wrap(apperr.CategoryExternalAPI, "update interaction response", err)
	}

	m.mu.Lock()
	m.state = StateResponded
	m.mu.Unlock()
	return updated, nil
}

// FollowUp sends a follow-up message after the interaction has been acknowledged.
func (m *ResponseManager) FollowUp(ctx context.Context, msg disgodiscord.MessageCreate) (*disgodiscord.Message, error) {
	m.mu.Lock()
	state := m.state
	m.mu.Unlock()

	if state == StateInitial {
		return nil, apperr.New(apperr.CategoryValidation, "cannot send follow-up before interaction acknowledgment")
	}

	created, err := m.transport.CreateFollowup(ctx, msg)
	if err != nil {
		return nil, apperr.Wrap(apperr.CategoryExternalAPI, "create interaction follow-up", err)
	}
	return created, nil
}

// ReplyError safely delivers an error message regardless of whether the interaction is
// unacknowledged, deferred, or already responded to.
func (m *ResponseManager) ReplyError(ctx context.Context, content string, ephemeral bool) error {
	switch m.State() {
	case StateInitial:
		return m.Reply(ctx, content, ephemeral)
	case StateDeferred:
		_, err := m.EditReply(ctx, disgodiscord.NewMessageUpdate().WithContent(content))
		return err
	default:
		_, err := m.FollowUp(ctx, disgodiscord.NewMessageCreate().WithContent(content).WithEphemeral(ephemeral))
		return err
	}
}

func (m *ResponseManager) beginInitialTransition() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateInitial || m.inFlight {
		return apperr.New(apperr.CategoryValidation, "interaction already acknowledged")
	}
	m.inFlight = true
	return nil
}

func (m *ResponseManager) finishInitialTransition(succeeded bool, next ResponseState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.inFlight = false
	if succeeded {
		m.state = next
	}
}

// DisgoInteractionTransport adapts a Disgo ApplicationCommandInteractionCreate event and
// rest.Interactions client to InteractionTransport.
type DisgoInteractionTransport struct {
	createMessage      func(msg disgodiscord.MessageCreate, opts ...rest.RequestOpt) error
	deferCreateMessage func(ephemeral bool, opts ...rest.RequestOpt) error
	interactions       rest.Interactions
	applicationID      snowflake.ID
	interactionToken   string
}

// NewDisgoInteractionTransport creates a DisgoInteractionTransport from a live Disgo command event.
func NewDisgoInteractionTransport(e *events.ApplicationCommandInteractionCreate) *DisgoInteractionTransport {
	return &DisgoInteractionTransport{
		createMessage:      e.CreateMessage,
		deferCreateMessage: e.DeferCreateMessage,
		interactions:       e.Client().Rest,
		applicationID:      e.ApplicationID(),
		interactionToken:   e.Token(),
	}
}

// CreateMessage sends the initial interaction response via Disgo.
func (t *DisgoInteractionTransport) CreateMessage(ctx context.Context, msg disgodiscord.MessageCreate) error {
	return t.createMessage(msg, rest.WithCtx(ctx))
}

// DeferCreateMessage defers the interaction response via Disgo.
func (t *DisgoInteractionTransport) DeferCreateMessage(ctx context.Context, ephemeral bool) error {
	return t.deferCreateMessage(ephemeral, rest.WithCtx(ctx))
}

// UpdateOriginal edits the original interaction response via Disgo REST.
func (t *DisgoInteractionTransport) UpdateOriginal(ctx context.Context, msg disgodiscord.MessageUpdate) (*disgodiscord.Message, error) {
	return t.interactions.UpdateInteractionResponse(t.applicationID, t.interactionToken, msg, rest.WithCtx(ctx))
}

// CreateFollowup sends a follow-up message via Disgo REST.
func (t *DisgoInteractionTransport) CreateFollowup(ctx context.Context, msg disgodiscord.MessageCreate) (*disgodiscord.Message, error) {
	return t.interactions.CreateFollowupMessage(t.applicationID, t.interactionToken, msg, rest.WithCtx(ctx))
}
