# Setting up a device

This guide takes a device, such as a laptop, a desktop or a work machine,
from nothing to syncing in the background. It is the device side of
[deployment](deployment.md): set up the server first, then follow these
steps on every device. Day-to-day use (status, conflicts, moving repos) is
in [using a device](devices.md).

A device needs:

- **Linux or macOS**, amd64 or arm64, with **git 2.28+**.
- **Outbound access to the server's URL.** Devices open no ports, so they
  work behind NAT, on hotel Wi-Fi or on mobile data. If the server is on a
  tailnet, the device must be on it too.
- **An invite**, made on the server with `sudo dropgitbox device add NAME`.

The steps are: install dropgitbox, join the server, choose repos, and run
the sync daemon as a service so syncing carries on in the background
whenever you're logged in.

```
 device
┌──────────────────────────────────────────────────────────────────────┐
│ ~/.config/dropgitbox/config.toml   server, device name, [[repos]]    │
│ ~/.config/dropgitbox/token         this device's token (mode 0600)   │
│                                                                      │
│ systemd user unit / launchd agent                                    │
│   └─ dropgitbox watch ── fsnotify, auto-commit ──► HTTPS ──► server  │
│        ~/Notes/.git, ~/Box/.git, ...  (one directory per repo)       │
└──────────────────────────────────────────────────────────────────────┘
```

## 1. Install dropgitbox

Pick one:

```sh
# Any Linux or macOS machine: installs to ~/.local/bin
curl -fsSL https://raw.githubusercontent.com/dhruvasagar/dropgitbox/main/install.sh | sh

# Debian/Ubuntu, Fedora/RHEL (from the releases page)
sudo apt install ./dropgitbox_<version>_amd64.deb
sudo dnf install ./dropgitbox-<version>-1.x86_64.rpm

# From source
go install github.com/dhruvasagar/dropgitbox/cmd/dropgitbox@latest
```

Run `install.sh` as yourself, not with `sudo`: the client lives in your
home directory. If it says `~/.local/bin` is not on your `PATH`, add it in
your shell's startup file. The installer's options are listed in
[deployment](deployment.md#2-set-up-the-server-node). With `--service` it
also does step 4 for you.

Check git:

```sh
git --version     # 2.28 or newer
```

On macOS, git comes with the Xcode command line tools
(`xcode-select --install`) or Homebrew (`brew install git`). On older Linux
distributions, the git in the package manager may be too old. On Ubuntu,
the `git-core/ppa` PPA has current versions.

## 2. Join the server

Run the invite that `device add` printed on the server:

```sh
dropgitbox join dgb1.eyJ...
```

This saves the server URL and device name to
`~/.config/dropgitbox/config.toml`, and the token to
`~/.config/dropgitbox/token`, readable only by you. It then lists the repos
already on the server. See [joining a server](devices.md#joining-a-server)
for the options.

## 3. Choose repos

For each repo to sync, existing or new:

```sh
dropgitbox repo add Notes ~/Notes
```

`repo add NAME [DIR]` creates the repo on the server if needed, downloads
its history into DIR, and adds it to `[[repos]]` in the config, which is
the list the daemon syncs. Without DIR, the repo goes in `./NAME`; to sync
a directory that already exists, name it (`.` for the current one).
`dropgitbox repo list` shows what's on the server. See
[choosing repos](devices.md#choosing-repos).

**Setting up another device quickly:** the config file holds no secrets.
Copy its `[[repos]]` list from an existing device (or keep the file in your
dotfiles), `join`, and skip this step: the daemon sets up every listed repo
when it starts.

## 4. Run the sync daemon as a service

`dropgitbox watch` is the daemon that keeps every repo in sync. To have it
start whenever you log in, and restart if it fails, install it as a
service:

```console
$ dropgitbox service install client
Wrote /home/me/.config/systemd/user/dropgitbox.service
Runs:  /home/me/.local/bin/dropgitbox watch
Enabled and started; it starts whenever you log in.
Status: dropgitbox service status client
Log:    journalctl --user -u dropgitbox -f
```

Run it as yourself, the user who owns the repos' directories, never with
`sudo`. It works however dropgitbox was installed:

| | Linux | macOS |
| --- | --- | --- |
| Service | systemd user unit `dropgitbox.service` | launchd agent `com.github.dhruvasagar.dropgitbox` |
| File | `~/.config/systemd/user/dropgitbox.service` | `~/Library/LaunchAgents/com.github.dhruvasagar.dropgitbox.plist` |
| Log | `journalctl --user -u dropgitbox` | `~/Library/Logs/dropgitbox.log` |
| Restarts after a failure | after 30 seconds | after 30 seconds |

The service runs the `dropgitbox` binary that installed it, by the path
you run it from (so a Homebrew-style symlink keeps working across
upgrades). With the `.deb` or `.rpm` package, the package already ships
the unit, in `/usr/lib/systemd/user/`, and `service install client` just
enables it.

`service install client` also:

- passes `--config FILE` to the daemon if you use a config file other than
  the default (`dropgitbox --config FILE service install client`, or
  `$DROPGITBOX_CONFIG`);
- puts git's directory, and dropgitbox's own, on the service's `PATH` when
  they aren't on the default one (`/usr/local/bin:/usr/bin:/bin`, plus
  `/opt/homebrew/bin` on macOS), so a git from Nix, Linuxbrew or `~/bin`
  is found;
- restarts the daemon if it was running, so the new binary and settings
  take effect. Running it again is how you update the service.

You can install the service before joining or choosing repos.
`install.sh --service` does exactly that. Until there is something to
sync, the daemon exits and the service retries every 30 seconds.
`service install client` tells you what's left to do. `--no-start` enables
the service without starting it now.

(The server node has its own service, `dropgitbox service install server`;
see [deployment](deployment.md#2-set-up-the-server-node). This guide is
only about the client.)

### Check that it's running

```console
$ dropgitbox service status
Client:  /home/me/.config/systemd/user/dropgitbox.service
  Runs:     /home/me/.local/bin/dropgitbox watch
  Enabled:  enabled
  State:    active
  Log:      journalctl --user -u dropgitbox -f
  Daemon:   running (pid 4242, version 0.3.0, up 3h2m)
Server:  not installed

$ dropgitbox status          # the repos, as the daemon sees them
```

`service status` is about the services (`service status client` shows just
this one); `dropgitbox status` is about the repos. If the client service's
`State` is `failed` or `activating`, or the daemon isn't running, read the
log. The common causes are listed [below](#when-the-service-doesnt-stay-up).

### Controlling it

| To | Run |
| --- | --- |
| Restart (after an upgrade, or `join --force`) | `dropgitbox service restart client` |
| Stop until the next login | `dropgitbox service stop client` |
| Start again | `dropgitbox service start client` |
| Follow the log | `journalctl --user -u dropgitbox -f` / `tail -f ~/Library/Logs/dropgitbox.log` |
| Remove it | `dropgitbox service uninstall client` |

These work on both systems. The usual tools work too: `systemctl --user`
and `launchctl`.

Only one daemon runs per user. To watch it in a terminal, for example with
`-v` for a detailed log, `dropgitbox service stop client` first, then run
`dropgitbox watch -v`, and `dropgitbox service start client` when you're
done.

### Keep syncing while logged out (Linux)

A systemd user service runs while you have a login session. On a machine
that nobody logs in to, such as a home server or a VM, let your services
run from boot:

```sh
sudo loginctl enable-linger $USER
```

`service install client` reminds you of this when lingering is off. On
macOS, a launch agent runs only while you're logged in.

### Desktop notifications

The daemon sends desktop notifications for conflicts and lost
connections. On Linux these go through the session D-Bus, which systemd
user services reach (on most desktops, through `$XDG_RUNTIME_DIR/bus`). On
macOS they go through Notification Center. Check them with
`dropgitbox notify test`. On a headless machine there is no desktop to
notify; use a [hook command](notifications.md#hook-command) instead.

### Changing how the daemon runs

The daemon's timing and notifications are [config settings](configuration.md)
(`client.debounce`, `client.poll`, `[notify]`, ...). The daemon reads them
when it starts, so run `dropgitbox service restart client` after changing
them. The repo list is the exception: changes to `[[repos]]` take effect
within seconds, without a restart.

`service install client` rewrites its file each time, so make other
changes on Linux with a drop-in, which it leaves alone:

```sh
systemctl --user edit dropgitbox
```

```ini
[Service]
# For example, a variable a hook command needs:
Environment=NTFY_TOPIC=my-box
```

On macOS, edit the plist and run `dropgitbox service restart client`.
Running `service install client` again overwrites the plist.

### Without systemd or launchd

`service install client` needs a systemd user session on Linux. Without
one:

- **WSL**: turn systemd on. Add the following to `/etc/wsl.conf`, then run
  `wsl --shutdown` from Windows:

  ```ini
  [boot]
  systemd=true
  ```

- **Another init system, or a desktop without systemd**: start the daemon
  with your session, for example with an XDG autostart entry,
  `~/.config/autostart/dropgitbox.desktop`:

  ```ini
  [Desktop Entry]
  Type=Application
  Name=dropgitbox
  Exec=dropgitbox watch
  ```

  or from your window manager's startup file. Nothing restarts it if it
  exits, so check `dropgitbox status` now and then.

### Managing the unit yourself

To manage the service with your own tooling, such as dotfiles or Home
Manager, use the files `service install client` is based on. They are in
the release archive and the repository:

- [`packaging/systemd/dropgitbox.service`](../packaging/systemd/dropgitbox.service):
  change `ExecStart=` to your binary's path, put it in
  `~/.config/systemd/user/`, then
  `systemctl --user daemon-reload && systemctl --user enable --now dropgitbox`.
- [`packaging/launchd/com.github.dhruvasagar.dropgitbox.plist`](../packaging/launchd/com.github.dhruvasagar.dropgitbox.plist):
  replace `@BINDIR@` with the binary's directory and `@LOGDIR@` with
  `~/Library/Logs` (spelled out in full), put it in
  `~/Library/LaunchAgents/`, then
  `launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.github.dhruvasagar.dropgitbox.plist`.

`dropgitbox service status`, and `service restart|stop|start client`, work
with these too.

## 5. Check the whole setup

On the device:

```sh
dropgitbox service status client   # Daemon: running
dropgitbox status                  # every repo: State: in sync
echo hello > ~/Notes/test.txt
dropgitbox status                  # a few seconds later: in sync again, Ahead 0
```

and on the server, `sudo dropgitbox device list` shows the device with a
recent push. Repeat for each device. A change on one device appears on
the others within seconds.

## Upgrading

Install the new version the same way as the old one (re-run `install.sh`,
install the new package, or `go install` again), then:

```sh
dropgitbox service restart client
```

Packages don't restart user services, so the old daemon keeps running
until you do. `dropgitbox service status` notes when the running daemon is
a different version from the installed binary. If the binary moved, for
example from `go install` to a package, run
`dropgitbox service install client` again to point the service at the new
path.

Devices and the server can be upgraded independently. `device list` on
the server shows each device's version.

## Removing a device

```sh
dropgitbox service uninstall client
```

stops the daemon and removes its service. Then remove the binary or the
package. The repos' directories stay as they are, with their history in
`.git`, and `~/.config/dropgitbox` keeps the config and token; delete those
if you don't need them. On the server, `sudo dropgitbox device revoke NAME`
stops the device's token from working.

## When the service doesn't stay up

`dropgitbox service status client` shows `failed`, or keeps showing
`activating`, or `Daemon: not running`. The log says why:

| In the log | Fix |
| --- | --- |
| `not a dropgitbox repo (run dropgitbox repo add first)`, then `(or pass --dir, or list repos in the config ...)` | No repos are configured yet: `join`, then `repo add`. If you did, the service is reading a different config file. Check `dropgitbox config`, and run `service install client` again with the same `--config` |
| `skipping repo ... no server configured`, then `none of the configured repos could be opened` | Repos are listed in the config, but this device hasn't joined a server: run `dropgitbox join` |
| `a dropgitbox daemon is already running (pid N)` | A `dropgitbox watch` started in a terminal is running. Stop it; the service starts within 30 seconds |
| `exec: "git": executable file not found in $PATH`, or `notify.command: ... not found` | It isn't on the service's `PATH`. Run `service install client` again from a shell where `git` (or the hook) is on `PATH`, or give the hook's full path in the config |
| `Failed to connect to bus` (from `service install client`) | No systemd user session; see [without systemd](#without-systemd-or-launchd) |

A daemon whose token was rotated or revoked keeps running and shows
`ACCESS DENIED` in `dropgitbox status`. See
[when the token changes](devices.md#when-the-token-changes). Likewise, a
repo deleted on the server shows as `STOPPED` while the others carry on;
see [when a repo is deleted on the server](devices.md#when-a-repo-is-deleted-on-the-server).

More messages are in [troubleshooting](troubleshooting.md).
