package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRunAndMain(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "astra-cli") {
		t.Fatalf("run(version) = %d, out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"nonexistent"}, &out, &errBuf); code == 0 || !strings.Contains(errBuf.String(), "error:") {
		t.Fatalf("run(nonexistent) = %d, err=%q", code, errBuf.String())
	}

	origArgs := os.Args
	origExit := osExit
	defer func() {
		os.Args = origArgs
		osExit = origExit
	}()

	gotCode := -1
	os.Args = []string{"astra-cli", "version"}
	osExit = func(code int) { gotCode = code }
	main()
	if gotCode != 0 {
		t.Fatalf("main() exit code = %d, want 0", gotCode)
	}
}
