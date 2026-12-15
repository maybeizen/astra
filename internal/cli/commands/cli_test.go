package commands

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/maybeizen/astra/internal/cli/generator"
)

type recordedCall struct {
	name string
	args []string
}

func newTestEnv(t *testing.T, execFn func(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error) (*Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	root := t.TempDir()
	env := &Env{
		Root:   root,
		Stdout: &stdout,
		Stderr: &stderr,
		Exec:   execFn,
		LookPath: func(file string) (string, error) {
			return "/usr/bin/" + file, nil
		},
	}
	return env, &stdout, &stderr
}

func TestCLIHelpVersionDoctorCleanAndGlobalFlags(t *testing.T) {
	t.Parallel()

	app := NewApp()
	env, out, _ := newTestEnv(t, nil)

	// No args prints help.
	if err := app.Execute(context.Background(), env, nil); err != nil || !strings.Contains(out.String(), "Astra Developer CLI") {
		t.Fatalf("empty args failed: %v %q", err, out.String())
	}
	out.Reset()

	// --help, --verbose, --no-color, help, version.
	if err := app.Execute(context.Background(), env, []string{"--verbose", "--no-color", "--help"}); err != nil {
		t.Fatalf("--help failed: %v", err)
	}
	if err := app.Execute(context.Background(), env, []string{"help"}); err != nil {
		t.Fatalf("help failed: %v", err)
	}
	if err := app.Execute(context.Background(), env, []string{"version"}); err != nil || !strings.Contains(out.String(), Version) {
		t.Fatalf("version failed: %v %q", err, out.String())
	}

	// Unknown global flag and unknown command.
	if err := app.Execute(context.Background(), env, []string{"--bogus"}); err == nil {
		t.Fatalf("expected unknown global flag error")
	}
	if err := app.Execute(context.Background(), env, []string{"unknown_cmd"}); err == nil {
		t.Fatalf("expected unknown command error")
	}

	// Doctor with one missing tool.
	env.LookPath = func(file string) (string, error) {
		if file == "git" {
			return "", errors.New("not found")
		}
		return "/bin/" + file, nil
	}
	out.Reset()
	if err := app.Execute(context.Background(), env, []string{"doctor"}); err != nil || !strings.Contains(out.String(), "[missing]") {
		t.Fatalf("doctor failed: %v %q", err, out.String())
	}

	// Clean removes bin and coverage files.
	_ = os.MkdirAll(filepath.Join(env.Root, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(env.Root, "coverage.out"), []byte("x"), 0o600)
	if err := app.Execute(context.Background(), env, []string{"clean"}); err != nil {
		t.Fatalf("clean failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.Root, "bin")); !os.IsNotExist(err) {
		t.Fatalf("expected bin to be removed")
	}

	// Default LookPath finds go and returns error for nonexistent binary.
	if _, err := lookPathWithGoBin("go"); err != nil {
		t.Fatalf("lookPathWithGoBin(go) error: %v", err)
	}
	if _, err := lookPathWithGoBin("definitely_not_a_real_binary_xyz"); err == nil {
		t.Fatalf("expected error for missing binary")
	}
}

func TestCLIBuildRunFmtVetLintSecurityTestAndCheck(t *testing.T) {
	t.Parallel()

	app := NewApp()
	var callsMu sync.Mutex
	var calls []recordedCall
	var fakeEnv *Env
	fakeEnv, _, _ = newTestEnv(t, func(_ context.Context, dir string, stdout, _ io.Writer, name string, args ...string) error {
		callsMu.Lock()
		calls = append(calls, recordedCall{name: name, args: args})
		callsMu.Unlock()
		if name == "go" && len(args) > 0 && args[0] == "test" {
			// Write a 100% covered profile for --coverage tests.
			_ = os.WriteFile(filepath.Join(dir, "coverage.out"), []byte("mode: atomic\ngithub.com/maybeizen/astra/internal/a/a.go:1.1,2.2 2 1\n"), 0o600)
		}
		if name == "go" && len(args) > 0 && args[0] == "list" {
			_, _ = io.WriteString(stdout, "github.com/maybeizen/astra/internal/a\n")
		}
		return nil
	})
	// Generate empty registry so generate --check passes in runCheck.
	_, _, _ = generator.Generate(fakeEnv.Root, false)

	for _, argv := range [][]string{
		{"build", "--target", "bot"},
		{"build", "--target", "cli"},
		{"build", "--target", "all", "--parallel"},
		{"run"},
		{"vet"},
		{"fmt"},
		{"fmt", "--check"},
		{"lint"},
		{"security"},
		{"test", "--race", "--parallel"},
		{"test", "--coverage", "--html"},
		{"check"},
	} {
		if err := app.Execute(context.Background(), fakeEnv, argv); err != nil {
			t.Fatalf("Execute(%v) error: %v", argv, err)
		}
	}
	if len(calls) == 0 {
		t.Fatalf("expected recorded exec calls")
	}

	// Invalid build target and flag parse errors.
	if err := app.Execute(context.Background(), fakeEnv, []string{"build", "--target", "invalid"}); err == nil {
		t.Fatalf("expected invalid build target error")
	}
	if err := app.Execute(context.Background(), fakeEnv, []string{"build", "--bad-flag"}); err == nil {
		t.Fatalf("expected build flag error")
	}
	if err := app.Execute(context.Background(), fakeEnv, []string{"test", "--bad-flag"}); err == nil {
		t.Fatalf("expected test flag error")
	}
	if err := app.Execute(context.Background(), fakeEnv, []string{"fmt", "--bad-flag"}); err == nil {
		t.Fatalf("expected fmt flag error")
	}

	// fmt --check detects unformatted output.
	envUnfmt, _, _ := newTestEnv(t, func(_ context.Context, _ string, stdout, _ io.Writer, _ string, _ ...string) error {
		_, _ = io.WriteString(stdout, "bad.go\n")
		return nil
	})
	if err := app.Execute(context.Background(), envUnfmt, []string{"fmt", "--check"}); err == nil {
		t.Fatalf("expected fmt --check failure")
	}

	// test --coverage fails when statements are uncovered or package missing.
	envLowCov, _, _ := newTestEnv(t, func(_ context.Context, dir string, stdout, _ io.Writer, name string, args ...string) error {
		if name == "go" && len(args) > 0 && args[0] == "test" {
			_ = os.WriteFile(filepath.Join(dir, "coverage.out"), []byte("mode: atomic\ngithub.com/maybeizen/astra/internal/a/a.go:1.1,2.2 2 0\n"), 0o600)
		}
		if name == "go" && len(args) > 0 && args[0] == "list" {
			_, _ = io.WriteString(stdout, "github.com/maybeizen/astra/internal/a\ngithub.com/maybeizen/astra/internal/missing\n")
		}
		return nil
	})
	if err := app.Execute(context.Background(), envLowCov, []string{"test", "--coverage"}); err == nil {
		t.Fatalf("expected strict coverage failure")
	}

	// Missing lint / security binaries fail cleanly.
	envNoTools, _, _ := newTestEnv(t, nil)
	envNoTools.LookPath = func(string) (string, error) { return "", errors.New("missing") }
	if err := app.Execute(context.Background(), envNoTools, []string{"lint"}); err == nil {
		t.Fatalf("expected missing golangci-lint error")
	}
	if err := app.Execute(context.Background(), envNoTools, []string{"security"}); err == nil {
		t.Fatalf("expected missing govulncheck error")
	}
}

func TestCLINewGenerateRegistryCommandsAndConfig(t *testing.T) {
	t.Parallel()

	app := NewApp()
	env, out, _ := newTestEnv(t, func(context.Context, string, io.Writer, io.Writer, string, ...string) error {
		return nil
	})

	// Scaffold all four component types + dry-run.
	for _, argv := range [][]string{
		{"new", "command", "general", "ping", "--dry-run"},
		{"new", "command", "general", "ping"},
		{"new", "event", "ready", "--order", "10"},
		{"new", "middleware", "category", "guard", "--target", "general"},
		{"new", "module", "core"},
		{"generate"},
		{"generate", "--check"},
		{"registry", "list"},
		{"registry", "validate"},
		{"commands", "list"},
		{"commands", "sync", "--guild", "12345", "--dry-run"},
		{"commands", "sync", "--global", "--yes"},
	} {
		if err := app.Execute(context.Background(), env, argv); err != nil {
			t.Fatalf("Execute(%v) error: %v", argv, err)
		}
	}
	if !strings.Contains(out.String(), "general/Ping") {
		t.Fatalf("expected commands list output, got %q", out.String())
	}

	// Validation errors for new / registry / commands / generate / config.
	badCases := [][]string{
		{"generate", "--bad-flag"},
		{"new"},
		{"new", "unknown"},
		{"new", "command", "only_one"},
		{"new", "command", "--bad-flag"},
		{"new", "event"},
		{"new", "event", "--bad-flag"},
		{"new", "middleware", "only_one"},
		{"new", "middleware", "--bad-flag"},
		{"new", "module"},
		{"new", "module", "--bad-flag"},
		{"registry"},
		{"registry", "bad"},
		{"commands"},
		{"commands", "bad"},
		{"commands", "sync"},
		{"commands", "sync", "--guild", "1", "--global"},
		{"commands", "sync", "--bad-flag"},
		{"config"},
		{"config", "bad"},
	}
	for _, argv := range badCases {
		if err := app.Execute(context.Background(), env, argv); err == nil {
			t.Fatalf("Execute(%v): expected error", argv)
		}
	}

	// config validate with valid .env in temp root, then invalid .env.
	_ = os.WriteFile(filepath.Join(env.Root, ".env"), []byte("DISCORD_TOKEN=tok\nDISCORD_APPLICATION_ID=12345\n"), 0o600)
	if err := app.Execute(context.Background(), env, []string{"config", "validate"}); err != nil {
		t.Fatalf("config validate error: %v", err)
	}
	_ = os.WriteFile(filepath.Join(env.Root, ".env"), []byte("DISCORD_TOKEN=\n"), 0o600)
	if err := app.Execute(context.Background(), env, []string{"config", "validate"}); err == nil {
		t.Fatalf("expected invalid config error")
	}
}

func TestCLIErrorBranchesAndDefaults(t *testing.T) {
	app := NewApp()

	// Default Env fields (nil Stdout/Stderr/Exec/LookPath) + NO_COLOR + auto project root discovery.
	t.Setenv("NO_COLOR", "1")
	defaultEnv := &Env{}
	if err := app.Execute(context.Background(), defaultEnv, []string{"doctor"}); err != nil {
		t.Fatalf("doctor with default Env error: %v", err)
	}
	if !defaultEnv.NoColor || defaultEnv.Root == "" {
		t.Fatalf("expected NoColor=true and discovered Root, got %+v", defaultEnv)
	}

	// getwd error and FindProjectRoot error.
	origGetwd := getwd
	getwd = func() (string, error) { return "", errors.New("wd fail") }
	if err := app.Execute(context.Background(), &Env{Stdout: io.Discard, Stderr: io.Discard}, []string{"doctor"}); err == nil {
		t.Fatalf("expected getwd error")
	}
	getwd = func() (string, error) { return t.TempDir(), nil }
	if err := app.Execute(context.Background(), &Env{Stdout: io.Discard, Stderr: io.Discard}, []string{"doctor"}); err == nil {
		t.Fatalf("expected FindProjectRoot error")
	}
	getwd = origGetwd

	// lookPathWithGoBin hits ~/go/bin fallback.
	fakeHome := t.TempDir()
	fakeBinDir := filepath.Join(fakeHome, "go", "bin")
	_ = os.MkdirAll(fakeBinDir, 0o755)
	_ = os.WriteFile(filepath.Join(fakeBinDir, "custom_tool_xyz"), []byte(""), 0o700)
	origHome := userHomeDir
	userHomeDir = func() (string, error) { return fakeHome, nil }
	if p, err := lookPathWithGoBin("custom_tool_xyz"); err != nil || !strings.HasSuffix(p, "custom_tool_xyz") {
		t.Fatalf("expected ~/go/bin fallback, got %q %v", p, err)
	}
	userHomeDir = origHome

	// binaryExt for windows.
	if binaryExt("windows") != ".exe" || binaryExt("linux") != "" {
		t.Fatalf("unexpected binaryExt")
	}

	// Error branches for test, fmt, generate, new, registry, commands, clean.
	envExecFail, _, _ := newTestEnv(t, func(context.Context, string, io.Writer, io.Writer, string, ...string) error {
		return errors.New("exec fail")
	})
	if err := app.Execute(context.Background(), envExecFail, []string{"test"}); err == nil {
		t.Fatalf("expected go test error")
	}
	if err := app.Execute(context.Background(), envExecFail, []string{"fmt", "--check"}); err == nil {
		t.Fatalf("expected gofmt error")
	}

	// go list failure, coverage.AnalyzeFile failure, and cover -html failure.
	envListFail, _, _ := newTestEnv(t, func(_ context.Context, _ string, _ io.Writer, _ io.Writer, _ string, args ...string) error {
		if len(args) > 0 && args[0] == "list" {
			return errors.New("list fail")
		}
		return nil
	})
	if err := app.Execute(context.Background(), envListFail, []string{"test", "--coverage"}); err == nil {
		t.Fatalf("expected go list error")
	}

	envNoProfile, _, _ := newTestEnv(t, func(context.Context, string, io.Writer, io.Writer, string, ...string) error {
		return nil
	})
	if err := app.Execute(context.Background(), envNoProfile, []string{"test", "--coverage"}); err == nil {
		t.Fatalf("expected missing coverage.out error")
	}

	envHTMLFail, _, _ := newTestEnv(t, func(_ context.Context, dir string, stdout, _ io.Writer, _ string, args ...string) error {
		if len(args) > 0 && args[0] == "test" {
			_ = os.WriteFile(filepath.Join(dir, "coverage.out"), []byte("mode: atomic\ngithub.com/maybeizen/astra/internal/a/a.go:1.1,2.2 1 1\n"), 0o600)
		}
		if len(args) > 0 && args[0] == "list" {
			_, _ = io.WriteString(stdout, "github.com/maybeizen/astra/internal/a\n")
		}
		if len(args) > 0 && args[0] == "tool" {
			return errors.New("html fail")
		}
		return nil
	})
	if err := app.Execute(context.Background(), envHTMLFail, []string{"test", "--coverage", "--html"}); err == nil {
		t.Fatalf("expected html cover error")
	}

	// generate --check failure, registry discover/validate failure, commands discover failure, new scaffold/generate failure.
	envBroken, _, _ := newTestEnv(t, nil)
	if err := app.Execute(context.Background(), envBroken, []string{"generate", "--check"}); err == nil {
		t.Fatalf("expected stale generate --check error")
	}
	if err := app.Execute(context.Background(), envBroken, []string{"registry", "validate"}); err == nil {
		t.Fatalf("expected stale registry validate error")
	}
	_ = os.MkdirAll(filepath.Join(envBroken.Root, "internal", "commands", "general"), 0o755)
	_ = os.WriteFile(filepath.Join(envBroken.Root, "internal", "commands", "general", "bad.go"), []byte("invalid go"), 0o600)
	if err := app.Execute(context.Background(), envBroken, []string{"registry", "list"}); err == nil {
		t.Fatalf("expected registry list discover error")
	}
	if err := app.Execute(context.Background(), envBroken, []string{"commands", "list"}); err == nil {
		t.Fatalf("expected commands list discover error")
	}
	if err := app.Execute(context.Background(), envBroken, []string{"new", "command", "general", "valid"}); err == nil {
		t.Fatalf("expected post-scaffold generate error when broken file exists")
	}
	if err := app.Execute(context.Background(), envBroken, []string{"new", "command", "../bad", "x"}); err == nil {
		t.Fatalf("expected scaffold validation error")
	}

	// clean removeAll error.
	origRemoveAll := removeAll
	removeAll = func(string) error { return errors.New("rm fail") }
	defer func() { removeAll = origRemoveAll }()
	if err := app.Execute(context.Background(), envBroken, []string{"clean"}); err == nil {
		t.Fatalf("expected clean removeAll error")
	}
}
