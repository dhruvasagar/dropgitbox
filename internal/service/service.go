// Package service installs and controls dropgitbox's two long-running
// processes as services:
//
//   - the client: the per-user sync daemon (`dropgitbox watch`), as a
//     systemd user unit on Linux or a launchd agent on macOS;
//   - the server (`dropgitbox server`), as a sandboxed systemd system unit
//     on Linux.
//
// The units and the agent are the ones shipped in packaging/, with the
// paths of this installation filled in.
package service

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dhruvasagar/dropgitbox/packaging"
)

// Role says which service a Manager handles.
type Role string

const (
	Client Role = "client"
	Server Role = "server"
)

// Roles lists the roles, in the order they are shown.
var Roles = []Role{Client, Server}

const (
	// ClientUnit is the client's systemd user unit.
	ClientUnit = "dropgitbox.service"
	// ServerUnit is the server's systemd system unit.
	ServerUnit = "dropgitbox-server.service"
	// Label is the client's launchd agent label.
	Label = "com.github.dhruvasagar.dropgitbox"
	// PackagedBinary is the binary the packaged units run.
	PackagedBinary = "/usr/bin/dropgitbox"
	// ServerConfig is the server config file the packaged unit uses.
	ServerConfig = "/etc/dropgitbox/config.toml"

	// header marks the files this package writes.
	header = "Written by dropgitbox service install"
)

// systemdPath is the PATH systemd gives services by default; launchdPath
// is the one the agent template sets.
var (
	systemdPath = []string{"/usr/local/sbin", "/usr/local/bin", "/usr/sbin", "/usr/bin", "/sbin", "/bin"}
	launchdPath = []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"}
)

var (
	// ErrUnsupported is returned for the client on systems with neither
	// systemd nor launchd.
	ErrUnsupported = errors.New("installing the client service needs Linux (systemd) or macOS (launchd)")
	// ErrServerUnsupported is returned for the server on systems without
	// systemd.
	ErrServerUnsupported = errors.New("installing the server service needs Linux with systemd; " +
		"elsewhere, run `dropgitbox server` in the foreground")
	// ErrNotInstalled is matched by the error returned when a service to
	// act on is not installed.
	ErrNotInstalled = errors.New("service not installed")
	// ErrHomeBinary is returned when the server service would run a binary
	// that its sandbox hides.
	ErrHomeBinary = errors.New("the server service can't run a binary in a home directory " +
		"(its sandbox hides /home and /root); install dropgitbox to /usr/local/bin first")
)

type notInstalledError struct{ role Role }

func (e notInstalledError) Error() string {
	return fmt.Sprintf("the dropgitbox %s service is not installed", e.role)
}
func (e notInstalledError) Is(target error) bool { return target == ErrNotInstalled }

// Manager installs and controls one role's service.
type Manager struct {
	Role Role
	// GOOS selects systemd ("linux") or launchd ("darwin").
	GOOS string
	UID  int
	// User is the login name, for the client's loginctl linger check.
	User string
	Home string
	// ConfigHome is $XDG_CONFIG_HOME, or empty for ~/.config.
	ConfigHome string
	// Exe is the absolute path of the dropgitbox binary the service runs.
	Exe string
	// ConfigFile is passed to the process with --config: for the client
	// only if set, for the server always (default ServerConfig).
	ConfigFile string
	// PathDirs are directories the process needs on its PATH (git's, and
	// dropgitbox's own for hook scripts). Those not already on the
	// service's default PATH are put in front of it.
	PathDirs []string
	// Root is prefixed to system paths (/etc, /usr/lib); for tests.
	Root string
	// Run runs a command and returns its combined output. Default: exec.
	Run func(name string, args ...string) (string, error)
}

func (m *Manager) run(name string, args ...string) (string, error) {
	if m.Run != nil {
		return m.Run(name, args...)
	}
	out, err := exec.Command(name, args...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		if s != "" {
			err = fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, s)
		} else {
			err = fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
		}
	}
	return s, err
}

// Check reports whether this role's service is supported here.
func (m *Manager) Check() error {
	switch {
	case m.Role == Server && m.GOOS != "linux":
		return ErrServerUnsupported
	case m.Role == Server:
		return nil
	case m.GOOS == "linux" || m.GOOS == "darwin":
		return nil
	}
	return ErrUnsupported
}

func (m *Manager) launchd() bool { return m.Role == Client && m.GOOS == "darwin" }

func (m *Manager) unit() string {
	if m.Role == Server {
		return ServerUnit
	}
	return ClientUnit
}

func (m *Manager) serverConfig() string {
	if m.ConfigFile != "" {
		return m.ConfigFile
	}
	return ServerConfig
}

// PackagedUnit is where the .deb and .rpm packages install the unit.
func (m *Manager) PackagedUnit() string {
	if m.Role == Server {
		return filepath.Join(m.Root, "/usr/lib/systemd/system", ServerUnit)
	}
	return filepath.Join(m.Root, "/usr/lib/systemd/user", ClientUnit)
}

// File is the path of the unit or agent file that Install writes.
func (m *Manager) File() string {
	switch {
	case m.Role == Server:
		return filepath.Join(m.Root, "/etc/systemd/system", ServerUnit)
	case m.launchd():
		return filepath.Join(m.Home, "Library", "LaunchAgents", Label+".plist")
	}
	base := m.ConfigHome
	if base == "" {
		base = filepath.Join(m.Home, ".config")
	}
	return filepath.Join(base, "systemd", "user", ClientUnit)
}

// LogFile is where the macOS agent logs; elsewhere the log is in the
// journal.
func (m *Manager) LogFile() string {
	return filepath.Join(m.Home, "Library", "Logs", "dropgitbox.log")
}

// LogHint is a command that follows the service's log.
func (m *Manager) LogHint() string {
	switch {
	case m.Role == Server:
		return "journalctl -u dropgitbox-server -f"
	case m.launchd():
		return "tail -f " + m.LogFile()
	}
	return "journalctl --user -u dropgitbox -f"
}

func (m *Manager) target() string { return fmt.Sprintf("gui/%d/%s", m.UID, Label) }

// Command is the service's command line.
func (m *Manager) Command() []string {
	if m.Role == Server {
		return []string{m.Exe, "server", "--config", m.serverConfig()}
	}
	args := []string{m.Exe}
	if m.ConfigFile != "" {
		args = append(args, "--config", m.ConfigFile)
	}
	return append(args, "watch")
}

// templateExec is the ExecStart line of the packaged unit.
func (m *Manager) templateExec() string {
	if m.Role == Server {
		return "ExecStart=" + PackagedBinary + " server --config " + ServerConfig
	}
	return "ExecStart=" + PackagedBinary + " watch"
}

// path is the PATH for the service: base, with the PathDirs it lacks in
// front, or "" when base already has them all.
func (m *Manager) path(base []string) string {
	var extra []string
	for _, d := range m.PathDirs {
		if d != "" && !slices.Contains(base, d) && !slices.Contains(extra, d) {
			extra = append(extra, d)
		}
	}
	if len(extra) == 0 {
		return ""
	}
	return strings.Join(append(extra, base...), ":")
}

// usePackaged reports whether the unit installed by the package already
// runs exactly what Install would, so no file of our own is needed.
func (m *Manager) usePackaged() bool {
	if m.launchd() || m.Exe != PackagedBinary || m.path(systemdPath) != "" {
		return false
	}
	if m.Role == Server && m.serverConfig() != ServerConfig || m.Role == Client && m.ConfigFile != "" {
		return false
	}
	_, err := os.Stat(m.PackagedUnit())
	return err == nil
}

// InHome reports whether path is somewhere the server's sandbox
// (ProtectHome=yes) hides.
func InHome(path string) bool {
	for _, d := range []string{"/home/", "/root/", "/run/user/"} {
		if strings.HasPrefix(path, d) {
			return true
		}
	}
	return false
}

// Render returns the unit (Linux) or agent (macOS) file for this
// installation.
func (m *Manager) Render() (string, error) {
	if err := m.Check(); err != nil {
		return "", err
	}
	if !filepath.IsAbs(m.Exe) {
		return "", fmt.Errorf("the dropgitbox binary's path must be absolute: %q", m.Exe)
	}
	if m.Role == Server && InHome(m.Exe) {
		return "", ErrHomeBinary
	}
	if m.launchd() {
		return m.renderLaunchd()
	}
	return m.renderSystemd()
}

func (m *Manager) renderSystemd() (string, error) {
	tmpl, execLine := packaging.SystemdUserUnit, m.templateExec()
	if m.Role == Server {
		tmpl = packaging.SystemdServerUnit
	}
	if !strings.Contains(tmpl, execLine+"\n") {
		return "", fmt.Errorf("%s template lacks its ExecStart line", m.unit())
	}
	var args []string
	for _, a := range m.Command() {
		args = append(args, systemdQuote(strings.ReplaceAll(a, "$", "$$")))
	}
	lines := "ExecStart=" + strings.Join(args, " ")
	if p := m.path(systemdPath); p != "" {
		// git and hook commands are looked up on PATH.
		lines += "\nEnvironment=" + systemdQuote("PATH="+p)
	}
	body := strings.Replace(stripComments(tmpl, "#"), execLine, lines, 1)
	return fmt.Sprintf("# %s %s; run it again to update this file,\n"+
		"# or `dropgitbox service uninstall %s` to remove it.\n%s", header, m.Role, m.Role, body), nil
}

// stripComments drops the comment lines at the top of a file.
func stripComments(s, prefix string) string {
	for strings.HasPrefix(s, prefix) {
		_, s, _ = strings.Cut(s, "\n")
	}
	return s
}

// systemdQuote quotes a word for an ExecStart= or Environment= line, with
// specifiers (%) escaped so they are taken literally. (ExecStart= also
// expands $VARS; its caller escapes those.)
func systemdQuote(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	if s != "" && !strings.ContainsAny(s, " \t\"'\\;") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

var plistComment = regexp.MustCompile(`(?m)^<!--.*-->\n`)

func (m *Manager) renderLaunchd() (string, error) {
	tmpl := packaging.LaunchdAgent
	const bin, watch = "<string>@BINDIR@/dropgitbox</string>", "<string>watch</string>"
	const pathLine = "<string>" + "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin" + "</string>"
	for _, want := range []string{bin, watch, pathLine, "@LOGDIR@"} {
		if !strings.Contains(tmpl, want) {
			return "", fmt.Errorf("launchd agent template lacks %s", want)
		}
	}
	indent := "\n    "
	args := "<string>" + xmlEscape(m.Exe) + "</string>"
	if m.ConfigFile != "" {
		args += indent + "<string>--config</string>" + indent + "<string>" + xmlEscape(m.ConfigFile) + "</string>"
	}
	r := []string{
		bin, args,
		"@LOGDIR@", xmlEscape(filepath.Dir(m.LogFile())),
	}
	if p := m.path(launchdPath); p != "" {
		r = append(r, pathLine, "<string>"+xmlEscape(p)+"</string>")
	}
	body := strings.NewReplacer(r...).Replace(tmpl)
	// The header goes after the XML declaration and doctype.
	body = plistComment.ReplaceAllLiteralString(body,
		"<!-- "+header+" client; run it again to update this file. -->\n")
	return body, nil
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// InstallResult says what Install did.
type InstallResult struct {
	// File is the unit or agent file in use.
	File string
	// Wrote is false when the packaged unit was used as is.
	Wrote bool
	// Started is true when the service was (re)started.
	Started bool
	// LingerOff is true for the client on Linux when the user's services
	// stop at logout.
	LingerOff bool
}

// Install writes the unit or agent, enables it so it starts at login (the
// client) or boot (the server), and (with start) starts it, restarting it
// if it was running.
func (m *Manager) Install(start bool) (InstallResult, error) {
	var res InstallResult
	if err := m.Check(); err != nil {
		return res, err
	}
	if m.launchd() {
		return m.installLaunchd(start)
	}
	file := m.File()
	if m.usePackaged() {
		res.File = m.PackagedUnit()
		// A copy of our own would shadow the packaged unit; drop it.
		if ours(file) {
			if err := os.Remove(file); err != nil {
				return res, err
			}
		}
	} else {
		content, err := m.Render()
		if err != nil {
			return res, err
		}
		if err := writeFile(file, content); err != nil {
			return res, err
		}
		res.File, res.Wrote = file, true
	}
	if _, err := m.systemctl("daemon-reload"); err != nil {
		return res, err
	}
	if _, err := m.systemctl("enable", m.unit()); err != nil {
		return res, err
	}
	if start {
		if _, err := m.systemctl("restart", m.unit()); err != nil {
			return res, err
		}
		res.Started = true
	}
	if m.Role == Client && m.User != "" {
		if out, err := m.run("loginctl", "show-user", m.User, "--property=Linger", "--value"); err == nil {
			res.LingerOff = out == "no"
		}
	}
	return res, nil
}

func (m *Manager) systemctlArgs(args ...string) []string {
	if m.Role == Client {
		return append([]string{"--user"}, args...)
	}
	return args
}

func (m *Manager) systemctl(args ...string) (string, error) {
	out, err := m.run("systemctl", m.systemctlArgs(args...)...)
	if err != nil {
		if m.Role == Client {
			return out, fmt.Errorf("%w\n(is a systemd user session running? Without one, start `dropgitbox watch` "+
				"from your login session's startup programs instead)", err)
		}
		return out, err
	}
	return out, nil
}

func (m *Manager) installLaunchd(start bool) (InstallResult, error) {
	res := InstallResult{File: m.File()}
	content, err := m.Render()
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(filepath.Dir(m.LogFile()), 0o755); err != nil {
		return res, err
	}
	if err := writeFile(res.File, content); err != nil {
		return res, err
	}
	res.Wrote = true
	if start {
		// Unload any running copy first, so the new file takes effect.
		_, _ = m.run("launchctl", "bootout", m.target())
		if _, err := m.run("launchctl", "bootstrap", fmt.Sprintf("gui/%d", m.UID), res.File); err != nil {
			return res, err
		}
		res.Started = true
	}
	return res, nil
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ours reports whether path is a file that Install wrote.
func ours(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && bytes.Contains(data, []byte(header))
}

// Uninstall stops the service, disables it, and removes the file Install
// wrote. It returns that file, or "" if only the packaged unit was
// disabled.
func (m *Manager) Uninstall() (string, error) {
	if err := m.Check(); err != nil {
		return "", err
	}
	file := m.File()
	_, statErr := os.Stat(file)
	exists := statErr == nil
	if m.launchd() {
		if !exists {
			return "", notInstalledError{m.Role}
		}
		_, _ = m.run("launchctl", "bootout", m.target())
		return file, os.Remove(file)
	}
	_, pkgErr := os.Stat(m.PackagedUnit())
	if !exists && pkgErr != nil {
		return "", notInstalledError{m.Role}
	}
	if _, err := m.systemctl("disable", "--now", m.unit()); err != nil {
		return "", err
	}
	if !exists {
		return "", nil
	}
	if err := os.Remove(file); err != nil {
		return "", err
	}
	_, err := m.systemctl("daemon-reload")
	return file, err
}

// control runs a systemctl verb, or a launchctl fallback chain on macOS.
func (m *Manager) control(verb string) error {
	if err := m.Check(); err != nil {
		return err
	}
	if !m.installed() {
		return notInstalledError{m.Role}
	}
	if !m.launchd() {
		_, err := m.systemctl(verb, m.unit())
		return err
	}
	load := func() error {
		_, err := m.run("launchctl", "bootstrap", fmt.Sprintf("gui/%d", m.UID), m.File())
		return err
	}
	switch verb {
	case "restart":
		if _, err := m.run("launchctl", "kickstart", "-k", m.target()); err == nil {
			return nil
		}
		return load() // not loaded: loading starts it
	case "start":
		if _, err := m.run("launchctl", "kickstart", m.target()); err == nil {
			return nil
		}
		return load()
	default: // stop
		// Unloading is what stops a KeepAlive agent; it is loaded again at
		// the next login. Not being loaded already is fine.
		if _, err := m.run("launchctl", "print", m.target()); err != nil {
			return nil
		}
		_, err := m.run("launchctl", "bootout", m.target())
		return err
	}
}

// installed reports whether the unit or agent file exists.
func (m *Manager) installed() bool {
	files := []string{m.File()}
	if !m.launchd() {
		files = append(files, m.PackagedUnit())
	}
	for _, f := range files {
		if _, err := os.Stat(f); err == nil {
			return true
		}
	}
	return false
}

// Restart restarts the service (starting it if it is stopped).
func (m *Manager) Restart() error { return m.control("restart") }

// Start starts the service if it isn't running.
func (m *Manager) Start() error { return m.control("start") }

// Stop stops the service until it is started again, or until the next
// login (client) or boot (server).
func (m *Manager) Stop() error { return m.control("stop") }

// Info describes the installed service.
type Info struct {
	Installed bool
	// File is the unit or agent file (the packaged unit, if that is used).
	File string
	// Command is the command line in the file, if it could be read.
	Command string
	// Enabled says whether it starts by itself: systemd's is-enabled state
	// ("enabled", "disabled", ...), or on macOS "loaded" / "not loaded".
	Enabled string
	// Active is the service's state: systemd's is-active ("active",
	// "inactive", "failed", ...) or launchd's ("running", "not running", ...).
	Active string
}

var launchdState = regexp.MustCompile(`(?m)^\s*state = (.+)$`)

// Status reports whether the service is installed, enabled and running.
func (m *Manager) Status() Info {
	var st Info
	if m.Check() != nil {
		return st
	}
	if m.launchd() {
		st.File = m.File()
		if _, err := os.Stat(st.File); err != nil {
			return st
		}
		st.Installed = true
		st.Command = readCommand(st.File)
		out, err := m.run("launchctl", "print", m.target())
		if err != nil {
			st.Enabled, st.Active = "not loaded", "not running"
			return st
		}
		st.Enabled, st.Active = "loaded", "not running"
		if mm := launchdState.FindStringSubmatch(out); mm != nil {
			st.Active = strings.TrimSpace(mm[1])
		}
		return st
	}
	for _, f := range []string{m.File(), m.PackagedUnit()} {
		if _, err := os.Stat(f); err == nil {
			st.Installed, st.File = true, f
			break
		}
	}
	if !st.Installed {
		return st
	}
	st.Command = readCommand(st.File)
	// Both exit non-zero for "disabled" and "inactive" but still print it.
	st.Enabled, _ = m.run("systemctl", m.systemctlArgs("is-enabled", m.unit())...)
	st.Active, _ = m.run("systemctl", m.systemctlArgs("is-active", m.unit())...)
	st.Enabled, st.Active = firstLine(st.Enabled), firstLine(st.Active)
	return st
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if l == "" {
		return "unknown"
	}
	return l
}

var (
	execStart  = regexp.MustCompile(`(?m)^ExecStart=(.*)$`)
	plistArgs  = regexp.MustCompile(`(?s)<key>ProgramArguments</key>\s*<array>(.*?)</array>`)
	plistValue = regexp.MustCompile(`<string>(.*?)</string>`)
)

// readCommand extracts the command line from a unit or agent file.
func readCommand(file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	if m := execStart.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	m := plistArgs.FindSubmatch(data)
	if m == nil {
		return ""
	}
	var args []string
	for _, v := range plistValue.FindAllSubmatch(m[1], -1) {
		s := unescapeXML(string(v[1]))
		if strings.ContainsAny(s, " \t") {
			s = strconv.Quote(s)
		}
		args = append(args, s)
	}
	return strings.Join(args, " ")
}

func unescapeXML(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#34;", `"`, "&#39;", "'", "&amp;", "&").Replace(s)
}
