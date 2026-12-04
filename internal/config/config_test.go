package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func isolate(t *testing.T) (cfgHome string) {
	t.Helper()
	root := t.TempDir()
	cfgHome = filepath.Join(root, "config")
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(root, "etc-xdg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv(EnvConfig, "")
	return cfgHome
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, perm); err != nil { // WriteFile keeps existing perms
		t.Fatal(err)
	}
}

func TestSearchOrderAndXDG(t *testing.T) {
	cfgHome := isolate(t)
	root := filepath.Dir(cfgHome)

	c, err := Load("")
	if err != nil || c.Path() != "" {
		t.Fatalf("no config: path=%q err=%v", c.Path(), err)
	}
	if w, _ := c.WritePath(); w != filepath.Join(cfgHome, "dropgitbox", "config.toml") {
		t.Fatalf("write path = %s", w)
	}

	sys := filepath.Join(root, "etc-xdg", "dropgitbox", "config.toml")
	writeFile(t, sys, "[server]\naddr = \":9\"\n", 0o644)
	if c, _ = Load(""); c.Path() != sys || c.Server.Addr != ":9" {
		t.Fatalf("XDG_CONFIG_DIRS not searched: %q", c.Path())
	}
	// Saving settings never targets a system file.
	if w, _ := c.WritePath(); w == sys {
		t.Fatal("WritePath should not be the system config")
	}

	user := filepath.Join(cfgHome, "dropgitbox", "config.toml")
	writeFile(t, user, "[server]\naddr = \":8\"\n", 0o600)
	if c, _ = Load(""); c.Path() != user {
		t.Fatalf("user config should win, got %q", c.Path())
	}

	explicit := filepath.Join(root, "custom.toml")
	writeFile(t, explicit, "[server]\naddr = \":7\"\n", 0o600)
	t.Setenv(EnvConfig, explicit)
	if c, _ = Load(""); c.Server.Addr != ":7" {
		t.Fatalf("$%s ignored", EnvConfig)
	}
	if c, _ = Load(user); c.Server.Addr != ":8" {
		t.Fatal("-config should beat the environment")
	}
	if d, _ := DefaultDataDir(); d != filepath.Join(root, "data", "dropgitbox") {
		t.Fatalf("data dir = %s", d)
	}
}

func TestDecodeFullConfig(t *testing.T) {
	cfgHome := isolate(t)
	path := filepath.Join(cfgHome, "dropgitbox", "config.toml")
	writeFile(t, path, `
[server]
data_dir = "data"
public_url = "https://box.example.com"

[client]
server = "https://box.example.com"
device = "laptop"
debounce = "500ms"
poll = "10m"

[[repos]]
name = "docs"
dir = "~/Box"
`, 0o600)
	writeFile(t, filepath.Join(cfgHome, "dropgitbox", "token"), "dgb_abc\n", 0o600)

	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Client.Debounce != 500*time.Millisecond || c.Client.Poll != 10*time.Minute {
		t.Fatalf("durations: %v %v", c.Client.Debounce, c.Client.Poll)
	}
	if got := c.Resolve(c.Server.DataDir); got != filepath.Join(cfgHome, "dropgitbox", "data") {
		t.Fatalf("relative path resolved to %s", got)
	}
	home, _ := os.UserHomeDir()
	if got := c.Resolve(c.Repos[0].Dir); got != filepath.Join(home, "Box") {
		t.Fatalf("~ expanded to %s", got)
	}
	if tok, err := c.ClientToken(); err != nil || tok != "dgb_abc" {
		t.Fatalf("token = %q, %v", tok, err)
	}
}

func TestRejectsUnknownKeysAndLeakyTokens(t *testing.T) {
	cfgHome := isolate(t)
	path := filepath.Join(cfgHome, "dropgitbox", "config.toml")
	writeFile(t, path, "[client]\nservr = \"x\"\n", 0o600)
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), "client.servr") {
		t.Fatalf("want unknown-key error, got %v", err)
	}

	writeFile(t, path, "[client]\ntoken = \"dgb_x\"\n", 0o644)
	c, err := Load("")
	if err != nil || len(c.Warnings()) == 0 {
		t.Fatalf("want a permissions warning, got %v %v", c.Warnings(), err)
	}

	writeFile(t, path, "", 0o600)
	writeFile(t, filepath.Join(cfgHome, "dropgitbox", "token"), "dgb_x\n", 0o644)
	if c, err = Load(""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ClientToken(); err == nil {
		t.Fatal("a world-readable token file must be refused")
	}
}

func TestEditingPreservesComments(t *testing.T) {
	cfgHome := isolate(t)
	path := filepath.Join(cfgHome, "dropgitbox", "config.toml")
	writeFile(t, path, `# my settings
[client]
# which server
server = "https://old.example.com"
poll = "1m"

[server]
addr = ":1234" # keep me
`, 0o600)

	if err := SetClient(path, [][2]string{{"server", "https://new.example.com"}, {"device", `we"ird`}}); err != nil {
		t.Fatal(err)
	}
	if err := AddRepo(path, Repo{Name: "docs", Dir: "~/Box"}); err != nil {
		t.Fatal(err)
	}
	if err := AddRepo(path, Repo{Name: "docs", Dir: "~/Box"}); err != nil { // idempotent
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	src := string(b)
	for _, want := range []string{"# my settings", "# which server", `addr = ":1234" # keep me`} {
		if !strings.Contains(src, want) {
			t.Fatalf("lost %q:\n%s", want, src)
		}
	}
	if strings.Count(src, "[[repos]]") != 1 {
		t.Fatalf("repo added twice:\n%s", src)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Client.Server != "https://new.example.com" || c.Client.Device != `we"ird` || c.Client.Poll != time.Minute {
		t.Fatalf("client = %+v", c.Client)
	}
	if c.Server.Addr != ":1234" || len(c.Repos) != 1 || c.Repos[0].Name != "docs" {
		t.Fatalf("config = %+v", c)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("config perms = %v", fi.Mode().Perm())
	}
}

func TestEditingCreatesFile(t *testing.T) {
	cfgHome := isolate(t)
	path := filepath.Join(cfgHome, "dropgitbox", "config.toml")
	if err := SetClient(path, [][2]string{{"server", "https://box"}, {"device", ""}}); err != nil {
		t.Fatal(err)
	}
	c, err := Load("")
	if err != nil || c.Client.Server != "https://box" || c.Client.Device != "" {
		t.Fatalf("got %+v, %v", c, err)
	}
}

// The shipped config files must stay valid.
func TestPackagedConfigsParse(t *testing.T) {
	isolate(t)
	for _, f := range []string{"../../packaging/config.example.toml", "../../packaging/config.server.toml"} {
		c, err := Load(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if c.Path() == "" {
			t.Fatalf("%s not found", f)
		}
	}
	c, _ := Load("../../packaging/config.server.toml")
	if c.Server.DataDir != "/var/lib/dropgitbox" || c.Server.Addr != ":8080" {
		t.Fatalf("server config = %+v", c.Server)
	}
}

func TestOldFoldersListLoadsAndIsMigrated(t *testing.T) {
	cfgHome := isolate(t)
	path := filepath.Join(cfgHome, "dropgitbox", "config.toml")
	writeFile(t, path, `[client]
server = "https://box.example.com"

# my notes
[[folders]]
path = "~/Notes"   # synced everywhere
repo = "notes"

[[folders]]
  path = "~/Box"
  repo = "Box"
`, 0o600)

	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	want := []Repo{{Name: "notes", Dir: "~/Notes"}, {Name: "Box", Dir: "~/Box"}}
	if !slices.Equal(c.Repos, want) || c.OldFolders != nil {
		t.Fatalf("repos = %+v, old = %+v", c.Repos, c.OldFolders)
	}
	if len(c.Warnings()) != 1 || !strings.Contains(c.Warnings()[0], "[[folders]] is now [[repos]]") {
		t.Fatalf("warnings = %q", c.Warnings())
	}

	// The next write renames the list, keeping comments.
	if err := AddRepo(path, Repo{Name: "Photos", Dir: "~/Photos"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	src := string(b)
	for _, w := range []string{"# my notes\n[[repos]]\ndir = \"~/Notes\"   # synced everywhere\nname = \"notes\"",
		"  dir = \"~/Box\"\n  name = \"Box\"", "name = \"Photos\"\ndir = \"~/Photos\""} {
		if !strings.Contains(src, w) {
			t.Errorf("migrated file lacks %q:\n%s", w, src)
		}
	}
	if strings.Contains(src, "folders") {
		t.Errorf("[[folders]] left:\n%s", src)
	}
	if c, err = Load(""); err != nil || len(c.Repos) != 3 || len(c.Warnings()) != 0 {
		t.Fatalf("after migration: %+v %q %v", c.Repos, c.Warnings(), err)
	}
}

func TestSetServer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "etc", "config.toml")
	writeFile(t, path, `[server]
addr = ":8080"

# The URL devices use.
# public_url = "https://box.example.com"
`, 0o644)
	if err := SetServer(path, [][2]string{{"public_url", "https://real.example.com"}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if want := "# The URL devices use.\npublic_url = \"https://real.example.com\"\n"; !strings.Contains(string(b), want) {
		t.Fatalf("placeholder not replaced:\n%s", b)
	}
	// Set again: the active line is updated in place.
	if err := SetServer(path, [][2]string{{"public_url", "https://other.example.com"}}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if strings.Count(string(b), "public_url =") != 1 || !strings.Contains(string(b), "other.example.com") {
		t.Fatalf("not updated in place:\n%s", b)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o644 {
		t.Fatalf("server config perms = %v, want 0644", fi.Mode().Perm())
	}

	// A new file and its directory are readable by the server's user.
	path = filepath.Join(dir, "new", "config.toml")
	if err := SetServer(path, [][2]string{{"public_url", "https://box.example.com"}}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Dir(path)); fi.Mode().Perm() != 0o755 {
		t.Fatalf("dir perms = %v, want 0755", fi.Mode().Perm())
	}
}
