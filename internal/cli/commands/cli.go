// Package commands implements Astra's modular developer CLI subcommand router and commands.
package commands

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/cli/runner"
)

// Version is the current astra-cli version.
const Version = "0.1.0-dev"

// Env carries runtime dependencies for CLI subcommands, enabling deterministic testing.
type Env struct {
	Root     string
	Stdout   io.Writer
	Stderr   io.Writer
	NoColor  bool
	Verbose  bool
	Exec     runner.ExecFunc
	LookPath func(file string) (string, error)
}

// Command defines a modular CLI subcommand.
type Command struct {
	Name    string
	Summary string
	Usage   string
	Run     func(ctx context.Context, env *Env, args []string) error
}

// App is the top-level CLI dispatcher.
type App struct {
	commands map[string]Command
}

// NewApp creates an App populated with all built-in Astra CLI subcommands.
func NewApp() *App {
	a := &App{
		commands: make(map[string]Command),
	}
	for _, cmd := range defaultCommands(a) {
		a.commands[cmd.Name] = cmd
	}
	return a
}

var (
	getwd       = os.Getwd
	userHomeDir = os.UserHomeDir
)

// Execute parses global flags, dispatches to the requested subcommand, and returns any error.
func (a *App) Execute(ctx context.Context, env *Env, args []string) error {
	if env.Stdout == nil {
		env.Stdout = os.Stdout
	}
	if env.Stderr == nil {
		env.Stderr = os.Stderr
	}
	if env.Exec == nil {
		env.Exec = runner.ExecCommand
	}
	if env.LookPath == nil {
		env.LookPath = lookPathWithGoBin
	}
	if os.Getenv("NO_COLOR") != "" {
		env.NoColor = true
	}

	// Parse leading global flags (--verbose, --no-color).
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-v", "--verbose":
			env.Verbose = true
			args = args[1:]
		case "--no-color":
			env.NoColor = true
			args = args[1:]
		case "-h", "--help":
			a.printHelp(env.Stdout)
			return nil
		default:
			return apperr.New(apperr.CategoryValidation, fmt.Sprintf("unknown global flag %q", args[0]))
		}
	}

	if len(args) == 0 {
		a.printHelp(env.Stdout)
		return nil
	}

	name := args[0]
	cmd, ok := a.commands[name]
	if !ok {
		return apperr.New(apperr.CategoryValidation, fmt.Sprintf("unknown command %q; run 'astra-cli help' for usage", name))
	}

	if name != "help" && name != "version" && env.Root == "" {
		wd, err := getwd()
		if err != nil {
			return err
		}
		root, err := runner.FindProjectRoot(wd)
		if err != nil {
			return err
		}
		env.Root = root
	}

	return cmd.Run(ctx, env, args[1:])
}

func (a *App) printHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Astra Developer CLI")
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "Usage:")
	_, _ = fmt.Fprintln(w, "  astra-cli [--verbose] [--no-color] <command> [arguments]")
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "Commands:")

	names := make([]string, 0, len(a.commands))
	for name := range a.commands {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		cmd := a.commands[name]
		_, _ = fmt.Fprintf(w, "  %-12s %s\n", cmd.Name, cmd.Summary)
	}
}

func lookPathWithGoBin(file string) (string, error) {
	if p, err := execLookPath(file); err == nil {
		return p, nil
	}
	if home, err := userHomeDir(); err == nil {
		candidate := filepath.Join(home, "go", "bin", file)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("executable %q not found in PATH or ~/go/bin", file)
}
