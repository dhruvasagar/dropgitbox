package gitx

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// MinVersion is the oldest git dropgitbox works with: git 2.28 added
// `git init -b`.
var MinVersion = [2]int{2, 28}

// ErrTooOld is returned by CheckVersion for a git older than MinVersion.
var ErrTooOld = errors.New("git is too old")

// CheckVersion returns an error if git isn't installed, or is older than
// MinVersion. A version it can't read is accepted.
func CheckVersion(ctx context.Context) error {
	path, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("git is not installed (or not on PATH); dropgitbox needs git %d.%d or newer", MinVersion[0], MinVersion[1])
	}
	out, err := (&Repo{}).Run(ctx, "version")
	if err != nil {
		return err
	}
	v, ok := parseVersion(out)
	if !ok || v[0] > MinVersion[0] || v[0] == MinVersion[0] && v[1] >= MinVersion[1] {
		return nil
	}
	return fmt.Errorf("%w: %s is git %s, and dropgitbox needs git %d.%d or newer. "+
		"Upgrade git (docs/troubleshooting.md lists ways), then try again",
		ErrTooOld, path, strings.Fields(out)[2], MinVersion[0], MinVersion[1])
}

// parseVersion reads major and minor from `git version` output, such as
// "git version 2.39.3 (Apple Git-146)" or "git version 2.45.1.windows.1".
func parseVersion(out string) ([2]int, bool) {
	f := strings.Fields(out)
	if len(f) < 3 || f[0] != "git" || f[1] != "version" {
		return [2]int{}, false
	}
	parts := strings.SplitN(f[2], ".", 3)
	if len(parts) < 2 {
		return [2]int{}, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return [2]int{}, false
	}
	return [2]int{major, minor}, true
}
