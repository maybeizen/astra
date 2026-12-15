package coverage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("io error") }

type midErrReader struct {
	sentHeader bool
}

func (m *midErrReader) Read(p []byte) (int, error) {
	if !m.sentHeader {
		m.sentHeader = true
		n := copy(p, "mode: atomic\n")
		return n, nil
	}
	return 0, errors.New("mid-stream error")
}

func TestAnalyzeCoverageExactStatements(t *testing.T) {
	t.Parallel()

	profile := strings.Join([]string{
		"mode: atomic",
		"",
		"github.com/maybeizen/astra/internal/a/a.go:10.1,12.2 2 1",
		"github.com/maybeizen/astra/internal/a/a.go:10.1,12.2 2 0",
		"github.com/maybeizen/astra/internal/c/c.go:2.1,3.2 1 0",
		"github.com/maybeizen/astra/internal/b/b.go:5.1,8.2 3 0",
		"github.com/maybeizen/astra/internal/b/b.go:1.1,4.2 1 0",
	}, "\n")

	rep, err := Analyze(strings.NewReader(profile), []string{
		"github.com/maybeizen/astra/internal/a",
		"github.com/maybeizen/astra/internal/b",
		"github.com/maybeizen/astra/internal/c",
		"github.com/maybeizen/astra/internal/missing",
	})
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	if rep.Satisfied() {
		t.Fatalf("expected Satisfied() == false")
	}
	if rep.CoveredStatements != 2 || rep.TotalStatements != 7 {
		t.Fatalf("got %d/%d statements, want 2/7", rep.CoveredStatements, rep.TotalStatements)
	}
	if len(rep.Uncovered) != 3 || rep.Uncovered[0].StartLine != 1 || rep.Uncovered[1].StartLine != 5 || rep.Uncovered[2].File != "github.com/maybeizen/astra/internal/c/c.go" {
		t.Fatalf("unexpected uncovered order: %+v", rep.Uncovered)
	}
	if len(rep.MissingPackages) != 1 || rep.MissingPackages[0] != "github.com/maybeizen/astra/internal/missing" {
		t.Fatalf("unexpected missing packages: %+v", rep.MissingPackages)
	}
	if rep.Percentage() <= 0 {
		t.Fatalf("expected positive percentage")
	}

	// Satisfied 100% profile via AnalyzeFile.
	tmp := filepath.Join(t.TempDir(), "coverage.out")
	fullProfile := "mode: atomic\ngithub.com/maybeizen/astra/internal/a/a.go:1.1,2.2 4 1\n"
	if err := os.WriteFile(tmp, []byte(fullProfile), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	repFull, err := AnalyzeFile(tmp, []string{"github.com/maybeizen/astra/internal/a"})
	if err != nil || !repFull.Satisfied() || repFull.Percentage() != 100 {
		t.Fatalf("expected 100%% satisfied report, got %+v err=%v", repFull, err)
	}
	if (Report{}).Percentage() != 0 {
		t.Fatalf("empty report percentage should be 0")
	}
}

func TestAnalyzeCoverageErrors(t *testing.T) {
	t.Parallel()

	if _, err := AnalyzeFile(filepath.Join(t.TempDir(), "nope.out"), nil); err == nil {
		t.Fatalf("expected open error")
	}
	if _, err := Analyze(errReader{}, nil); err == nil {
		t.Fatalf("expected header read error")
	}
	if _, err := Analyze(&midErrReader{}, nil); err == nil {
		t.Fatalf("expected mid-stream read error")
	}

	badInputs := []string{
		"",
		"not-a-header\n",
		"mode: atomic\nbadline\n",
		"mode: atomic\na.go:1.1,2.2 notnum 1\n",
		"mode: atomic\nmissingcolon 1 1\n",
		"mode: atomic\na.go:1.1 1 1\n",
		"mode: atomic\na.go:bad,2.2 1 1\n",
		"mode: atomic\na.go:1.1,bad 1 1\n",
		"mode: atomic\na.go:x.1,2.2 1 1\n",
		"mode: atomic\na.go:1.x,2.2 1 1\n",
	}
	for i, in := range badInputs {
		if _, err := Analyze(strings.NewReader(in), nil); err == nil {
			t.Fatalf("case %d (%q): expected error", i, in)
		}
	}
}
