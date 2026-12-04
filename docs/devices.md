# Using a device

A device is any machine that syncs repos with your server: a laptop, a
desktop, a work machine. This guide covers connecting one, choosing which
repos it syncs, running the sync daemon, and looking after it. For a
step-by-step first setup, see [setting up a device](client-setup.md); for
the server, [running the server](server.md).

## Joining a server

Every device gets its own invite, made on the server with
`sudo dropgitbox device add NAME`. The invite is a single string holding the
server's URL, the device's name and its token. On the device:

```sh
dropgitbox join dgb1.eyJ...
```

`join` checks the invite with the server, then saves:

- the device token to `~/.config/dropgitbox/token`, readable only by you;
- the server URL and device name to the `[client]` table of
  `~/.config/dropgitbox/config.toml`.

It then lists the repos already on the server. `--device NAME` uses
another name for this device in commit messages. If the server URL uses
plain `http://`, `join` warns that the token and files travel unencrypted:
fine on a trusted LAN or inside a VPN, not otherwise.

A device joins one server. To switch servers, or to use a new token after
`device rotate`, join again with `--force`. See
[when the token changes](#when-the-token-changes).

## Choosing repos

`dropgitbox repo list` lists the repos on the server, and the directory
each is synced to on this device. To sync one, or to create a new one:

```sh
dropgitbox repo add Notes ~/Notes
```

`repo add NAME [DIR]`:

1. creates the repo on the server if it doesn't exist yet;
2. creates the directory if needed, or adopts an existing one: files
   already in it are kept, and merged with what's on the server;
3. runs the first sync, which downloads the repo's whole history;
4. adds the repo to `[[repos]]` in the config, so the daemon syncs it. A
   running daemon picks it up within a few seconds. `--no-register` skips
   this step.

Without DIR, the repo goes in `./NAME`, a new directory named after it in
the current directory, as with `git clone`. To sync the directory you're
in, give it explicitly: `dropgitbox repo add Notes .`. Repo names may
contain letters, digits, `.`, `_` and `-`, start with a letter or digit,
are at most 100 characters, and can't end in `.git`.

If the directory's files conflict with the server's (two different versions
of the same file), the first sync pauses on a conflict, just like a later
one would. See [conflicts](conflicts.md).

### Several repos

Run `repo add` once per repo:

```sh
dropgitbox repo add Notes  ~/Notes
dropgitbox repo add Photos ~/Pictures/Synced
```

Each repo has its own history, and its own section in `dropgitbox status`.
A conflict or error in one doesn't affect the others. Each device picks its
own set of repos, and a repo can live in a different directory on each
device.

### Repos can't be nested

`repo add` refuses a directory that is inside another synced repo's
directory, or that contains any git repository. Git records a repository
inside another one only as a pointer to a commit, not as files, so those
files would silently not sync. A git repository *around* the directory is
fine, such as a dotfiles repository at `~/.git`.

If a git repository appears inside a synced directory later, say you
`git clone` into it, the next sync refuses to commit it. That repo shows as
`STOPPED` in `dropgitbox status`, naming the nested repository; the others
carry on. Move the nested repository out (or delete its `.git`), then
restart the daemon with `dropgitbox service restart client`.

### Setting up another device quickly

The config file holds no secrets, and uses `~` paths, so it can live in a
dotfiles repository. Copy the `[[repos]]` list from an existing device to
the new one, run `dropgitbox join`, then start the daemon: it sets up
every listed repo that isn't on this device yet.

## The sync daemon

`dropgitbox watch` is the daemon that keeps every configured repo in sync.
Run it as a service, so it starts when you log in:

```sh
dropgitbox service install client   # systemd user unit on Linux, launchd agent on macOS
dropgitbox service status client    # installed? running? where's the log?
```

| To | Run |
| --- | --- |
| Restart it | `dropgitbox service restart client` |
| Stop it until the next login | `dropgitbox service stop client` |
| Start it again | `dropgitbox service start client` |
| Read its log | `journalctl --user -u dropgitbox -f` (Linux), `tail -f ~/Library/Logs/dropgitbox.log` (macOS) |
| Remove it | `dropgitbox service uninstall client` |

[Setting up a device](client-setup.md#4-run-the-sync-daemon-as-a-service)
covers the service in full: what `service install client` writes, running
it on a machine nobody logs in to (`loginctl enable-linger`), systems
without systemd, customising it, and what to do when it won't stay up.

Only one daemon runs per user; starting a second one is refused. To run it
in a terminal instead, `dropgitbox service stop client`, then run
`dropgitbox watch` (add `-v` for a detailed log, or `--dir DIR` to sync
just one repo).

When it starts, the daemon sets up any configured repo that isn't on this
device yet. While it runs, it follows the config file: repos added with
`repo add`, or removed from `[[repos]]`, start or stop syncing within a
couple of seconds.

When the daemon syncs, and how quickly, is described in
[how it works](how-it-works.md#the-sync-cycle). The timing can be changed
with `client.debounce`, `client.max_delay` and `client.poll` in the config,
or the matching `watch` flags.

## Syncing now

```sh
dropgitbox sync
```

commits and syncs the repo you're in, or every configured repo when run
elsewhere (`--dir DIR` picks one). If the daemon is running, `sync` asks it
to do the work and prints each repo's outcome, so two processes never run
git in one repo at once. `--direct` syncs in the `sync` process instead.

## Checking status

```console
$ dropgitbox status
Daemon:  running (pid 4242, version 0.3.0, up 3h2m)

Repo:    Box
Dir:     /home/me/Box
Server:  https://box.example.com
Device:  laptop
State:   in sync (last synced 12s ago)
Head:    3f2a1c9e8b...
Server head (last fetched): 3f2a1c9e8b...
Ahead 0 / behind 0, 0 uncommitted change(s)
```

The `State` line is the daemon's live view of the repo:

| State | Meaning | What to do |
| --- | --- | --- |
| `in sync` | Everything is synced | Nothing |
| `changes pending` | Local changes are waiting for the directory to go quiet | Nothing |
| `syncing...` | A sync is running | Nothing |
| `PAUSED: conflict in ...` | Changes from two devices conflict | [Resolve the conflict](conflicts.md) |
| `retrying after error: ...` | The last sync failed; it is retried with backoff | Usually nothing: a network blip |
| `OFFLINE since ...` | Syncing has kept failing for `notify.offline_after` (10 minutes) | Check the network and the server |
| `ACCESS DENIED: ...` | The server rejected this device's token | See [when the token changes](#when-the-token-changes) |
| `STOPPED, not syncing: ...` | The repo can't be synced until you fix something | Read the message: a [nested repository](#repos-cant-be-nested), or the repo was [deleted on the server](#when-a-repo-is-deleted-on-the-server) |

Without a running daemon there's no `State` line, but the rest is still
shown. `Ahead` counts commits not yet on the server, `behind` commits from
the server not yet merged.

For status bars and scripts, `status --short` prints one line, and
`status --json` the daemon's full state. See
[notifications and status](notifications.md).

## Which repo a command acts on

- `sync` and `status`, and `watch`: the repo in the directory given with
  `--dir`; else the synced repo containing the current directory; else
  every repo in the config.
- `resolve`, `log` and `restore` work on one repo: the one containing the
  current directory, or the one in `--dir`. Their file arguments are
  relative to the current directory, or to `--dir` when it's given.

## When the token changes

After `sudo dropgitbox device rotate NAME` or `device revoke NAME` on the
server, the device's old token stops working at once. The daemon notices
within about 25 seconds, shows `ACCESS DENIED`, and sends one
notification. The files on the device stay where they are.

To get the device syncing again, get a new invite (`device rotate NAME`, or
`device add NAME` for a revoked device), then on the device:

```sh
dropgitbox join --force dgb1.eyJ...new invite...
dropgitbox service restart client    # the daemon reads the token when it starts
```

## Moving a repo's directory

Stop the daemon, move the directory, update its `dir` in `[[repos]]`, and
start the daemon again:

```sh
dropgitbox service stop client
mv ~/Notes ~/Documents/Notes
$EDITOR ~/.config/dropgitbox/config.toml     # dir = "~/Documents/Notes"
dropgitbox service start client
```

The repo keeps its history and its link to the server, which live in its
`.git` directory.

## Stopping syncing a repo

Remove its `[[repos]]` entry from the config. The daemon stops syncing it
within a couple of seconds. This only affects this device: its files stay
where they are, along with its `.git` directory and history (delete `.git`
too if you want a plain directory again), and the repo stays on the server
and on other devices. To delete a repo everywhere, run `repo delete` on the
server; see [running the server](server.md#deleting-a-repo).

## When a repo is deleted on the server

After `sudo dropgitbox repo delete NAME` on the server, a device that still
syncs the repo shows it as
`STOPPED, not syncing: the repo NAME no longer exists on the server ...` in
`dropgitbox status`. The other repos carry on. The files and history on the
device are untouched. Remove the repo's `[[repos]]` entry on the device; or,
if it was deleted by mistake, have it restored from the server's trash and
restart the daemon (`dropgitbox service restart client`).

## Moving to another server

Join the new server with `--force`, then run `repo add` again for each repo
you want to keep. `repo add` points the existing directory at the new
server, creates the repo there, and pushes its whole history to it.

```sh
dropgitbox join --force dgb1.eyJ...invite from the new server...
dropgitbox repo add Notes ~/Notes
```

## Uninstalling

Run `dropgitbox service uninstall client` to stop the daemon and remove its
service, then remove the package or the binary. Your repos' directories
stay as they are. `~/.config/dropgitbox` holds the config and token.
