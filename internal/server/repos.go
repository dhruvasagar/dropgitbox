package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// TrashDir is the directory in the data directory that deleted repos are
// moved to.
const TrashDir = "trash"

// TmpDir is the directory in the data directory that holds pushes while
// they are received (see spool). The server empties it when it starts.
const TmpDir = "tmp"

// ErrNoSuchRepo is returned for a repo that isn't in the data directory.
var ErrNoSuchRepo = errors.New("no such repo")

// RepoExists reports whether the repo name is in dataDir.
func RepoExists(dataDir, name string) bool {
	fi, err := os.Stat(filepath.Join(dataDir, name+".git", "HEAD"))
	return err == nil && !fi.IsDir()
}

// DeleteRepo removes the repo name from dataDir. Unless purge is set, it
// is moved to dataDir/trash/NAME-TIME.git, where it can be restored by
// moving it back, and that path is returned. The running server stops
// serving it at once; devices syncing it get "not found".
func DeleteRepo(dataDir, name string, purge bool) (string, error) {
	if !ValidRepoName(name) {
		return "", fmt.Errorf("invalid repo name %q", name)
	}
	if !RepoExists(dataDir, name) {
		return "", fmt.Errorf("%w: repo %s not found in %s", ErrNoSuchRepo, name, dataDir)
	}
	path := filepath.Join(dataDir, name+".git")
	if purge {
		return "", os.RemoveAll(path)
	}
	trash := filepath.Join(dataDir, TrashDir)
	if err := os.MkdirAll(trash, 0o750); err != nil {
		return "", err
	}
	// Owned like the data directory, so the server's user can manage it.
	if err := chownLike(trash, dataDir); err != nil {
		return "", err
	}
	dest := filepath.Join(trash, fmt.Sprintf("%s-%s.git", name, time.Now().UTC().Format("20060102T150405Z")))
	if _, err := os.Stat(dest); err == nil {
		return "", fmt.Errorf("%s already exists; try again in a second", dest)
	}
	if err := os.Rename(path, dest); err != nil {
		return "", err
	}
	return dest, nil
}
