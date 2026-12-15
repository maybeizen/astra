// Package runner provides structured sequential and bounded-parallel task execution,
// safe subprocess invocation, and project-root discovery for astra-cli.
package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/maybeizen/astra/internal/apperr"
)

// ModulePath is the expected Go module path for Astra.
const ModulePath = "github.com/maybeizen/astra"

// Task describes a named development operation with optional dependencies.
type Task struct {
	Name string
	Deps []string
	Run  func(ctx context.Context) error
}

// Result records the outcome and duration of a single executed Task.
type Result struct {
	Name     string
	Duration time.Duration
	Err      error
}

// RunSequential executes tasks one after another, stopping on the first error.
func RunSequential(ctx context.Context, tasks []Task) ([]Result, error) {
	results := make([]Result, 0, len(tasks))
	for _, t := range tasks {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		start := time.Now()
		err := t.Run(ctx)
		results = append(results, Result{
			Name:     t.Name,
			Duration: time.Since(start),
			Err:      err,
		})
		if err != nil {
			return results, fmt.Errorf("task %q failed: %w", t.Name, err)
		}
	}
	return results, nil
}

// RunParallel executes independent tasks concurrently with bounded concurrency.
// If any task declares Deps, dependencies are verified and executed in dependency waves.
func RunParallel(ctx context.Context, maxWorkers int, tasks []Task) ([]Result, error) {
	if maxWorkers <= 0 {
		maxWorkers = 4
	}
	byName := make(map[string]Task, len(tasks))
	for _, t := range tasks {
		if _, dup := byName[t.Name]; dup {
			return nil, apperr.New(apperr.CategoryValidation, fmt.Sprintf("duplicate task name %q", t.Name))
		}
		byName[t.Name] = t
	}
	for _, t := range tasks {
		for _, dep := range t.Deps {
			if _, ok := byName[dep]; !ok {
				return nil, apperr.New(apperr.CategoryValidation, fmt.Sprintf("task %q depends on unknown task %q", t.Name, dep))
			}
		}
	}

	completed := make(map[string]bool, len(tasks))
	var results []Result
	var resMu sync.Mutex

	for len(completed) < len(tasks) {
		var ready []Task
		for _, t := range tasks {
			if completed[t.Name] {
				continue
			}
			depsReady := true
			for _, dep := range t.Deps {
				if !completed[dep] {
					depsReady = false
					break
				}
			}
			if depsReady {
				ready = append(ready, t)
			}
		}
		if len(ready) == 0 {
			return results, apperr.New(apperr.CategoryValidation, "circular task dependency detected")
		}

		g, gCtx := errgroup.WithContext(ctx)
		g.SetLimit(maxWorkers)
		for _, task := range ready {
			t := task
			g.Go(func() error {
				start := time.Now()
				err := t.Run(gCtx)
				resMu.Lock()
				results = append(results, Result{
					Name:     t.Name,
					Duration: time.Since(start),
					Err:      err,
				})
				resMu.Unlock()
				if err != nil {
					return fmt.Errorf("task %q failed: %w", t.Name, err)
				}
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			return results, err
		}
		for _, t := range ready {
			completed[t.Name] = true
		}
	}

	return results, nil
}

// ExecFunc executes a command without shell interpolation using explicit arguments.
type ExecFunc func(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error

// ExecCommand invokes an external binary using exec.CommandContext with explicit arguments.
func ExecCommand(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

var absPath = filepath.Abs

// FindProjectRoot walks upward from startDir until it locates Astra's go.mod file.
func FindProjectRoot(startDir string) (string, error) {
	dir, err := absPath(startDir)
	if err != nil {
		return "", err
	}

	for {
		goMod := filepath.Join(dir, "go.mod")
		data, err := os.ReadFile(goMod) // #nosec G304 -- locating repository go.mod
		if err == nil && strings.Contains(string(data), "module "+ModulePath) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", apperr.New(apperr.CategoryConfig, "could not locate Astra project root (go.mod not found)")
		}
		dir = parent
	}
}

// ExitCode extracts an exit code from an error (defaulting to 1 for non-nil non-ExitError errors).
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}
