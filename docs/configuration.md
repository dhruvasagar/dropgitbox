# Configuration

dropgitbox reads one TOML file, with a table for the server node, one for
devices, one for notifications, and a list of synced repos. A machine
only needs the parts for its role. You rarely have to edit it by hand:
`join` and `repo add` fill in the device parts, and
`service install server` (or the server package) writes a minimal server
config.
[`packaging/config.example.toml`](../packaging/config.example.toml)
lists every setting with comments.

## Where it's read from

The first of these that exists is used:

1. `--config FILE`, or `$DROPGITBOX_CONFIG`
2. `$XDG_CONFIG_HOME/dropgitbox/config.toml`, by default
   `~/.config/dropgitbox/config.toml` (on macOS too)
3. `$XDG_CONFIG_DIRS/dropgitbox/config.toml`, by default
   `/etc/xdg/dropgitbox/config.toml`
4. `/etc/dropgitbox/config.toml`, the packaged server's config

`dropgitbox config` shows which file is used, and where `join` and
`repo add` save settings: the file in use, unless it's one of the system-wide files
(3 or 4), in which case they write your own `~/.config/dropgitbox/config.toml`.
An explicit `--config` file is always written to.

**Precedence:** a command-line flag beats an environment variable, which
beats the config file, which beats the default.

**Paths** in the file may use `~/` and environment variables (`$HOME`,
systemd's `$CREDENTIALS_DIRECTORY`), and relative paths are relative to the
config file's directory.

**Unknown keys are rejected**, since they're almost always typos.

## Example

```toml
[server]                          # server node
addr = "127.0.0.1:8080"
public_url = "https://box.example.com"

[client]                          # written by `dropgitbox join`
server = "https://box.example.com"
device = "laptop"

[[repos]]                         # added by `dropgitbox repo add`
name = "Box"
dir = "~/Box"

[[repos]]
name = "notes"
dir = "~/Documents/notes"

[notify]
command = ["~/bin/dropgitbox-hook"]
```

## `[server]`

Used by `dropgitbox server`, `dropgitbox device` and `dropgitbox repo delete`.

| Key | Default | Meaning |
| --- | --- | --- |
| `addr` | `":8080"` | Address to listen on. `127.0.0.1:8080` behind a reverse proxy on the same machine |
| `public_url` | | The URL devices use to reach the server, put into every invite. Must be reachable from the devices, through any proxy or VPN |
| `data_dir` | `$XDG_DATA_HOME/dropgitbox` (`~/.local/share/dropgitbox`) | Repositories, devices and activity. The packaged server uses `/var/lib/dropgitbox` |
| `tls_cert`, `tls_key` | | Serve HTTPS directly with this certificate and key. Set both or neither |
| `trusted_proxies` | loopback | Reverse proxies whose `X-Forwarded-For` is believed, as IPs or CIDRs. See [security](security.md#real-client-addresses) |
| `token_file` | | File holding an optional shared token, accepted besides device tokens. At least 24 characters |
| `token` | | The shared token inline. Prefer `token_file`, or better, per-device tokens |
| `no_auth` | `false` | Turn off authentication entirely. Only on a network where you trust everyone |

## `[client]`

Used on devices. `dropgitbox join` sets `server` and `device`.

| Key | Default | Meaning |
| --- | --- | --- |
| `server` | | The server's URL |
| `device` | the hostname | This device's name, recorded in commits |
| `token_file` | `token` next to the config file | File holding the device token |
| `token` | | The token inline. Not recommended: the config then can't be shared |
| `debounce` | `"2s"` | How long a repo's directory must be quiet before changes are committed |
| `max_delay` | `"30s"` | The longest a burst of changes can postpone a commit |
| `poll` | `"5m"` | Sync at least this often, in case a notice from the server was missed. Also caps the retry backoff |

Durations are written like `"500ms"`, `"10s"`, `"5m"` or `"1h"`.

## `[[repos]]`

One entry per synced repo; `dropgitbox repo add` adds them. The daemon
syncs every entry, sets up any that aren't on this device yet, and follows
changes to the list while it runs.

| Key | Meaning |
| --- | --- |
| `name` | The repo's name on the server |
| `dir` | Where the repo is on this device. Use `~/` so the file works for other users and machines |

Since the file holds no secrets, the list can live in a dotfiles repository
and bring every repo to each new device.

**Older configs** (before v0.3.0) call this list `[[folders]]`, with
`path` for `dir` and `repo` for `name`. They still load, with a warning:

```
[[folders]] is now [[repos]], with path → dir and repo → name; dropgitbox updates the file the next time it writes it
```

`join` and `repo add` rewrite the old entries to `[[repos]]` when they next
save the config, or rename them yourself.

## `[notify]`

Notifications from the sync daemon. See
[notifications and status](notifications.md).

| Key | Default | Meaning |
| --- | --- | --- |
| `desktop` | `true` | Show desktop notifications |
| `desktop_events` | `["conflict", "resolved", "offline", "online", "unauthorized"]` | Which events pop up |
| `offline_after` | `"10m"` | How long syncing must keep failing before `offline` is reported |
| `command` | | A program to run for events, as a list: the program, then its arguments. Run directly, not through a shell |
| `command_events` | the desktop events, plus `remote_changes`, `synced` and `error` | Which events run `command` |

Event lists may use `"*"` for every event.

## Tokens and file permissions

The device token is kept in its own file, `~/.config/dropgitbox/token`,
written by `join` with mode 0600, so that `config.toml` can be shared. A
token file that other users can read is refused, with the `chmod` command
that fixes it. A config file that holds an inline token and that others can
read gets a warning.

## Environment variables

| Variable | Meaning |
| --- | --- |
| `DROPGITBOX_CONFIG` | The config file, unless `--config` is given |
| `DROPGITBOX_TOKEN` | The device token (on a device) or the shared token (on the server), instead of the config's |
| `DROPGITBOX_SOCKET` | Where the daemon's control socket is |
| `XDG_CONFIG_HOME`, `XDG_CONFIG_DIRS` | Where config files are looked for |
| `XDG_DATA_HOME` | The default server data directory |
| `XDG_RUNTIME_DIR`, `XDG_STATE_HOME` | Where the daemon's socket goes |

## Files

| Path | What |
| --- | --- |
| `~/.config/dropgitbox/config.toml` | Your config |
| `~/.config/dropgitbox/token` | The device token |
| `/etc/dropgitbox/config.toml` | The packaged server's config |
| `/var/lib/dropgitbox`, `~/.local/share/dropgitbox` | Server data (see [running the server](server.md#data-and-backups)) |
| `DIR/.git` | Each synced repo's git repository on this device, and its dropgitbox settings |
| daemon socket | The first of: `$DROPGITBOX_SOCKET`; `$XDG_RUNTIME_DIR/dropgitbox/daemon.sock`; `$XDG_STATE_HOME/dropgitbox/daemon.sock`; `~/.local/state/dropgitbox/daemon.sock`; a private directory in the system's temporary directory. A derived path too long for a Unix socket (over 103 bytes) also falls back to the temporary directory; a `$DROPGITBOX_SOCKET` that long is an error |
