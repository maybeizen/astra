package templates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScaffoldingAllTypesAndValidation(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	// Command dry-run then real write, then overwrite protection.
	files, err := ScaffoldCommand(root, "moderation", "ban_user", true)
	if err != nil || len(files) != 2 {
		t.Fatalf("ScaffoldCommand dry-run failed: %v %v", files, err)
	}
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not write files")
	}
	if _, err := ScaffoldCommand(root, "moderation", "ban_user", false); err != nil {
		t.Fatalf("ScaffoldCommand() error: %v", err)
	}
	if _, err := ScaffoldCommand(root, "moderation", "ban_user", false); err == nil {
		t.Fatalf("expected overwrite error")
	}

	// Event auto-incrementing order + explicit order.
	ev1, err := ScaffoldEvent(root, "ready", 0, false)
	if err != nil || filepath.Base(ev1[0]) != "001.go" {
		t.Fatalf("first event should be 001.go, got %v err=%v", ev1, err)
	}
	ev2, err := ScaffoldEvent(root, "ready", 0, false)
	if err != nil || filepath.Base(ev2[0]) != "002.go" {
		t.Fatalf("second event should be 002.go, got %v err=%v", ev2, err)
	}
	if _, err := ScaffoldEvent(root, "message_create", 100, false); err != nil {
		t.Fatalf("explicit order event failed: %v", err)
	}
	if _, err := ScaffoldEvent(root, "guild_member_join", 5, true); err != nil {
		t.Fatalf("guild_member_join dry-run failed: %v", err)
	}

	// Middleware across all three scopes.
	if _, err := ScaffoldMiddleware(root, "global", "rate_limit", "", false); err != nil {
		t.Fatalf("global middleware failed: %v", err)
	}
	if _, err := ScaffoldMiddleware(root, "category", "mod_guard", "moderation", false); err != nil {
		t.Fatalf("category middleware failed: %v", err)
	}
	if _, err := ScaffoldMiddleware(root, "command", "owner_only", "", false); err != nil {
		t.Fatalf("command middleware failed: %v", err)
	}

	// Module.
	if _, err := ScaffoldModule(root, "tickets", false); err != nil {
		t.Fatalf("module scaffold failed: %v", err)
	}

	// Validation & path traversal rejections.
	if _, err := ScaffoldCommand(root, "../evil", "x", false); err == nil {
		t.Fatalf("expected path traversal rejection")
	}
	if _, err := ScaffoldCommand(root, "general", "BadName", false); err == nil {
		t.Fatalf("expected invalid command name rejection")
	}
	if _, err := ScaffoldEvent(root, "BAD", 1, false); err == nil {
		t.Fatalf("expected invalid event name rejection")
	}
	if _, err := ScaffoldEvent(root, "unknown_event", 1, false); err == nil {
		t.Fatalf("expected unsupported event rejection")
	}
	if _, err := ScaffoldMiddleware(root, "badscope", "x", "", false); err == nil {
		t.Fatalf("expected invalid scope rejection")
	}
	if _, err := ScaffoldMiddleware(root, "global", "BAD", "", false); err == nil {
		t.Fatalf("expected invalid middleware name rejection")
	}
	if _, err := ScaffoldMiddleware(root, "category", "ok", "", false); err == nil {
		t.Fatalf("expected missing category target rejection")
	}
	if _, err := ScaffoldModule(root, "../bad", false); err == nil {
		t.Fatalf("expected invalid module name rejection")
	}
	if toExportedCamel("a__b") != "AB" {
		t.Fatalf("unexpected toExportedCamel result")
	}

	// Direct template and filesystem error branches.
	if _, err := renderGoTemplate("{{.Broken", nil); err == nil {
		t.Fatalf("expected template parse error")
	}
	if _, err := renderGoTemplate("{{.Missing}}", struct{}{}); err == nil {
		t.Fatalf("expected template execute error")
	}
	if _, err := writePair(filepath.Join(root, "a.go"), filepath.Join(root, "a_test.go"), "{{.Bad", "package a", nil, true); err == nil {
		t.Fatalf("expected impl template error")
	}
	if _, err := writePair(filepath.Join(root, "a.go"), filepath.Join(root, "a_test.go"), "package a", "{{.Bad", nil, true); err == nil {
		t.Fatalf("expected test template error")
	}
	// File blocking parent directory creation causes MkdirAll error.
	blocker := filepath.Join(root, "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if _, err := writePair(filepath.Join(blocker, "a.go"), filepath.Join(blocker, "a_test.go"), "package a", "package a", nil, false); err == nil {
		t.Fatalf("expected MkdirAll error")
	}
	// nextEventOrder on a regular file fails.
	if _, err := ScaffoldEvent(blocker, "ready", 0, true); err == nil {
		t.Fatalf("expected nextEventOrder ReadDir error")
	}
	// Read-only directory causes WriteFile error for impl and test files.
	roDir := filepath.Join(root, "readonly")
	_ = os.MkdirAll(roDir, 0o500)
	defer func() { _ = os.Chmod(roDir, 0o700) }()
	if _, err := writePair(filepath.Join(roDir, "a.go"), filepath.Join(roDir, "a_test.go"), "package a", "package a", nil, false); err == nil {
		t.Fatalf("expected WriteFile error in read-only dir")
	}
	// Second write failure when testPath is an existing unwritable path via NUL byte.
	if _, err := writePair(filepath.Join(root, "ok1.go"), filepath.Join(root, "bad\x00.go"), "package a", "package a", nil, false); err == nil {
		t.Fatalf("expected second WriteFile error")
	}
}
