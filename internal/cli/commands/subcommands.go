package commands

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/cli/coverage"
	"github.com/maybeizen/astra/internal/cli/generator"
	"github.com/maybeizen/astra/internal/cli/runner"
	"github.com/maybeizen/astra/internal/cli/templates"
	"github.com/maybeizen/astra/internal/config"
)

var (
	execLookPath = exec.LookPath
	removeAll    = os.RemoveAll
)

func binaryExt(goos string) string {
	if goos == "windows" {
		return ".exe"
	}
	return ""
}

func defaultCommands(app *App) []Command {
	return []Command{
		{
			Name:    "help",
			Summary: "Display CLI usage and available commands",
			Run: func(_ context.Context, env *Env, _ []string) error {
				app.printHelp(env.Stdout)
				return nil
			},
		},
		{
			Name:    "version",
			Summary: "Print astra-cli and Go toolchain versions",
			Run: func(_ context.Context, env *Env, _ []string) error {
				_, _ = fmt.Fprintf(env.Stdout, "astra-cli %s (%s %s/%s)\n", Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
				return nil
			},
		},
		{
			Name:    "doctor",
			Summary: "Verify local Go development environment and tools",
			Run:     runDoctor,
		},
		{
			Name:    "build",
			Summary: "Build bot and/or CLI binaries (--target bot|cli|all, --parallel)",
			Run:     runBuild,
		},
		{
			Name:    "run",
			Summary: "Run Astra bot locally via go run ./cmd/astra",
			Run:     runBot,
		},
		{
			Name:    "test",
			Summary: "Run tests (--race, --coverage, --html, --parallel, --package)",
			Run:     runTest,
		},
		{
			Name:    "lint",
			Summary: "Run golangci-lint static analysis",
			Run:     runLint,
		},
		{
			Name:    "fmt",
			Summary: "Format Go source files (--check for non-mutating check)",
			Run:     runFmt,
		},
		{
			Name:    "vet",
			Summary: "Run go vet across all packages",
			Run: func(ctx context.Context, env *Env, _ []string) error {
				return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", "vet", "./...")
			},
		},
		{
			Name:    "security",
			Summary: "Run govulncheck vulnerability analysis",
			Run:     runSecurity,
		},
		{
			Name:    "check",
			Summary: "Run full local verification suite (fmt, generate, vet, lint, race, 100% coverage, security)",
			Run:     runCheck,
		},
		{
			Name:    "generate",
			Summary: "Generate compile-time registration manifest (--check for freshness)",
			Run:     runGenerate,
		},
		{
			Name:    "new",
			Summary: "Scaffold a new command, event, middleware, or module",
			Run:     runNew,
		},
		{
			Name:    "registry",
			Summary: "Inspect or validate discovered registrations (list | validate)",
			Run:     runRegistry,
		},
		{
			Name:    "commands",
			Summary: "List local commands or synchronize commands with Discord",
			Run:     runCommands,
		},
		{
			Name:    "config",
			Summary: "Validate application configuration without connecting to Discord",
			Run:     runConfig,
		},
		{
			Name:    "clean",
			Summary: "Remove generated binaries and temporary coverage artifacts",
			Run:     runClean,
		},
	}
}

func runDoctor(_ context.Context, env *Env, _ []string) error {
	_, _ = fmt.Fprintf(env.Stdout, "Project root: %s\n", env.Root)
	_, _ = fmt.Fprintf(env.Stdout, "Go runtime:   %s (%s/%s)\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	tools := []string{"go", "git", "golangci-lint", "govulncheck", "goimports"}
	for _, tool := range tools {
		path, err := env.LookPath(tool)
		if err != nil {
			_, _ = fmt.Fprintf(env.Stdout, "  [missing] %-14s\n", tool)
			continue
		}
		_, _ = fmt.Fprintf(env.Stdout, "  [ok]      %-14s %s\n", tool, path)
	}
	return nil
}

func runBuild(ctx context.Context, env *Env, args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	target := fs.String("target", "all", "build target: bot, cli, or all")
	parallel := fs.Bool("parallel", false, "build targets in parallel")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ext := binaryExt(runtime.GOOS)

	botTask := runner.Task{
		Name: "build:bot",
		Run: func(ctx context.Context) error {
			return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", "build", "-o", filepath.Join("bin", "astra"+ext), "./cmd/astra")
		},
	}
	cliTask := runner.Task{
		Name: "build:cli",
		Run: func(ctx context.Context) error {
			return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", "build", "-o", filepath.Join("bin", "astra-cli"+ext), "./cmd/astra-cli")
		},
	}

	var tasks []runner.Task
	switch *target {
	case "bot":
		tasks = []runner.Task{botTask}
	case "cli":
		tasks = []runner.Task{cliTask}
	case "all":
		tasks = []runner.Task{botTask, cliTask}
	default:
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("invalid build target %q: must be bot, cli, or all", *target))
	}

	var err error
	if *parallel && len(tasks) > 1 {
		_, err = runner.RunParallel(ctx, 2, tasks)
	} else {
		_, err = runner.RunSequential(ctx, tasks)
	}
	return err
}

func runBot(ctx context.Context, env *Env, args []string) error {
	cmdArgs := append([]string{"run", "./cmd/astra"}, args...)
	return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", cmdArgs...)
}

func runTest(ctx context.Context, env *Env, args []string) error {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	race := fs.Bool("race", false, "enable Go race detector")
	cov := fs.Bool("coverage", false, "enforce strict 100% statement coverage")
	html := fs.Bool("html", false, "generate coverage.html when --coverage is set")
	parallel := fs.Bool("parallel", false, "run test packages with explicit parallelism")
	pkg := fs.String("package", "./...", "target Go package pattern")
	if err := fs.Parse(args); err != nil {
		return err
	}

	testArgs := []string{"test"}
	if *race {
		testArgs = append(testArgs, "-race")
	}
	if *parallel {
		testArgs = append(testArgs, "-parallel", "4")
	}

	profilePath := filepath.Join(env.Root, "coverage.out")
	if *cov {
		testArgs = append(testArgs, "-covermode=atomic", "-coverpkg=./...", "-coverprofile="+profilePath)
	}
	testArgs = append(testArgs, *pkg)

	if err := env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", testArgs...); err != nil {
		return err
	}

	if !*cov {
		return nil
	}

	var pkgBuf bytes.Buffer
	if err := env.Exec(ctx, env.Root, &pkgBuf, env.Stderr, "go", "list", *pkg); err != nil {
		return err
	}
	var expectedPkgs []string
	for _, line := range strings.Split(strings.TrimSpace(pkgBuf.String()), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			expectedPkgs = append(expectedPkgs, trimmed)
		}
	}

	report, err := coverage.AnalyzeFile(profilePath, expectedPkgs)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(env.Stdout, "Statement coverage: %d/%d (%.2f%%)\n", report.CoveredStatements, report.TotalStatements, report.Percentage())

	if *html {
		htmlPath := filepath.Join(env.Root, "coverage.html")
		if err := env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", "tool", "cover", "-html="+profilePath, "-o", htmlPath); err != nil {
			return err
		}
	}

	if !report.Satisfied() {
		for _, pkgName := range report.MissingPackages {
			_, _ = fmt.Fprintf(env.Stderr, "MISSING PACKAGE FROM COVERAGE: %s\n", pkgName)
		}
		for _, block := range report.Uncovered {
			_, _ = fmt.Fprintf(env.Stderr, "UNCOVERED: %s:%d-%d (%d statements)\n", block.File, block.StartLine, block.EndLine, block.Statements)
		}
		return apperr.New(
			apperr.CategoryValidation,
			fmt.Sprintf("strict 100%% statement coverage failed: %d/%d statements covered", report.CoveredStatements, report.TotalStatements),
		)
	}
	return nil
}

func runLint(ctx context.Context, env *Env, _ []string) error {
	bin, err := env.LookPath("golangci-lint")
	if err != nil {
		return apperr.Wrap(apperr.CategoryConfig, "golangci-lint is required", err)
	}
	return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, bin, "run", "./...")
}

func runFmt(ctx context.Context, env *Env, args []string) error {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	check := fs.Bool("check", false, "verify formatting without modifying files")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *check {
		var out bytes.Buffer
		if err := env.Exec(ctx, env.Root, &out, env.Stderr, "gofmt", "-l", "."); err != nil {
			return err
		}
		if unformatted := strings.TrimSpace(out.String()); unformatted != "" {
			_, _ = fmt.Fprintf(env.Stderr, "Unformatted Go files:\n%s\n", unformatted)
			return apperr.New(apperr.CategoryValidation, "formatting check failed; run 'astra-cli fmt'")
		}
		return nil
	}

	return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "gofmt", "-w", ".")
}

func runSecurity(ctx context.Context, env *Env, _ []string) error {
	bin, err := env.LookPath("govulncheck")
	if err != nil {
		return apperr.Wrap(apperr.CategoryConfig, "govulncheck is required", err)
	}
	return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, bin, "./...")
}

func runCheck(ctx context.Context, env *Env, _ []string) error {
	tasks := []runner.Task{
		{Name: "fmt:check", Run: func(ctx context.Context) error { return runFmt(ctx, env, []string{"--check"}) }},
		{Name: "generate:check", Run: func(ctx context.Context) error { return runGenerate(ctx, env, []string{"--check"}) }},
		{Name: "vet", Run: func(ctx context.Context) error {
			return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", "vet", "./...")
		}},
		{Name: "lint", Run: func(ctx context.Context) error { return runLint(ctx, env, nil) }},
		{Name: "test:race+coverage", Run: func(ctx context.Context) error {
			return runTest(ctx, env, []string{"--race", "--coverage"})
		}},
		{Name: "security", Run: func(ctx context.Context) error { return runSecurity(ctx, env, nil) }},
	}
	_, err := runner.RunSequential(ctx, tasks)
	return err
}

func runGenerate(_ context.Context, env *Env, args []string) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	check := fs.Bool("check", false, "verify generated registry is up to date without modifying files")
	if err := fs.Parse(args); err != nil {
		return err
	}

	changed, manifest, err := generator.Generate(env.Root, *check)
	if err != nil {
		return err
	}
	if *check {
		_, _ = fmt.Fprintln(env.Stdout, "Generated registry is up to date.")
		return nil
	}
	_, _ = fmt.Fprintf(
		env.Stdout,
		"Generated %s (changed=%t, commands=%d, events=%d, middleware=%d, modules=%d)\n",
		generator.GeneratedRelativePath,
		changed,
		len(manifest.Commands),
		len(manifest.Events),
		len(manifest.Middleware),
		len(manifest.Modules),
	)
	return nil
}

func runNew(_ context.Context, env *Env, args []string) error {
	if len(args) == 0 {
		return apperr.New(apperr.CategoryValidation, "usage: astra-cli new <command|event|middleware|module> ...")
	}

	kind := args[0]
	restArgs := args[1:]
	var (
		files  []string
		dryRun bool
		err    error
	)

	switch kind {
	case "command":
		pos, dr, parseErr := parseNewCommonFlags("new command", restArgs, env.Stderr)
		if parseErr != nil {
			return parseErr
		}
		if len(pos) != 2 {
			return apperr.New(apperr.CategoryValidation, "usage: astra-cli new command <category> <name> [--dry-run]")
		}
		dryRun = dr
		files, err = templates.ScaffoldCommand(env.Root, pos[0], pos[1], dryRun)
	case "event":
		fs := flag.NewFlagSet("new event", flag.ContinueOnError)
		fs.SetOutput(env.Stderr)
		order := fs.Int("order", 0, "explicit numeric event priority (defaults to next available)")
		dr := fs.Bool("dry-run", false, "preview generated files without writing")
		pos, parseErr := parseFlagsAnywhere(fs, restArgs)
		if parseErr != nil {
			return parseErr
		}
		if len(pos) != 1 {
			return apperr.New(apperr.CategoryValidation, "usage: astra-cli new event <event-name> [--order <n>] [--dry-run]")
		}
		dryRun = *dr
		files, err = templates.ScaffoldEvent(env.Root, pos[0], *order, dryRun)
	case "middleware":
		fs := flag.NewFlagSet("new middleware", flag.ContinueOnError)
		fs.SetOutput(env.Stderr)
		target := fs.String("target", "", "target category for category-scoped middleware")
		dr := fs.Bool("dry-run", false, "preview generated files without writing")
		pos, parseErr := parseFlagsAnywhere(fs, restArgs)
		if parseErr != nil {
			return parseErr
		}
		if len(pos) != 2 {
			return apperr.New(apperr.CategoryValidation, "usage: astra-cli new middleware <scope> <name> [--target <category>] [--dry-run]")
		}
		dryRun = *dr
		files, err = templates.ScaffoldMiddleware(env.Root, pos[0], pos[1], *target, dryRun)
	case "module":
		pos, dr, parseErr := parseNewCommonFlags("new module", restArgs, env.Stderr)
		if parseErr != nil {
			return parseErr
		}
		if len(pos) != 1 {
			return apperr.New(apperr.CategoryValidation, "usage: astra-cli new module <name> [--dry-run]")
		}
		dryRun = dr
		files, err = templates.ScaffoldModule(env.Root, pos[0], dryRun)
	default:
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("unknown scaffold target %q", kind))
	}

	if err != nil {
		return err
	}
	prefix := "Created"
	if dryRun {
		prefix = "[dry-run] Would create"
	}
	for _, f := range files {
		_, _ = fmt.Fprintf(env.Stdout, "%s %s\n", prefix, f)
	}
	if !dryRun {
		if _, _, genErr := generator.Generate(env.Root, false); genErr != nil {
			return genErr
		}
		_, _ = fmt.Fprintf(env.Stdout, "Updated %s\n", generator.GeneratedRelativePath)
	}
	return nil
}

func parseNewCommonFlags(name string, args []string, errOut io.Writer) ([]string, bool, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(errOut)
	dr := fs.Bool("dry-run", false, "preview without writing")
	pos, err := parseFlagsAnywhere(fs, args)
	return pos, *dr, err
}

// parseFlagsAnywhere separates flags from positional arguments so flags may appear after positional args.
func parseFlagsAnywhere(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, posArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			flagArgs = append(flagArgs, arg)
			if !strings.Contains(arg, "=") && i+1 < len(args) {
				f := fs.Lookup(strings.TrimLeft(arg, "-"))
				if f != nil {
					if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
						i++
						flagArgs = append(flagArgs, args[i])
					}
				}
			}
		} else {
			posArgs = append(posArgs, arg)
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	return posArgs, nil
}

func runRegistry(_ context.Context, env *Env, args []string) error {
	if len(args) != 1 {
		return apperr.New(apperr.CategoryValidation, "usage: astra-cli registry <list|validate>")
	}
	manifest, err := generator.Discover(env.Root)
	if err != nil {
		return err
	}

	switch args[0] {
	case "list":
		_, _ = fmt.Fprintf(env.Stdout, "Commands (%d):\n", len(manifest.Commands))
		for _, c := range manifest.Commands {
			_, _ = fmt.Fprintf(env.Stdout, "  - [%s] %s (%s)\n", c.Category, c.FuncName, c.File)
		}
		_, _ = fmt.Fprintf(env.Stdout, "Events (%d):\n", len(manifest.Events))
		for _, e := range manifest.Events {
			_, _ = fmt.Fprintf(env.Stdout, "  - [%s #%03d] %s (%s)\n", e.EventName, e.Order, e.FuncName, e.File)
		}
		_, _ = fmt.Fprintf(env.Stdout, "Middleware (%d):\n", len(manifest.Middleware))
		for _, mw := range manifest.Middleware {
			_, _ = fmt.Fprintf(env.Stdout, "  - [%s] %s (%s)\n", mw.Scope, mw.FuncName, mw.File)
		}
		_, _ = fmt.Fprintf(env.Stdout, "Modules (%d):\n", len(manifest.Modules))
		for _, mod := range manifest.Modules {
			_, _ = fmt.Fprintf(env.Stdout, "  - %s (%s)\n", mod.Name, mod.File)
		}
		return nil
	case "validate":
		_, _, err := generator.Generate(env.Root, true)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(env.Stdout, "Registry discovery and generated manifest are valid.")
		return nil
	default:
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("unknown registry subcommand %q", args[0]))
	}
}

func runCommands(ctx context.Context, env *Env, args []string) error {
	if len(args) == 0 {
		return apperr.New(apperr.CategoryValidation, "usage: astra-cli commands <list|sync>")
	}
	switch args[0] {
	case "list":
		manifest, err := generator.Discover(env.Root)
		if err != nil {
			return err
		}
		for _, c := range manifest.Commands {
			_, _ = fmt.Fprintf(env.Stdout, "%s/%s (%s)\n", c.Category, c.FuncName, c.File)
		}
		return nil
	case "sync":
		fs := flag.NewFlagSet("commands sync", flag.ContinueOnError)
		fs.SetOutput(env.Stderr)
		guildID := fs.String("guild", "", "target Discord guild ID for guild-scoped sync")
		global := fs.Bool("global", false, "synchronize commands globally")
		dryRun := fs.Bool("dry-run", false, "preview synchronization changes without applying")
		yes := fs.Bool("yes", false, "confirm destructive or global synchronization")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if (*guildID == "" && !*global) || (*guildID != "" && *global) {
			return apperr.New(apperr.CategoryValidation, "specify exactly one of --guild <id> or --global")
		}
		botArgs := []string{"run", "./cmd/astra", "--sync"}
		if *guildID != "" {
			botArgs = append(botArgs, "--sync-guild", *guildID)
		}
		if *global {
			botArgs = append(botArgs, "--sync-global")
		}
		if *dryRun {
			botArgs = append(botArgs, "--dry-run")
		}
		if *yes {
			botArgs = append(botArgs, "--yes")
		}
		return env.Exec(ctx, env.Root, env.Stdout, env.Stderr, "go", botArgs...)
	default:
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("unknown commands subcommand %q", args[0]))
	}
}

func runConfig(_ context.Context, env *Env, args []string) error {
	if len(args) != 1 || args[0] != "validate" {
		return apperr.New(apperr.CategoryValidation, "usage: astra-cli config validate")
	}
	cfg, err := config.Load(config.WithDotEnvPath(filepath.Join(env.Root, ".env")))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(env.Stdout, "Configuration valid (env=%s, app_id=%s, log_level=%s)\n", cfg.Environment, cfg.DiscordApplicationID, cfg.LogLevel)
	return nil
}

func runClean(_ context.Context, env *Env, _ []string) error {
	targets := []string{
		filepath.Join(env.Root, "bin"),
		filepath.Join(env.Root, "coverage.out"),
		filepath.Join(env.Root, "coverage.html"),
	}
	for _, target := range targets {
		if err := removeAll(target); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintln(env.Stdout, "Cleaned build and coverage artifacts.")
	return nil
}
