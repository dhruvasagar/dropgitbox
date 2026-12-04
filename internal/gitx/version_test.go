package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want [2]int
		ok   bool
	}{
		{"git version 2.25.1", [2]int{2, 25}, true},
		{"git version 2.39.3 (Apple Git-146)\n", [2]int{2, 39}, true},
		{"git version 2.45.1.windows.1", [2]int{2, 45}, true},
		{"git version 3.0", [2]int{3, 0}, true},
		{"git version x.y", [2]int{}, false},
		{"hub version 2.14.2", [2]int{}, false},
		{"", [2]int{}, false},
	} {
		got, ok := parseVersion(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseVersion(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// fakeGit puts a git on PATH that prints version.
func fakeGit(t *testing.T, version string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\necho 'git version " + version + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestCheckVersion(t *testing.T) {
	ctx := context.Background()

	fakeGit(t, "2.25.1")
	err := CheckVersion(ctx)
	if !errors.Is(err, ErrTooOld) || !strings.Contains(err.Error(), "is git 2.25.1, and dropgitbox needs git 2.28 or newer") {
		t.Fatalf("2.25: got %v", err)
	}

	for _, v := range []string{"2.28.0", "2.43.0", "3.1.0", "unknown"} {
		fakeGit(t, v)
		if err := CheckVersion(ctx); err != nil {
			t.Errorf("%s: got %v", v, err)
		}
	}

	t.Setenv("PATH", t.TempDir())
	if err := CheckVersion(ctx); err == nil || !strings.Contains(err.Error(), "git is not installed") {
		t.Fatalf("no git: got %v", err)
	}
}
