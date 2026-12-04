# Troubleshooting

Start with `dropgitbox status` on the device and `sudo dropgitbox device
list` on the server: between them they usually say what's wrong. For more
detail, read the logs (`journalctl --user -u dropgitbox` on a Linux device,
`~/Library/Logs/dropgitbox.log` on macOS, `journalctl -u dropgitbox-server`
on the server), or run the daemon in a terminal:
`dropgitbox service stop client`, then `dropgitbox watch -v`.

## Changes don't reach another device

1. Is the daemon running on both devices? `dropgitbox status` says
   `Daemon: running`, or `not running`. If it's not,
   `dropgitbox service status client` shows whether the service is
   installed, and
   [setting up a device](client-setup.md#when-the-service-doesnt-stay-up)
   lists why it may not stay up.
2. What's the repo's `State`? Anything other than `in sync` or `syncing`
   is explained [in the device guide](devices.md#checking-status).
3. Run `dropgitbox sync` on the device that made the change, then on the
   other. It prints each repo's outcome.
4. On the server, `sudo dropgitbox device list` shows when each device last
   pushed and whether it's behind.

## Device messages

| Message | Cause and fix |
| --- | --- |
| `git is too old: GIT is git X, and dropgitbox needs git 2.28 or newer` | See [upgrading git](#upgrading-git) |
| `the push was rejected as too large (HTTP 413)` | A reverse proxy in front of the server limits request sizes. With nginx, set `client_max_body_size 0;` in the server block for dropgitbox and reload nginx |
| `no server configured: run dropgitbox join INVITE first` | This device hasn't joined a server, or uses another config file. Run `join`, or check `dropgitbox config` |
| `not a dropgitbox repo (run dropgitbox repo add first)` | The current directory isn't in a synced repo's directory. `cd` into one, or pass `--dir` |
| `a dropgitbox daemon is already running (pid N)` | Only one daemon runs per user; the service is probably running already. Use `dropgitbox status`, or `dropgitbox service stop client` first |
| `the dropgitbox client service is not installed` (or `server service`) | `service restart`, `start` and `stop` need it installed: `dropgitbox service install client` (or `sudo dropgitbox service install server`) |
| `the sync daemon runs as the user who owns the synced repos; run it as that user, not as root` | `service install client` was run with `sudo` or as root. Run it as yourself |
| `... (is a systemd user session running? ...)` from `service install client` | There's no systemd user session, as on WSL without systemd or over some `su`/`sudo` shells. Log in as the user directly, or see [without systemd](client-setup.md#without-systemd-or-launchd) |
| `invite is corrupted (was it copied completely?)` | Part of the invite is missing, often from a line break. Copy it again as one line |
| `invite has an invalid server URL` | The server's `public_url` is wrong. Fix it on the server, then `sudo dropgitbox device rotate NAME` for a new invite |
| `checking the invite with URL: ... connection refused` (or a timeout) | The device can't reach the server at that URL. Check the server is running and the URL is reachable from this device (VPN up? proxy configured?). See [deployment](deployment.md) |
| `the server rejected the token` during `join` | The invite was replaced or revoked after it was made. Get a new one |
| `this device is already joined to URL; pass --force` | Add `--force` to switch servers or tokens |
| `... sets client.token inline; remove it` | Delete the `token` line from `[client]` in the config, then `join` again |
| `token file ... is readable by other users; run: chmod 600 ...` | Run that `chmod` |
| `invalid repo name "..."` | Repo names allow letters, digits, `.`, `_` and `-`, start with a letter or digit, and can't end in `.git` |
| `nested git repositories can't be synced: ... contains git repositories` | There's a git repository inside the directory. Move it out or delete its `.git`; see [nesting](devices.md#repos-cant-be-nested) |
| `nested git repositories can't be synced: DIR is inside PARENT, the directory of a synced repo` | Sync the enclosing repo instead, or move this directory out of it |
| `DIR must be the root of its git repository` (from `repo add`) | DIR is inside an existing git repository but not at its top. Choose the repository's top, or a directory outside it |
| `the repo NAME no longer exists on the server (it was deleted); this repo has stopped syncing` | It was deleted with `repo delete` on the server. Remove its `[[repos]]` entry here; or, if that was a mistake, restore it from the server's trash and restart the daemon. See [when a repo is deleted on the server](devices.md#when-a-repo-is-deleted-on-the-server) |
| `unresolved merge conflict; syncing is paused` | See [conflicts](conflicts.md) |
| `not resolved, nothing changed: FILE: still has conflict markers` | `resolve` found `<<<<<<<` or `>>>>>>>` lines. Finish editing, pick a side with `--ours` or `--theirs`, or use `--force` if the lines belong there |
| `not resolved, nothing changed: FILE: ... binary` (or `deleted on the server`) | The file has no markers to edit, so plain `resolve` won't decide for you. Pick a side, or name the file to keep it as it is: `dropgitbox resolve FILE`. See [conflicts](conflicts.md#resolving-it) |
| `FILE has no conflict (conflicted: ...)` | The path isn't conflicted, or was already resolved. Paths are relative to the current directory; the message lists the ones left |
| `FILE is outside the repo's directory DIR` | A path argument points outside the repo's directory. Paths are relative to the current directory, or to `--dir` |
| `no conflict to resolve` | The repo isn't paused. Nothing to do |
| `the dropgitbox daemon is not running` | `status --json` and `events` need the daemon. Start it |
| `gave up after 5 attempts: the server keeps changing underneath us` | Other devices pushed constantly during the sync. It's retried automatically |
| `no desktop notification mechanism found` | No desktop session, or `notify-send` isn't installed (`libnotify-bin` on Debian and Ubuntu). Other notification channels still work |
| `config FILE: unknown setting(s): ...` | A typo in the config. Compare with [configuration](configuration.md) |

## Upgrading git

Every machine needs git 2.28 or newer, the server node too. `git --version`
shows yours; the error names the git it found, which matters when several
are installed (the services see the PATH they were installed with).

| System | How |
| --- | --- |
| Ubuntu 20.04 or older | The git maintainers' PPA: `sudo add-apt-repository ppa:git-core/ppa && sudo apt update && sudo apt install git`. Or upgrade Ubuntu: 22.04 has git 2.34 |
| Debian 10 or older | Install git from backports, or upgrade Debian: 11 has git 2.30 |
| RHEL, CentOS, Rocky or Alma 7 | Upgrade the OS: 8 and later have git 2.39 or newer in their updates |
| Amazon Linux | `sudo yum update git` (or `dnf`): its git is new enough |
| macOS | `xcode-select --install` for Apple's git, or `brew install git` |

Then run the command again. A service needs a restart to see the new git:
`dropgitbox service restart client`, or `sudo dropgitbox service restart server`.

## Device states

| `status` shows | Cause and fix |
| --- | --- |
| `ACCESS DENIED` | The device's token was revoked or rotated on the server. [Get a new invite](devices.md#when-the-token-changes), `join --force`, and restart the daemon |
| `OFFLINE` | Syncing has failed for over 10 minutes: no network, the server is down, or a proxy is misconfigured. The device keeps committing locally and catches up later. `dropgitbox sync` shows the current error |
| `STOPPED` | The repo can't sync until you act; the message says why: a nested git repository, or the repo was deleted on the server. After fixing it, restart the daemon (`dropgitbox service restart client`) |
| `retrying after error` | One or more syncs failed recently and are being retried. Usually a passing network problem |

## Server problems

| Symptom | Cause and fix |
| --- | --- |
| `server: git is too old: ...` at startup | See [upgrading git](#upgrading-git), then `sudo dropgitbox service restart server` |
| `device add` warns that the URL `did not answer` | `public_url` doesn't reach this server from here: wrong host or port, or the proxy isn't forwarding. The invite was still made; fix `public_url`, then `device rotate NAME` |
| `server.public_url is not set` at startup | Set it in the config: invites need it |
| `device already exists` | Use `device rotate NAME` for a new invite, or `revoke` it first |
| `permission denied` reading the data directory | Run `device` and `repo delete` with `sudo`, as the server's own files aren't readable by you |
| `repo NAME not found in DIR` (from `repo delete`) | There's no such repo in that data directory: check the name (`ls` the data directory), that you're on the server node, and `--data` or the config's `server.data_dir` |
| `confirmation needed: stdin is not a terminal; pass --yes to delete` | `repo delete` can't ask for the name in a script. Pass `--yes` once you're sure |
| `service install server must run as root (sudo)` | Run it with `sudo` |
| `installing the server service needs Linux with systemd` | The server service is Linux-only. On macOS, run `dropgitbox server` in the foreground |
| `the server service can't run a binary in a home directory (its sandbox hides /home and /root); install dropgitbox to /usr/local/bin first` | Install the binary system-wide (`install.sh` as root does), then run `service install server` with that binary |
| `tls_cert and tls_key must be set together` | Set both, or neither |
| `the shared token must be at least 24 characters` | Use a longer one: `openssl rand -hex 32` |
| HTTP 429 `too many failed authentication attempts` | That address presented 20 bad tokens in 5 minutes and is blocked for 15. Fix the client's token; the block lifts by itself |
| Large pushes fail behind Cloudflare | Cloudflare limits request bodies (100 MB on the free plan). Use another way to reach the server for large files; see [deployment](deployment.md#d-cloudflare-tunnel) |
| Pushes fail behind nginx with `413` | Set `client_max_body_size 0;` |
| Pushes over 1 MB fail with `HTTP 400` | Servers before v0.3.0 couldn't receive a push that git sends in chunks, which it does above 1 MB. Upgrade the server. Until then, behind nginx, remove `proxy_request_buffering off;` so nginx sends the push whole |
| Devices only sync every few minutes | The proxy buffers the event stream. Disable buffering for it (`proxy_buffering off` in nginx, `flush_interval -1` in Caddy) |
| All clients show the proxy's address in the log | Add the proxy to `server.trusted_proxies`; see [security](security.md#real-client-addresses) |
