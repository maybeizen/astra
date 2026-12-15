// Package templates provides validated, gofmt-formatted code scaffolding for Astra
// commands, numbered event handlers, scoped middleware, and feature modules.
package templates

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"github.com/maybeizen/astra/internal/apperr"
)

var validIdentPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ValidateIdentifier ensures a scaffolded package/command/module name is a safe lowercase Go identifier.
func ValidateIdentifier(kind, value string) error {
	if !validIdentPattern.MatchString(value) {
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("invalid %s %q: must match %s", kind, value, validIdentPattern.String()))
	}
	return nil
}

// ScaffoldCommand generates a new command implementation and unit test under internal/commands/<category>/.
func ScaffoldCommand(root, category, name string, dryRun bool) ([]string, error) {
	if err := ValidateIdentifier("category", category); err != nil {
		return nil, err
	}
	if err := ValidateIdentifier("command name", name); err != nil {
		return nil, err
	}

	funcName := toExportedCamel(name)
	data := map[string]string{
		"Category": category,
		"Name":     name,
		"FuncName": funcName,
	}

	dir := filepath.Join(root, "internal", "commands", category)
	implPath := filepath.Join(dir, name+".go")
	testPath := filepath.Join(dir, name+"_test.go")

	return writePair(implPath, testPath, commandImplTmpl, commandTestTmpl, data, dryRun)
}

// ScaffoldEvent generates a new numbered event handler and unit test under internal/events/<eventName>/.
// When order <= 0, the next available priority (highest existing + 1, or 1 if none) is selected.
func ScaffoldEvent(root, eventName string, order int, dryRun bool) ([]string, error) {
	if err := ValidateIdentifier("event name", eventName); err != nil {
		return nil, err
	}
	eventType, ok := supportedDisgoEventType(eventName)
	if !ok {
		return nil, apperr.New(apperr.CategoryValidation, fmt.Sprintf("unsupported event %q (supported: ready, message_create, guild_member_join)", eventName))
	}

	dir := filepath.Join(root, "internal", "events", eventName)
	if order <= 0 {
		next, err := nextEventOrder(dir)
		if err != nil {
			return nil, err
		}
		order = next
	}

	padded := fmt.Sprintf("%03d", order)
	data := map[string]any{
		"Package":   eventName,
		"EventName": eventName,
		"EventType": eventType,
		"Order":     order,
		"FuncName":  "Handler" + padded,
	}

	implPath := filepath.Join(dir, padded+".go")
	testPath := filepath.Join(dir, padded+"_test.go")

	return writePair(implPath, testPath, eventImplTmpl, eventTestTmpl, data, dryRun)
}

// ScaffoldMiddleware generates a new middleware validator and unit test under internal/middleware/<scope>/.
func ScaffoldMiddleware(root, scope, name, target string, dryRun bool) ([]string, error) {
	if scope != "global" && scope != "category" && scope != "command" {
		return nil, apperr.New(apperr.CategoryValidation, fmt.Sprintf("invalid middleware scope %q: must be global, category, or command", scope))
	}
	if err := ValidateIdentifier("middleware name", name); err != nil {
		return nil, err
	}
	if scope == "category" {
		if err := ValidateIdentifier("category target", target); err != nil {
			return nil, err
		}
	}

	scopeConst := map[string]string{
		"global":   "middleware.ScopeGlobal",
		"category": "middleware.ScopeCategory",
		"command":  "middleware.ScopeCommand",
	}[scope]

	data := map[string]string{
		"Scope":      scope,
		"ScopeConst": scopeConst,
		"Name":       name,
		"ID":         scope + "." + name,
		"FuncName":   toExportedCamel(name),
		"Target":     target,
	}

	dir := filepath.Join(root, "internal", "middleware", scope)
	implPath := filepath.Join(dir, name+".go")
	testPath := filepath.Join(dir, name+"_test.go")

	return writePair(implPath, testPath, middlewareImplTmpl, middlewareTestTmpl, data, dryRun)
}

// ScaffoldModule generates a new feature module and unit test under internal/modules/<name>/.
func ScaffoldModule(root, name string, dryRun bool) ([]string, error) {
	if err := ValidateIdentifier("module name", name); err != nil {
		return nil, err
	}

	data := map[string]string{
		"Name":     name,
		"FuncName": toExportedCamel(name),
	}

	dir := filepath.Join(root, "internal", "modules", name)
	implPath := filepath.Join(dir, name+".go")
	testPath := filepath.Join(dir, name+"_test.go")

	return writePair(implPath, testPath, moduleImplTmpl, moduleTestTmpl, data, dryRun)
}

func writePair(implPath, testPath, implTmpl, testTmpl string, data any, dryRun bool) ([]string, error) {
	for _, p := range []string{implPath, testPath} {
		if _, err := os.Stat(p); err == nil {
			return nil, apperr.New(apperr.CategoryValidation, fmt.Sprintf("refusing to overwrite existing file %s", p))
		}
	}

	implSrc, err := renderGoTemplate(implTmpl, data)
	if err != nil {
		return nil, err
	}
	testSrc, err := renderGoTemplate(testTmpl, data)
	if err != nil {
		return nil, err
	}

	files := []string{implPath, testPath}
	if dryRun {
		return files, nil
	}

	if err := os.MkdirAll(filepath.Dir(implPath), 0o750); err != nil {
		return nil, err
	}
	if err := os.WriteFile(implPath, implSrc, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(testPath, testSrc, 0o600); err != nil {
		return nil, err
	}
	return files, nil
}

func renderGoTemplate(tmplStr string, data any) ([]byte, error) {
	t, err := template.New("scaffold").Parse(tmplStr)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, err
	}
	return format.Source(buf.Bytes())
}

func nextEventOrder(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 1, nil
		}
		return 0, err
	}
	maxOrder := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		base := strings.TrimSuffix(entry.Name(), ".go")
		if n, err := strconv.Atoi(base); err == nil && n > maxOrder {
			maxOrder = n
		}
	}
	return maxOrder + 1, nil
}

func supportedDisgoEventType(eventName string) (string, bool) {
	switch eventName {
	case "ready":
		return "*disgoevents.Ready", true
	case "message_create":
		return "*disgoevents.MessageCreate", true
	case "guild_member_join":
		return "*disgoevents.GuildMemberJoin", true
	default:
		return "", false
	}
}

func toExportedCamel(s string) string {
	parts := strings.Split(s, "_")
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

const commandImplTmpl = `package {{.Category}}

import (
	"github.com/disgoorg/disgo/discord"

	"github.com/maybeizen/astra/internal/framework/commands"
)

// {{.FuncName}} returns the /{{.Name}} command definition.
func {{.FuncName}}() commands.Command {
	return commands.Command{
		Name:        "{{.Name}}",
		Description: "Execute {{.Name}}.",
		Category:    commands.Category("{{.Category}}"),
		Data: discord.SlashCommandCreate{
			Name:        "{{.Name}}",
			Description: "Execute {{.Name}}.",
		},
		Config: commands.Config{
			Enabled: true,
		},
		Execute: execute{{.FuncName}},
	}
}

func execute{{.FuncName}}(ctx *commands.Context) error {
	return ctx.Responder.Reply(ctx.Context, "{{.Name}} executed.", ctx.Command.Config.Ephemeral)
}
`

const commandTestTmpl = `package {{.Category}}

import (
	"context"
	"testing"

	"github.com/disgoorg/disgo/discord"

	"github.com/maybeizen/astra/internal/framework/commands"
	platformdiscord "github.com/maybeizen/astra/internal/platform/discord"
)

type {{.Name}}FakeTransport struct {
	replies []discord.MessageCreate
}

func (f *{{.Name}}FakeTransport) CreateMessage(_ context.Context, msg discord.MessageCreate) error {
	f.replies = append(f.replies, msg)
	return nil
}

func (f *{{.Name}}FakeTransport) DeferCreateMessage(context.Context, bool) error { return nil }
func (f *{{.Name}}FakeTransport) UpdateOriginal(context.Context, discord.MessageUpdate) (*discord.Message, error) {
	return &discord.Message{}, nil
}
func (f *{{.Name}}FakeTransport) CreateFollowup(context.Context, discord.MessageCreate) (*discord.Message, error) {
	return &discord.Message{}, nil
}

func Test{{.FuncName}}(t *testing.T) {
	t.Parallel()

	cmd := {{.FuncName}}()
	if _, err := cmd.NormalizeAndValidate(); err != nil {
		t.Fatalf("NormalizeAndValidate() error: %v", err)
	}

	tr := &{{.Name}}FakeTransport{}
	err := cmd.Execute(&commands.Context{
		Context:   context.Background(),
		Command:   cmd,
		Responder: platformdiscord.NewResponseManager(tr),
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if len(tr.replies) != 1 {
		t.Fatalf("expected 1 reply, got %d", len(tr.replies))
	}
}
`

const eventImplTmpl = `package {{.Package}}

import (
	disgoevents "github.com/disgoorg/disgo/events"

	"github.com/maybeizen/astra/internal/framework/events"
)

// {{.FuncName}} handles the {{.EventName}} event at priority {{.Order}}.
func {{.FuncName}}() events.Handler[{{.EventType}}] {
	return events.Handler[{{.EventType}}]{
		Name:  "{{.EventName}}_{{printf "%03d" .Order}}",
		Event: "{{.EventName}}",
		Order: {{.Order}},
		Config: events.Config{
			Enabled:     true,
			ErrorPolicy: events.ErrorPolicyContinue,
		},
		Execute: func(ctx *events.Context[{{.EventType}}]) error {
			ctx.Logger.InfoContext(ctx.Context, "{{.EventName}} handler {{printf "%03d" .Order}} executed")
			return nil
		},
	}
}
`

const eventTestTmpl = `package {{.Package}}

import (
	"context"
	"log/slog"
	"testing"

	disgoevents "github.com/disgoorg/disgo/events"

	"github.com/maybeizen/astra/internal/framework/events"
)

func Test{{.FuncName}}(t *testing.T) {
	t.Parallel()

	h := {{.FuncName}}()
	err := h.Execute(&events.Context[{{.EventType}}]{
		Context: context.Background(),
		Name:    h.Name,
		EventID: h.Event,
		Order:   h.Order,
		Logger:  slog.Default(),
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
}
`

const middlewareImplTmpl = `package {{.Scope}}

import (
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/middleware"
)

// {{.FuncName}} returns the {{.ID}} middleware registration.
func {{.FuncName}}() middleware.Registration {
	return middleware.Registration{
		ID:    "{{.ID}}",
		Scope: {{.ScopeConst}},
		{{- if eq .Scope "category"}}
		Category: commands.Category("{{.Target}}"),
		{{- end}}
		Priority: 10,
		Handler: middleware.Func{
			MiddlewareName: "{{.ID}}",
			Fn: func(_ *commands.Context) error {
				return nil
			},
		},
	}
}
`

const middlewareTestTmpl = `package {{.Scope}}

import (
	"context"
	"testing"

	"github.com/maybeizen/astra/internal/framework/commands"
)

func Test{{.FuncName}}(t *testing.T) {
	t.Parallel()

	reg := {{.FuncName}}()
	if err := reg.Validate(); err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if err := reg.Handler.Validate(&commands.Context{Context: context.Background()}); err != nil {
		t.Fatalf("Handler.Validate() error: %v", err)
	}
}
`

const moduleImplTmpl = `package {{.Name}}

import (
	"context"

	"github.com/disgoorg/disgo/gateway"

	"github.com/maybeizen/astra/internal/framework/modules"
)

type module struct{}

// {{.FuncName}} constructs the {{.Name}} feature module.
func {{.FuncName}}() modules.Module {
	return &module{}
}

func (*module) ID() string { return "{{.Name}}" }

func (*module) Metadata() modules.Metadata {
	return modules.Metadata{
		Name:        "{{.FuncName}}",
		Description: "{{.Name}} feature module.",
		Version:     "0.1.0",
	}
}

func (*module) Dependencies() []string   { return nil }
func (*module) Intents() gateway.Intents { return gateway.IntentsNone }
func (*module) Init(context.Context) error     { return nil }
func (*module) Shutdown(context.Context) error { return nil }
`

const moduleTestTmpl = `package {{.Name}}

import (
	"context"
	"testing"
)

func Test{{.FuncName}}(t *testing.T) {
	t.Parallel()

	m := {{.FuncName}}()
	if m.ID() != "{{.Name}}" || m.Metadata().Name == "" {
		t.Fatalf("unexpected module metadata: %+v", m.Metadata())
	}
	_ = m.Dependencies()
	_ = m.Intents()
	if err := m.Init(context.Background()); err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	if err := m.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}
}
`
