// Command astra-cli is Astra's standalone Go developer CLI for building, testing,
// scaffolding, compile-time registry generation, and verification.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	clicommands "github.com/maybeizen/astra/internal/cli/commands"
	"github.com/maybeizen/astra/internal/cli/runner"
)

var osExit = os.Exit

func main() {
	osExit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app := clicommands.NewApp()
	env := &clicommands.Env{
		Stdout: stdout,
		Stderr: stderr,
	}
	if err := app.Execute(ctx, env, args); err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return runner.ExitCode(err)
	}
	return 0
}
