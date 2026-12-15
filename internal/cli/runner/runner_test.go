package runner

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRunSequentialAndParallel(t *testing.T) {
	t.Parallel()

	// Sequential success.
	res, err := RunSequential(context.Background(), []Task{
		{Name: "a", Run: func(context.Context) error { return nil }},
		{Name: "b", Run: func(context.Context) error { return nil }},
	})
	if err != nil || len(res) != 2 {
		t.Fatalf("RunSequential() failed: err=%v len=%d", err, len(res))
	}

	// Sequential fail-fast.
	res, err = RunSequential(context.Background(), []Task{
		{Name: "a", Run: func(context.Context) error { return errors.New("boom") }},
		{Name: "b", Run: func(context.Context) error { return nil }},
	})
	if err == nil || len(res) != 1 {
		t.Fatalf("expected fail-fast at task 1: err=%v len=%d", err, len(res))
	}

	// Sequential canceled context.
	cCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunSequential(cCtx, []Task{{Name: "a", Run: func(context.Context) error { return nil }}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled error, got %v", err)
	}

	// Parallel with dependencies.
	res, err = RunParallel(context.Background(), 0, []Task{
		{Name: "build", Deps: []string{"gen"}, Run: func(context.Context) error { return nil }},
		{Name: "gen", Run: func(context.Context) error { return nil }},
	})
	if err != nil || len(res) != 2 {
		t.Fatalf("RunParallel() failed: err=%v len=%d", err, len(res))
	}

	// Parallel validation errors: duplicate, unknown dep, cycle, failing task.
	if _, err := RunParallel(context.Background(), 2, []Task{
		{Name: "a", Run: func(context.Context) error { return nil }},
		{Name: "a", Run: func(context.Context) error { return nil }},
	}); err == nil {
		t.Fatalf("expected duplicate task error")
	}
	if _, err := RunParallel(context.Background(), 2, []Task{
		{Name: "a", Deps: []string{"missing"}, Run: func(context.Context) error { return nil }},
	}); err == nil {
		t.Fatalf("expected missing dep error")
	}
	if _, err := RunParallel(context.Background(), 2, []Task{
		{Name: "a", Deps: []string{"b"}, Run: func(context.Context) error { return nil }},
		{Name: "b", Deps: []string{"a"}, Run: func(context.Context) error { return nil }},
	}); err == nil {
		t.Fatalf("expected circular dep error")
	}
	if _, err := RunParallel(context.Background(), 2, []Task{
		{Name: "fail", Run: func(context.Context) error { return errors.New("fail") }},
	}); err == nil {
		t.Fatalf("expected task failure")
	}
}

func TestExecCommandFindRootAndExitCode(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if err := ExecCommand(context.Background(), t.TempDir(), &stdout, &stderr, "go", "version"); err != nil {
		t.Fatalf("ExecCommand(go version) error: %v", err)
	}

	// Exit code extraction.
	if ExitCode(nil) != 0 {
		t.Fatalf("ExitCode(nil) != 0")
	}
	if ExitCode(errors.New("generic")) != 1 {
		t.Fatalf("ExitCode(generic) != 1")
	}
	cmdErr := ExecCommand(context.Background(), t.TempDir(), &stdout, &stderr, "go", "help", "nonexistent_topic_xyz")
	if ExitCode(cmdErr) == 0 {
		t.Fatalf("expected nonzero exit code from failing go command")
	}

	// FindProjectRoot success and failure.
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module "+ModulePath+"\n"), 0o600); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	found, err := FindProjectRoot(sub)
	if err != nil || found != tmp {
		t.Fatalf("FindProjectRoot() = %q, %v; want %q", found, err, tmp)
	}

	outside := t.TempDir()
	if _, err := FindProjectRoot(outside); err == nil {
		t.Fatalf("expected error outside Astra project")
	}

	origAbs := absPath
	absPath = func(string) (string, error) { return "", errors.New("abs failed") }
	defer func() { absPath = origAbs }()
	if _, err := FindProjectRoot("."); err == nil {
		t.Fatalf("expected absPath error")
	}
}
