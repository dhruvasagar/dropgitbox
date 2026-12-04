package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dhruvasagar/dropgitbox/internal/client"
	"github.com/dhruvasagar/dropgitbox/internal/config"
	"github.com/dhruvasagar/dropgitbox/internal/daemon"
	"github.com/dhruvasagar/dropgitbox/internal/service"
	"github.com/dhruvasagar/dropgitbox/packaging"
)

const serviceLong = `Install and control dropgitbox's two long-running processes as services, so
they start by themselves and restart if they fail:

  client   the sync daemon ("dropgitbox watch") of a device. It runs as you,
           from login on: a systemd user unit on Linux, a launchd agent on
           macOS.
  server   the server ("dropgitbox server"). It runs from boot on as a
           sandboxed systemd system service, on Linux. Use sudo.

"service install" works however dropgitbox was installed: the service runs
the dropgitbox binary that installs it. Run it again after moving or
upgrading the binary.`

func (a *app) serviceCmd() *cobra.Command {
	cmd := groupCmd(&cobra.Command{
		Use:   "service",
		Short: "Run the client or server as a service",
		Long:  serviceLong,
		Example: `  dropgitbox service install client
  sudo dropgitbox service install server --public-url https://box.example.com
  dropgitbox service status`,
	})
	cmd.AddCommand(a.serviceInstallCmd(), a.serviceStatusCmd(), a.serviceRestartCmd(),
		a.serviceStopCmd(), a.serviceStartCmd(), a.serviceUninstallCmd())
	return cmd
}

// roleArg validates the client|server argument.
func roleArg(optional bool) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 || len(args) == 0 && !optional {
			return usageErrorf("usage: %s", cmd.UseLine())
		}
		if len(args) == 1 && args[0] != string(service.Client) && args[0] != string(service.Server) {
			return usageErrorf("unknown service %q: use client or server", args[0])
		}
		return nil
	}
}

var roleNames = []string{string(service.Client), string(service.Server)}

func completeRole(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return roleNames, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) serviceInstallCmd() *cobra.Command {
	var noStart bool
	var publicURL string
	cmd := &cobra.Command{
		Use:   "install client|server",
		Short: "Install the client or server as a service and start it",
		Long: `Install the service, enable it so it starts by itself, and start it
(restarting it if it was running, so it runs this binary).

client: run it as the user who owns the synced repos, not as root. On Linux
it writes ~/.config/systemd/user/dropgitbox.service (or enables the unit
from the .deb/.rpm package when that already runs this binary); on macOS,
~/Library/LaunchAgents/com.github.dhruvasagar.dropgitbox.plist, logging to
~/Library/Logs/dropgitbox.log. The daemon uses the config file this command
uses (--config or $DROPGITBOX_CONFIG). Until this device has joined a
server and has repos to sync, the daemon exits and is retried every 30
seconds.

server: Linux with systemd, as root. It creates /etc/dropgitbox/config.toml
if it doesn't exist (--config picks another file), sets server.public_url
in it with --public-url, and writes
/etc/systemd/system/dropgitbox-server.service (or enables the packaged unit
when that already runs this binary). The service runs sandboxed as an
unprivileged user with its data in /var/lib/dropgitbox, so the binary can't
be in a home directory: install it to /usr/local/bin.

git's directory is added to the service's PATH when it isn't on it already.`,
		Example: `  dropgitbox service install client
  dropgitbox --config ~/box.toml service install client --no-start
  sudo dropgitbox service install server --public-url https://box.example.com`,
		Args:              roleArg(false),
		ValidArgsFunction: completeRole,
		RunE: func(cmd *cobra.Command, args []string) error {
			role := service.Role(args[0])
			if role == service.Client && cmd.Flags().Changed("public-url") {
				return usageErrorf("--public-url is for the server: dropgitbox service install server --public-url URL")
			}
			if role == service.Server {
				return a.installServer(publicURL, noStart)
			}
			return a.installClient(cmd.Context(), noStart)
		},
	}
	cmd.Flags().BoolVar(&noStart, "no-start", false, "install and enable the service, but don't start it now")
	cmd.Flags().StringVar(&publicURL, "public-url", "", "server: set server.public_url, the `URL` devices use to reach it")
	return cmd
}

func (a *app) installClient(ctx context.Context, noStart bool) error {
	if os.Geteuid() == 0 {
		return errors.New("the sync daemon runs as the user who owns the synced repos; " +
			"run `dropgitbox service install client` as that user, not as root")
	}
	m, err := a.serviceManager(service.Client, true)
	if err != nil {
		return err
	}
	// A daemon started by hand would stop the service's from starting.
	var manual *daemon.Status
	if !noStart && !m.Status().Installed {
		manual = liveDaemon(ctx)
	}
	res, err := m.Install(!noStart)
	if err != nil {
		return err
	}
	printInstalled(m, res, "whenever you log in")
	if manual != nil {
		fmt.Printf("\nNOTE: a daemon you started yourself is running (pid %d). Stop it; the service\n"+
			"starts its own within 30 seconds.\n", manual.PID)
	}
	if res.LingerOff {
		fmt.Printf("\nTo keep syncing while you are logged out (e.g. on a headless machine), run:\n"+
			"  sudo loginctl enable-linger %s\n", m.User)
	}
	if hint := setupHint(a.cfgPath); hint != "" {
		fmt.Println()
		fmt.Println(hint)
	}
	return nil
}

func printInstalled(m *service.Manager, res service.InstallResult, when string) {
	if res.Wrote {
		fmt.Println("Wrote", res.File)
	} else {
		fmt.Println("Using the packaged unit", res.File)
	}
	fmt.Println("Runs: ", strings.Join(m.Command(), " "))
	if res.Started {
		fmt.Printf("Enabled and started; it starts %s.\n", when)
	} else {
		fmt.Printf("Enabled; it starts %s, or now with `dropgitbox service start %s`.\n", when, m.Role)
	}
	fmt.Printf("Status: dropgitbox service status %s\n", m.Role)
	fmt.Println("Log:   ", m.LogHint())
}

// setupHint says what is left to do before the daemon has anything to sync.
func setupHint(cfgPath string) string {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return ""
	}
	switch {
	case cfg.Client.Server == "":
		return "This device hasn't joined a server yet. Until it has, the daemon retries every\n" +
			"30 seconds. Next:\n" +
			"  dropgitbox join INVITE\n" +
			"  dropgitbox repo add NAME ~/NAME"
	case len(cfg.Repos) == 0:
		return "No repos are configured yet; the daemon retries every 30 seconds until one\n" +
			"is. Next:\n" +
			"  dropgitbox repo add NAME ~/NAME"
	}
	return ""
}

func (a *app) installServer(publicURL string, noStart bool) error {
	m, err := a.serviceManager(service.Server, true)
	if err != nil {
		return err
	}
	if err := requireRoot(service.Server, "install"); err != nil {
		return err
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return service.ErrServerUnsupported
	}
	if publicURL != "" {
		if err := client.ValidServerURL(publicURL); err != nil {
			return usageErrorf("--public-url: %v", err)
		}
	}
	cfgFile := m.ConfigFile
	if service.InHome(cfgFile) {
		return fmt.Errorf("the server service can't read a config file in a home directory "+
			"(its sandbox hides /home and /root): %s", cfgFile)
	}
	if _, err := os.Stat(cfgFile); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(cfgFile), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(cfgFile, []byte(packaging.ServerConfig), 0o644); err != nil {
			return err
		}
		fmt.Println("Wrote", cfgFile)
	}
	if publicURL != "" {
		if err := config.SetServer(cfgFile, [][2]string{{"public_url", publicURL}}); err != nil {
			return err
		}
		fmt.Printf("Set public_url = %q in %s\n", publicURL, cfgFile)
	}

	res, err := m.Install(!noStart)
	if err != nil {
		return err
	}
	printInstalled(m, res, "at boot")
	if cfg, err := config.Load(cfgFile); err == nil && cfg.Server.PublicURL == "" {
		fmt.Printf("\nSet public_url in %s, the URL devices use to reach the server, then:\n"+
			"  sudo dropgitbox service restart server\n", cfgFile)
	}
	fmt.Println("Next, register a device: sudo dropgitbox device add NAME")
	return nil
}

// requireRoot refuses to change the server's service without root.
func requireRoot(role service.Role, verb string) error {
	if role == service.Server && os.Geteuid() != 0 {
		return fmt.Errorf("service %s server must run as root (sudo)", verb)
	}
	return nil
}

func (a *app) serviceUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall client|server",
		Short: "Stop a service and remove it",
		Long: `Stop the service, disable it so it no longer starts by itself, and remove
the file "service install" wrote. A unit from the .deb or .rpm package is
disabled; it is removed with the package.

Nothing else is removed: for the client, the synced repos, the config and
the token; for the server, /etc/dropgitbox and the data in
/var/lib/dropgitbox.`,
		Example: `  dropgitbox service uninstall client
  sudo dropgitbox service uninstall server`,
		Args:              roleArg(false),
		ValidArgsFunction: completeRole,
		RunE: func(_ *cobra.Command, args []string) error {
			role := service.Role(args[0])
			m, err := a.serviceManager(role, false)
			if err != nil {
				return err
			}
			if err := requireRoot(role, "uninstall"); err != nil {
				return err
			}
			file, err := m.Uninstall()
			if errors.Is(err, service.ErrNotInstalled) {
				fmt.Printf("The dropgitbox %s service is not installed.\n", role)
				return nil
			}
			if err != nil {
				return err
			}
			if file != "" {
				fmt.Printf("Stopped the %s service and removed %s\n", role, file)
			} else {
				fmt.Printf("Stopped and disabled the packaged %s service.\n", role)
			}
			return nil
		},
	}
}

func (a *app) serviceRestartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart client|server",
		Short: "Restart a service",
		Long: `Restart the service, or start it if it is stopped.

Restart it after upgrading dropgitbox, so the new version runs, and after
changing the config. For the client, also after "dropgitbox join --force",
since the daemon reads the token when it starts; changes to the list of
repos don't need a restart.`,
		Example: `  dropgitbox service restart client
  sudo dropgitbox service restart server`,
		Args:              roleArg(false),
		ValidArgsFunction: completeRole,
		RunE: func(_ *cobra.Command, args []string) error {
			return a.serviceControl(service.Role(args[0]), "restart", (*service.Manager).Restart, "Restarted")
		},
	}
}

func (a *app) serviceStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop client|server",
		Short: "Stop a service until it is started again",
		Long: `Stop the service. It stays stopped until "service start", or until it
would start by itself again: at the next login (client) or boot (server).

Stop the client to run "dropgitbox watch" in a terminal, or while moving a
repo's directory.`,
		Example: `  dropgitbox service stop client
  sudo dropgitbox service stop server`,
		Args:              roleArg(false),
		ValidArgsFunction: completeRole,
		RunE: func(_ *cobra.Command, args []string) error {
			return a.serviceControl(service.Role(args[0]), "stop", (*service.Manager).Stop, "Stopped")
		},
	}
}

func (a *app) serviceStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start client|server",
		Short: "Start a service",
		Long:  `Start the service if it isn't running.`,
		Example: `  dropgitbox service start client
  sudo dropgitbox service start server`,
		Args:              roleArg(false),
		ValidArgsFunction: completeRole,
		RunE: func(_ *cobra.Command, args []string) error {
			return a.serviceControl(service.Role(args[0]), "start", (*service.Manager).Start, "Started")
		},
	}
}

// serviceControl runs one of the Manager's control methods.
func (a *app) serviceControl(role service.Role, verb string, fn func(*service.Manager) error, done string) error {
	m, err := a.serviceManager(role, false)
	if err != nil {
		return err
	}
	if err := requireRoot(role, verb); err != nil {
		return err
	}
	if err := fn(m); err != nil {
		if errors.Is(err, service.ErrNotInstalled) {
			return fmt.Errorf("%w; install it with `dropgitbox service install %s`", err, role)
		}
		return err
	}
	fmt.Printf("%s the %s service. Log: %s\n", done, role, m.LogHint())
	return nil
}

func (a *app) serviceStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [client|server]",
		Short: "Show whether the services are installed and running",
		Long: `Show each service (or just the one named): its file, the command it runs,
whether it starts by itself, whether it is running, and where its log is.
For the client, it also shows the running sync daemon, and notes when that
is an older version than this binary.

For the state of the synced repos, use "dropgitbox status".`,
		Example: `  dropgitbox service status
  dropgitbox service status client`,
		Args:              roleArg(true),
		ValidArgsFunction: completeRole,
		RunE: func(cmd *cobra.Command, args []string) error {
			roles := service.Roles
			if len(args) == 1 {
				roles = []service.Role{service.Role(args[0])}
			}
			for _, role := range roles {
				if err := a.printServiceStatus(cmd.Context(), role); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func (a *app) printServiceStatus(ctx context.Context, role service.Role) error {
	title := strings.ToUpper(string(role[:1])) + string(role[1:]) + ":"
	m, err := a.serviceManager(role, false)
	if err != nil {
		return err
	}
	if err := m.Check(); err != nil {
		fmt.Printf("%-8s not supported here\n", title)
		return nil
	}
	st := m.Status()
	if !st.Installed {
		fmt.Printf("%-8s not installed\n", title)
	} else {
		fmt.Printf("%-8s %s\n", title, st.File)
		if st.Command != "" {
			fmt.Println("  Runs:    ", st.Command)
		}
		fmt.Println("  Enabled: ", st.Enabled)
		fmt.Println("  State:   ", st.Active)
		fmt.Println("  Log:     ", m.LogHint())
	}
	if role != service.Client {
		return nil
	}
	live := liveDaemon(ctx)
	if live == nil {
		fmt.Println("  Daemon:   not running")
		return nil
	}
	fmt.Printf("  Daemon:   running (pid %d, version %s, up %s)\n", live.PID, live.Version,
		time.Since(live.Started).Round(time.Second))
	if live.Version != version && st.Installed {
		fmt.Printf("  NOTE: this is dropgitbox %s; run `dropgitbox service restart client` to run it.\n", version)
	}
	return nil
}

func liveDaemon(ctx context.Context) *daemon.Status {
	c, err := daemon.Dial("")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	st, err := c.Status(ctx)
	if err != nil {
		return nil
	}
	return st
}

// serviceManager describes a role's service. forInstall also works out the
// binary, config file and PATH the service should use.
func (a *app) serviceManager(role service.Role, forInstall bool) (*service.Manager, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	m := &service.Manager{Role: role, GOOS: runtime.GOOS, UID: os.Getuid(), Home: home}
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		m.ConfigHome = d
	}
	if u, err := user.Current(); err == nil {
		m.User = u.Username
	}
	cfgFile := a.cfgPath
	if cfgFile == "" {
		cfgFile = os.Getenv(config.EnvConfig)
	}
	if cfgFile != "" {
		if cfgFile, err = filepath.Abs(config.ExpandHome(cfgFile)); err != nil {
			return nil, err
		}
		m.ConfigFile = cfgFile
	} else if role == service.Server {
		m.ConfigFile = service.ServerConfig
	}
	if !forInstall {
		return m, nil
	}
	if err := m.Check(); err != nil {
		return nil, err
	}
	if m.Exe, err = serviceExecutable(); err != nil {
		return nil, err
	}
	m.PathDirs = []string{filepath.Dir(m.Exe)}
	if git, err := exec.LookPath("git"); err == nil {
		if git, err = filepath.Abs(git); err == nil {
			m.PathDirs = append([]string{filepath.Dir(git)}, m.PathDirs...)
		}
	}
	return m, nil
}

// serviceExecutable is the path the service should run dropgitbox from:
// this binary, by the name it has on PATH when that is the same file (a
// Homebrew-style symlink keeps working after an upgrade).
func serviceExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("finding the dropgitbox binary: %w", err)
	}
	if p, err := exec.LookPath("dropgitbox"); err == nil {
		if p, err = filepath.Abs(p); err == nil && sameFile(p, exe) {
			exe = p
		}
	}
	if strings.Contains(exe, string(filepath.Separator)+"go-build") {
		return "", errors.New("this dropgitbox is a temporary `go run` build; install it first " +
			"(go install ./cmd/dropgitbox), then run `dropgitbox service install`")
	}
	return exe, nil
}

func sameFile(a, b string) bool {
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && os.SameFile(fa, fb)
}
