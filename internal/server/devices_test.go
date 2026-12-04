package server

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func get(t *testing.T, url, token string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestDeviceTokensAddRevokeWithoutRestart(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(Options{DataDir: dir, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	who := ts.URL + "/api/v1/whoami"

	if code := get(t, who, ""); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}

	laptop, err := AddDevice(dir, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	phone, err := AddDevice(dir, "phone")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(laptop, tokenPrefix) || laptop == phone {
		t.Fatalf("bad tokens %q %q", laptop, phone)
	}
	if _, err := AddDevice(dir, "laptop"); !errors.Is(err, ErrDeviceExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := AddDevice(dir, "../evil"); err == nil {
		t.Fatal("invalid name accepted")
	}

	// The running server sees new devices immediately.
	if code := get(t, who, laptop); code != http.StatusOK {
		t.Fatalf("laptop: %d", code)
	}
	if code := get(t, who, phone); code != http.StatusOK {
		t.Fatalf("phone: %d", code)
	}
	if code := get(t, who, laptop+"x"); code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", code)
	}

	if err := RevokeDevice(dir, "laptop"); err != nil {
		t.Fatal(err)
	}
	if code := get(t, who, laptop); code != http.StatusUnauthorized {
		t.Fatalf("revoked laptop still accepted: %d", code)
	}
	if code := get(t, who, phone); code != http.StatusOK {
		t.Fatalf("phone broken by revoking laptop: %d", code)
	}
	if err := RevokeDevice(dir, "laptop"); !errors.Is(err, ErrNoSuchDevice) {
		t.Fatalf("double revoke: %v", err)
	}

	// Only hashes are stored, and the file is private.
	b, _ := os.ReadFile(filepath.Join(dir, DevicesFile))
	if strings.Contains(string(b), phone) {
		t.Fatal("raw token stored on disk")
	}
	if fi, _ := os.Stat(filepath.Join(dir, DevicesFile)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("devices.json perms = %v", fi.Mode().Perm())
	}
	devs, err := ListDevices(dir)
	if err != nil || len(devs) != 1 || devs[0].Name != "phone" {
		t.Fatalf("list = %+v, %v", devs, err)
	}
}

func TestNoAuthAndSharedToken(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	open, err := New(Options{DataDir: t.TempDir(), NoAuth: true, Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(open.Handler())
	defer ts.Close()
	if code := get(t, ts.URL+"/api/v1/repos", ""); code != http.StatusOK {
		t.Fatalf("no-auth server: %d", code)
	}

	shared, err := New(Options{DataDir: t.TempDir(), Token: "a-long-enough-shared-token", Logger: quiet})
	if err != nil {
		t.Fatal(err)
	}
	ts2 := httptest.NewServer(shared.Handler())
	defer ts2.Close()
	if code := get(t, ts2.URL+"/api/v1/repos", "a-long-enough-shared-token"); code != http.StatusOK {
		t.Fatalf("shared token: %d", code)
	}
	if code := get(t, ts2.URL+"/api/v1/repos", ""); code != http.StatusUnauthorized {
		t.Fatalf("missing token: %d", code)
	}
}

func TestRevokeClosesOpenEventStream(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(Options{DataDir: dir, Heartbeat: 50 * time.Millisecond, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	tok, _ := AddDevice(dir, "laptop")

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/repos/docs", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %v %v", resp, err)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/repos/docs/events", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if err := RevokeDevice(dir, "laptop"); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { io.Copy(io.Discard, resp.Body); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("event stream stayed open after revocation")
	}
}

func TestRotateReplacesToken(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(Options{DataDir: dir, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	old, _ := AddDevice(dir, "laptop")
	fresh, err := RotateDevice(dir, "laptop")
	if err != nil || fresh == old {
		t.Fatalf("rotate: %q %v", fresh, err)
	}
	if code := get(t, ts.URL+"/api/v1/whoami", old); code != http.StatusUnauthorized {
		t.Fatalf("old token still works: %d", code)
	}
	if code := get(t, ts.URL+"/api/v1/whoami", fresh); code != http.StatusOK {
		t.Fatalf("new token rejected: %d", code)
	}
	devs, _ := ListDevices(dir)
	if len(devs) != 1 || devs[0].Rotated.IsZero() {
		t.Fatalf("devices after rotate: %+v", devs)
	}
	if _, err := RotateDevice(dir, "ghost"); !errors.Is(err, ErrNoSuchDevice) {
		t.Fatalf("rotate unknown: %v", err)
	}
}

func TestStatusReportsAreRecordedAndValidated(t *testing.T) {
	dir := t.TempDir()
	srv, err := New(Options{DataDir: dir, ActivityFlush: time.Hour, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	tok, _ := AddDevice(dir, "laptop")
	post := func(path, body string) int {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("User-Agent", "dropgitbox/1.2.3")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	post("/api/v1/repos/docs", "")
	if c := post("/api/v1/status", `{"repo":"docs","state":"conflict","conflicts":["a.txt"],"head":"abc"}`); c != http.StatusNoContent {
		t.Fatalf("report: %d", c)
	}
	for body, want := range map[string]int{
		`{"repo":"docs","state":"hacked"}`: http.StatusBadRequest,
		`{"repo":"../etc","state":"ok"}`:   http.StatusNotFound,
		`{"repo":"missing","state":"ok"}`:  http.StatusNotFound,
		`not json`:                         http.StatusBadRequest,
		`{"repo":"docs","state":"ok","message":"` + strings.Repeat("x", 70000) + `"}`: http.StatusBadRequest,
	} {
		if c := post("/api/v1/status", body); c != want {
			t.Errorf("body %.40q: %d, want %d", body, c, want)
		}
	}

	// Close flushes to disk; the CLI reads the file.
	srv.Close()
	act, err := ReadActivity(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := act["laptop"]
	if d == nil || d.ClientVersion != "1.2.3" || d.LastSeen.IsZero() || d.LastIP == "" {
		t.Fatalf("activity = %+v", d)
	}
	r := d.Repos["docs"]
	if r == nil || r.State != StateConflict || len(r.Conflicts) != 1 || r.Head != "abc" {
		t.Fatalf("repo activity = %+v", r)
	}
	if fi, _ := os.Stat(filepath.Join(dir, ActivityFile)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("activity perms = %v", fi.Mode().Perm())
	}
}

func TestDeleteRepo(t *testing.T) {
	dataDir := t.TempDir()
	mkRepo := func(name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dataDir, name+".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, name+".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkRepo("notes")
	mkRepo("photos")
	if err := os.WriteFile(filepath.Join(dataDir, ActivityFile),
		[]byte(`{"devices":{"laptop":{"repos":{"notes":{"state":"ok"},"photos":{"state":"ok"}}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	trashed, err := DeleteRepo(dataDir, "notes", false)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(trashed) != filepath.Join(dataDir, TrashDir) || !strings.HasPrefix(filepath.Base(trashed), "notes-") {
		t.Fatalf("trashed to %s", trashed)
	}
	if _, err := os.Stat(filepath.Join(trashed, "HEAD")); err != nil {
		t.Fatalf("not in the trash: %v", err)
	}
	if RepoExists(dataDir, "notes") || !RepoExists(dataDir, "photos") {
		t.Fatal("wrong repo deleted")
	}

	// Deleted repos drop out of the recorded activity.
	act, err := ReadActivity(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if repos := act["laptop"].Repos; len(repos) != 1 || repos["photos"] == nil {
		t.Fatalf("activity repos = %v", repos)
	}

	if _, err := DeleteRepo(dataDir, "photos", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "photos.git")); !os.IsNotExist(err) {
		t.Fatalf("purge left the repo: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dataDir, TrashDir)); len(entries) != 1 {
		t.Fatalf("purge went to the trash: %v", entries)
	}

	if _, err := DeleteRepo(dataDir, "notes", false); !errors.Is(err, ErrNoSuchRepo) {
		t.Fatalf("deleting a missing repo: %v", err)
	}
	if _, err := DeleteRepo(dataDir, "../x", false); err == nil {
		t.Fatal("invalid name accepted")
	}
}
