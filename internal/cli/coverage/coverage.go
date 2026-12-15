// Package coverage parses Go coverage profiles and enforces strict 100% statement coverage
// using exact covered vs. total statement counts rather than rounded percentages.
package coverage

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/maybeizen/astra/internal/apperr"
)

// UncoveredBlock identifies a specific source line range with zero execution count.
type UncoveredBlock struct {
	File       string
	StartLine  int
	EndLine    int
	Statements int
}

// Report summarizes exact statement coverage and any uncovered blocks or missing packages.
type Report struct {
	CoveredStatements int
	TotalStatements   int
	Uncovered         []UncoveredBlock
	MissingPackages   []string
}

// Satisfied reports whether every statement across every expected package is covered.
func (r Report) Satisfied() bool {
	return r.TotalStatements > 0 &&
		r.CoveredStatements == r.TotalStatements &&
		len(r.Uncovered) == 0 &&
		len(r.MissingPackages) == 0
}

// Percentage returns the exact floating-point coverage percentage (for display only;
// enforcement always checks CoveredStatements == TotalStatements).
func (r Report) Percentage() float64 {
	if r.TotalStatements == 0 {
		return 0
	}
	return float64(r.CoveredStatements) * 100 / float64(r.TotalStatements)
}

// AnalyzeFile parses a Go coverprofile file and checks coverage against expectedPackages.
func AnalyzeFile(profilePath string, expectedPackages []string) (Report, error) {
	f, err := os.Open(profilePath) // #nosec G304 -- coverage profile path provided by CLI
	if err != nil {
		return Report{}, apperr.Wrap(apperr.CategoryValidation, "open coverage profile", err)
	}
	defer func() { _ = f.Close() }()

	return Analyze(f, expectedPackages)
}

// Analyze parses a Go coverprofile stream and verifies exact statement coverage.
func Analyze(r io.Reader, expectedPackages []string) (Report, error) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return Report{}, apperr.Wrap(apperr.CategoryValidation, "read coverage profile", err)
		}
		return Report{}, apperr.New(apperr.CategoryValidation, "coverage profile is empty")
	}
	header := strings.TrimSpace(scanner.Text())
	if !strings.HasPrefix(header, "mode:") {
		return Report{}, apperr.New(apperr.CategoryValidation, fmt.Sprintf("invalid coverage header %q", header))
	}

	type blockKey struct {
		file      string
		startLine int
		startCol  int
		endLine   int
		endCol    int
	}
	type blockAgg struct {
		stmts int
		count int
	}

	blocks := make(map[blockKey]blockAgg)
	seenPkgs := make(map[string]bool)
	lineNum := 1

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return Report{}, apperr.New(apperr.CategoryValidation, fmt.Sprintf("malformed coverage line %d", lineNum))
		}
		stmts, err1 := strconv.Atoi(fields[1])
		count, err2 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil {
			return Report{}, apperr.New(apperr.CategoryValidation, fmt.Sprintf("invalid statement or count at line %d", lineNum))
		}

		filePart, rangePart, ok := strings.Cut(fields[0], ":")
		if !ok {
			return Report{}, apperr.New(apperr.CategoryValidation, fmt.Sprintf("missing file separator at line %d", lineNum))
		}
		startPart, endPart, ok := strings.Cut(rangePart, ",")
		if !ok {
			return Report{}, apperr.New(apperr.CategoryValidation, fmt.Sprintf("missing range separator at line %d", lineNum))
		}
		startLine, startCol, err := parsePos(startPart)
		if err != nil {
			return Report{}, apperr.Wrap(apperr.CategoryValidation, fmt.Sprintf("invalid start position at line %d", lineNum), err)
		}
		endLine, endCol, err := parsePos(endPart)
		if err != nil {
			return Report{}, apperr.Wrap(apperr.CategoryValidation, fmt.Sprintf("invalid end position at line %d", lineNum), err)
		}

		seenPkgs[path.Dir(filePart)] = true
		key := blockKey{
			file:      filePart,
			startLine: startLine,
			startCol:  startCol,
			endLine:   endLine,
			endCol:    endCol,
		}
		agg := blocks[key]
		agg.stmts = stmts
		agg.count += count
		blocks[key] = agg
	}
	if err := scanner.Err(); err != nil {
		return Report{}, apperr.Wrap(apperr.CategoryValidation, "scan coverage profile", err)
	}

	var report Report
	for key, agg := range blocks {
		report.TotalStatements += agg.stmts
		if agg.count > 0 {
			report.CoveredStatements += agg.stmts
		} else {
			report.Uncovered = append(report.Uncovered, UncoveredBlock{
				File:       key.file,
				StartLine:  key.startLine,
				EndLine:    key.endLine,
				Statements: agg.stmts,
			})
		}
	}

	sort.Slice(report.Uncovered, func(i, j int) bool {
		if report.Uncovered[i].File != report.Uncovered[j].File {
			return report.Uncovered[i].File < report.Uncovered[j].File
		}
		return report.Uncovered[i].StartLine < report.Uncovered[j].StartLine
	})

	for _, pkg := range expectedPackages {
		if !seenPkgs[pkg] {
			report.MissingPackages = append(report.MissingPackages, pkg)
		}
	}
	sort.Strings(report.MissingPackages)

	return report, nil
}

func parsePos(s string) (line, col int, err error) {
	lStr, cStr, ok := strings.Cut(s, ".")
	if !ok {
		return 0, 0, fmt.Errorf("missing line.col separator in %q", s)
	}
	line, err = strconv.Atoi(lStr)
	if err != nil {
		return 0, 0, err
	}
	col, err = strconv.Atoi(cStr)
	if err != nil {
		return 0, 0, err
	}
	return line, col, nil
}
