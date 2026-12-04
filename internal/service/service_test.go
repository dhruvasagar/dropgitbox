package service

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeRun records the commands a Manager runs and answers them from out
// (keyed by the full command line); a value starting "ERR " fails.
type fakeRun struct {
	calls []string
	out   map[string]string
}

func (f *fakeRun) run(name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, line)
	if o, ok := f.out[line]; ok {
		if rest, failed := strings.CutPrefix(o, "ERR "); failed {
			return rest, errors.New(line + ": failed")
		}
		return o, nil
	}
	return "", nil
}

func newManager(t *testing.T, goos string) (*Manager, *fakeRun) {
	t.Helper()
	f := &fakeRun{out: map[string]string{}}
	home := t.TempDir()
	return &Manager{
		Role: Client,
		GOOS: goos,
		UID:  501,
		User: "me",
		Home: home,
		Exe:  filepath.Join(home, ".local", "bin", "dropgitbox"),
		Root: t.TempDir(),
		Run:  f.run,
	}, f
}

func TestRenderSystemd(t *testing.T) {
	m, _ := newManager(t, "linux")
	m.Exe = "/opt/my apps/dropgitbox"
	m.ConfigFile = "/home/me/100%/box.toml"
	m.PathDirs = []string{"/nix/bin", "/usr/bin", "/opt/my apps"}
	got, err := m.Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# Written by dropgitbox service install",
		`ExecStart="/opt/my apps/dropgitbox" --config /home/me/100%%/box.toml watch` + "\n",
		`Environment="PATH=/nix/bin:/opt/my apps:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"` + "\n",
		"Restart=on-failure\n",
		"WantedBy=default.target\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("unit lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "/usr/bin/dropgitbox") || strings.Contains(got, "Enable with") {
		t.Errorf("unit keeps template text:\n%s", got)
	}
	if strings.Count(got, "ExecStart=") != 1 {
		t.Errorf("want one ExecStart line:\n%s", got)
	}
}

func TestRenderSystemdPlain(t *testing.T) {
	m, _ := newManager(t, "linux")
	m.Exe = "/usr/local/bin/dropgitbox"
	m.PathDirs = []string{"/usr/bin", "/usr/local/bin"}
	got, err := m.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "ExecStart=/usr/local/bin/dropgitbox watch\n") {
		t.Errorf("unexpected ExecStart:\n%s", got)
	}
	if strings.Contains(got, "Environment=PATH") {
		t.Errorf("PATH set although nothing is missing from it:\n%s", got)
	}
}

func TestSystemdQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/bin/dropgitbox": "/usr/bin/dropgitbox",
		"/a b/c":              `"/a b/c"`,
		`/a"b`:                `"/a\"b"`,
		`/a\b`:                `"/a\\b"`,
		"/50%":                "/50%%",
		"":                    `""`,
	} {
		if got := systemdQuote(in); got != want {
			t.Errorf("systemdQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRenderLaunchd(t *testing.T) {
	m, _ := newManager(t, "darwin")
	m.Exe = "/Users/me/bin & tools/dropgitbox"
	m.ConfigFile = "/Users/me/box.toml"
	m.PathDirs = []string{"/opt/homebrew/bin", "/Users/me/bin & tools"}
	got, err := m.Render()
	if err != nil {
		t.Fatal(err)
	}
	// It must be well-formed XML.
	d := xml.NewDecoder(strings.NewReader(got))
	for {
		if _, err := d.Token(); err != nil {
			if err.Error() != "EOF" {
				t.Fatalf("invalid XML: %v\n%s", err, got)
			}
			break
		}
	}
	for _, want := range []string{
		"<!-- Written by dropgitbox service install",
		"<string>/Users/me/bin &amp; tools/dropgitbox</string>\n    <string>--config</string>\n    <string>/Users/me/box.toml</string>\n    <string>watch</string>",
		"<string>/Users/me/bin &amp; tools:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin</string>",
		"<string>" + m.Home + "/Library/Logs/dropgitbox.log</string>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("agent lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "@") {
		t.Errorf("placeholder left in agent:\n%s", got)
	}

	file := filepath.Join(t.TempDir(), "agent.plist")
	if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	if cmd, want := readCommand(file), `"/Users/me/bin & tools/dropgitbox" --config /Users/me/box.toml watch`; cmd != want {
		t.Errorf("readCommand = %q, want %q", cmd, want)
	}
}

func TestRenderRejectsRelativeAndUnsupported(t *testing.T) {
	m, _ := newManager(t, "linux")
	m.Exe = "dropgitbox"
	if _, err := m.Render(); err == nil {
		t.Error("relative binary path accepted")
	}
	m, _ = newManager(t, "windows")
	if _, err := m.Install(true); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Install on windows: %v, want ErrUnsupported", err)
	}
	m, _ = newManager(t, "darwin")
	m.Role = Server
	if _, err := m.Install(true); !errors.Is(err, ErrServerUnsupported) {
		t.Errorf("server Install on macOS: %v, want ErrServerUnsupported", err)
	}
}

func TestInstallSystemd(t *testing.T) {
	m, f := newManager(t, "linux")
	f.out["loginctl show-user me --property=Linger --value"] = "no"
	res, err := m.Install(true)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(m.Home, ".config", "systemd", "user", "dropgitbox.service")
	if res.File != want || !res.Wrote || !res.Started || !res.LingerOff {
		t.Errorf("result %+v", res)
	}
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "ExecStart="+m.Exe+" watch") {
		t.Errorf("unit doesn't run %s:\n%s", m.Exe, data)
	}
	wantCalls := []string{
		"systemctl --user daemon-reload",
		"systemctl --user enable dropgitbox.service",
		"systemctl --user restart dropgitbox.service",
		"loginctl show-user me --property=Linger --value",
	}
	if !slices.Equal(f.calls, wantCalls) {
		t.Errorf("ran %q, want %q", f.calls, wantCalls)
	}

	// Status reads it back.
	f.out["systemctl --user is-enabled dropgitbox.service"] = "enabled"
	f.out["systemctl --user is-active dropgitbox.service"] = "ERR inactive"
	st := m.Status()
	if !st.Installed || st.File != want || st.Command != m.Exe+" watch" || st.Enabled != "enabled" || st.Active != "inactive" {
		t.Errorf("status %+v", st)
	}

	f.calls = nil
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.calls, "systemctl --user stop dropgitbox.service") ||
		!slices.Contains(f.calls, "systemctl --user start dropgitbox.service") {
		t.Errorf("ran %q", f.calls)
	}

	// Uninstall stops it and removes the file.
	f.calls = nil
	file, err := m.Uninstall()
	if err != nil || file != want {
		t.Fatalf("Uninstall = %q, %v", file, err)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Errorf("unit still there: %v", err)
	}
	if want := []string{"systemctl --user disable --now dropgitbox.service", "systemctl --user daemon-reload"}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}
	if _, err := m.Uninstall(); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("second Uninstall: %v, want ErrNotInstalled", err)
	}
	for name, fn := range map[string]func() error{"Restart": m.Restart, "Start": m.Start, "Stop": m.Stop} {
		if err := fn(); !errors.Is(err, ErrNotInstalled) {
			t.Errorf("%s when not installed: %v, want ErrNotInstalled", name, err)
		}
	}
}

func TestInstallSystemdNoStart(t *testing.T) {
	m, f := newManager(t, "linux")
	m.User = ""
	res, err := m.Install(false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Started || slices.Contains(f.calls, "systemctl --user restart dropgitbox.service") {
		t.Errorf("started with start=false: %+v, %q", res, f.calls)
	}
}

func TestInstallSystemdError(t *testing.T) {
	m, f := newManager(t, "linux")
	f.out["systemctl --user daemon-reload"] = "ERR Failed to connect to bus"
	_, err := m.Install(true)
	if err == nil || !strings.Contains(err.Error(), "systemd user session") {
		t.Errorf("error %v doesn't explain the missing user session", err)
	}
}

func TestInstallUsesPackagedUnit(t *testing.T) {
	m, f := newManager(t, "linux")
	m.Exe = PackagedBinary
	m.PathDirs = []string{"/usr/bin"}
	if err := writeFile(m.PackagedUnit(), "ExecStart=/usr/bin/dropgitbox watch\n"); err != nil {
		t.Fatal(err)
	}
	// A copy left by an earlier install would shadow the packaged unit.
	own, err := (&Manager{Role: Client, GOOS: "linux", Exe: "/x/dropgitbox"}).Render()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(m.File(), own); err != nil {
		t.Fatal(err)
	}

	res, err := m.Install(true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Wrote || res.File != m.PackagedUnit() {
		t.Errorf("result %+v, want the packaged unit", res)
	}
	if _, err := os.Stat(m.File()); !os.IsNotExist(err) {
		t.Errorf("own copy not removed: %v", err)
	}
	if !slices.Contains(f.calls, "systemctl --user enable dropgitbox.service") {
		t.Errorf("not enabled: %q", f.calls)
	}
	if st := m.Status(); st.File != m.PackagedUnit() || st.Command != "/usr/bin/dropgitbox watch" {
		t.Errorf("status %+v", st)
	}

	// Uninstalling disables the packaged unit, which stays.
	f.calls = nil
	file, err := m.Uninstall()
	if err != nil || file != "" {
		t.Fatalf("Uninstall = %q, %v", file, err)
	}
	if want := []string{"systemctl --user disable --now dropgitbox.service"}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}
}

func TestPackagedUnitNotUsedForOtherSettings(t *testing.T) {
	m, _ := newManager(t, "linux")
	m.Exe = PackagedBinary
	if err := writeFile(m.PackagedUnit(), ""); err != nil {
		t.Fatal(err)
	}
	m.ConfigFile = "/home/me/box.toml"
	if m.usePackaged() {
		t.Error("packaged unit used although it lacks --config")
	}
	m.ConfigFile = ""
	m.PathDirs = []string{"/nix/bin"}
	if m.usePackaged() {
		t.Error("packaged unit used although git is not on its PATH")
	}
}

func TestInstallLaunchd(t *testing.T) {
	m, f := newManager(t, "darwin")
	res, err := m.Install(true)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(m.Home, "Library", "LaunchAgents", Label+".plist")
	if res.File != want || !res.Wrote || !res.Started {
		t.Errorf("result %+v", res)
	}
	if _, err := os.Stat(filepath.Join(m.Home, "Library", "Logs")); err != nil {
		t.Errorf("log directory not made: %v", err)
	}
	wantCalls := []string{
		"launchctl bootout gui/501/" + Label,
		"launchctl bootstrap gui/501 " + want,
	}
	if !slices.Equal(f.calls, wantCalls) {
		t.Errorf("ran %q, want %q", f.calls, wantCalls)
	}

	f.out["launchctl print gui/501/"+Label] = "gui/501/" + Label + " = {\n\tactive count = 1\n\tstate = running\n}"
	if st := m.Status(); !st.Installed || st.Enabled != "loaded" || st.Active != "running" || st.Command != m.Exe+" watch" {
		t.Errorf("status %+v", st)
	}

	// Restart kicks it, or loads it when it isn't loaded.
	f.calls = nil
	f.out["launchctl kickstart -k gui/501/"+Label] = "ERR Could not find service"
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"launchctl kickstart -k gui/501/" + Label, "launchctl bootstrap gui/501 " + want}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}

	// Stop unloads it when loaded; Start kicks it, or loads it.
	f.calls = nil
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	f.out["launchctl kickstart gui/501/"+Label] = "ERR Could not find service"
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"launchctl print gui/501/" + Label, "launchctl bootout gui/501/" + Label,
		"launchctl kickstart gui/501/" + Label, "launchctl bootstrap gui/501 " + want,
	}; !slices.Equal(f.calls, want) {
		t.Errorf("ran %q, want %q", f.calls, want)
	}

	if file, err := m.Uninstall(); err != nil || file != want {
		t.Fatalf("Uninstall = %q, %v", file, err)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Errorf("agent still there: %v", err)
	}
	if st := m.Status(); st.Installed {
		t.Errorf("status after uninstall %+v", st)
	}
}

func TestRenderServer(t *testing.T) {
	m, _ := newManager(t, "linux")
	m.Role = Server
	m.Exe = "/usr/local/bin/dropgitbox"
	m.PathDirs = []string{"/usr/bin", "/usr/local/bin"}
	got, err := m.Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# Written by dropgitbox service install server",
		"`dropgitbox service uninstall server`",
		"ExecStart=/usr/local/bin/dropgitbox server --config /etc/dropgitbox/config.toml\n",
		"DynamicUser=yes\n",
		"ProtectHome=yes\n",
		"WantedBy=multi-user.target\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("server unit lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Environment=PATH") {
		t.Errorf("PATH set although nothing is missing from it:\n%s", got)
	}

	m.ConfigFile = "/srv/box/config.toml"
	if got, _ := m.Render(); !strings.Contains(got, "server --config /srv/box/config.toml\n") {
		t.Errorf("--config not passed:\n%s", got)
	}

	for _, exe := range []string{"/home/me/.local/bin/dropgitbox", "/root/go/bin/dropgitbox", "/run/user/1000/dropgitbox"} {
		m.Exe = exe
		if _, err := m.Render(); !errors.Is(err, ErrHomeBinary) {
			t.Errorf("%s: %v, want ErrHomeBinary", exe, err)
		}
	}
}

func TestInstallServer(t *testing.T) {
	m, f := newManager(t, "linux")
	m.Role, m.Exe = Server, "/usr/local/bin/dropgitbox"
	res, err := m.Install(true)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(m.Root, "etc", "systemd", "system", "dropgitbox-server.service")
	if res.File != want || !res.Wrote || !res.Started || res.LingerOff {
		t.Errorf("result %+v", res)
	}
	wantCalls := []string{
		"systemctl daemon-reload",
		"systemctl enable dropgitbox-server.service",
		"systemctl restart dropgitbox-server.service",
	}
	if !slices.Equal(f.calls, wantCalls) {
		t.Errorf("ran %q, want %q", f.calls, wantCalls)
	}
	if m.LogHint() != "journalctl -u dropgitbox-server -f" {
		t.Errorf("log hint %q", m.LogHint())
	}

	f.calls = nil
	f.out["systemctl is-active dropgitbox-server.service"] = "active"
	if st := m.Status(); !st.Installed || st.Active != "active" ||
		st.Command != "/usr/local/bin/dropgitbox server --config /etc/dropgitbox/config.toml" {
		t.Errorf("status %+v", st)
	}
	for _, verb := range []string{"stop", "start", "restart"} {
		f.calls = nil
		if err := m.control(verb); err != nil {
			t.Fatal(err)
		}
		if w := "systemctl " + verb + " dropgitbox-server.service"; !slices.Contains(f.calls, w) {
			t.Errorf("%s ran %q, want %q", verb, f.calls, w)
		}
	}

	f.calls = nil
	if file, err := m.Uninstall(); err != nil || file != want {
		t.Fatalf("Uninstall = %q, %v", file, err)
	}
	if w := []string{"systemctl disable --now dropgitbox-server.service", "systemctl daemon-reload"}; !slices.Equal(f.calls, w) {
		t.Errorf("ran %q, want %q", f.calls, w)
	}
	_, err = m.Uninstall()
	if !errors.Is(err, ErrNotInstalled) || err.Error() != "the dropgitbox server service is not installed" {
		t.Errorf("second Uninstall: %v", err)
	}
}

func TestInstallServerUsesPackagedUnit(t *testing.T) {
	m, _ := newManager(t, "linux")
	m.Role, m.Exe = Server, PackagedBinary
	if err := writeFile(m.PackagedUnit(), "ExecStart=/usr/bin/dropgitbox server --config /etc/dropgitbox/config.toml\n"); err != nil {
		t.Fatal(err)
	}
	res, err := m.Install(false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Wrote || res.File != m.PackagedUnit() {
		t.Errorf("result %+v, want the packaged unit", res)
	}
	m.ConfigFile = "/srv/box.toml"
	if m.usePackaged() {
		t.Error("packaged unit used with another config file")
	}
}
