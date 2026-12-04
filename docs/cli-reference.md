# Command reference

<!-- Generated from the command definitions by `go generate ./cmd/dropgitbox`. Do not edit. -->

Every command also prints this with `--help` (or `dropgitbox help COMMAND`), and the
installers include it as the man page `man dropgitbox`. See [the CLI guide](cli.md)
for conventions shared by all commands.

- [dropgitbox](#dropgitbox): Git-backed folder sync
- [dropgitbox server](#dropgitbox-server): Run the server
- [dropgitbox device](#dropgitbox-device): Manage the devices allowed to sync
  - [dropgitbox device add](#dropgitbox-device-add): Register a device and print its invite
  - [dropgitbox device list](#dropgitbox-device-list): List devices and their sync status
  - [dropgitbox device show](#dropgitbox-device-show): Show one device's repos in detail
  - [dropgitbox device rotate](#dropgitbox-device-rotate): Replace a device's token
  - [dropgitbox device revoke](#dropgitbox-device-revoke): Revoke a device's access
- [dropgitbox join](#dropgitbox-join): Connect this device to a server
- [dropgitbox repo](#dropgitbox-repo): List, add and delete repos
  - [dropgitbox repo list](#dropgitbox-repo-list): List the repos on the server
  - [dropgitbox repo add](#dropgitbox-repo-add): Sync a repo into a directory on this device
  - [dropgitbox repo delete](#dropgitbox-repo-delete): Delete a repo from the server (on the server node)
- [dropgitbox watch](#dropgitbox-watch): Run the sync daemon
- [dropgitbox sync](#dropgitbox-sync): Commit and sync once
- [dropgitbox status](#dropgitbox-status): Show the daemon's state and repo details
- [dropgitbox events](#dropgitbox-events): Stream sync events from the daemon
- [dropgitbox notify](#dropgitbox-notify): Check notifications
  - [dropgitbox notify test](#dropgitbox-notify-test): Send a test notification and run the hook command
- [dropgitbox resolve](#dropgitbox-resolve): Mark conflicted files resolved
- [dropgitbox log](#dropgitbox-log): Show a repo's history
- [dropgitbox restore](#dropgitbox-restore): Bring files back from an earlier commit
- [dropgitbox service](#dropgitbox-service): Run the client or server as a service
  - [dropgitbox service install](#dropgitbox-service-install): Install the client or server as a service and start it
  - [dropgitbox service status](#dropgitbox-service-status): Show whether the services are installed and running
  - [dropgitbox service restart](#dropgitbox-service-restart): Restart a service
  - [dropgitbox service stop](#dropgitbox-service-stop): Stop a service until it is started again
  - [dropgitbox service start](#dropgitbox-service-start): Start a service
  - [dropgitbox service uninstall](#dropgitbox-service-uninstall): Stop a service and remove it
- [dropgitbox config](#dropgitbox-config): Show which config file is used
- [dropgitbox version](#dropgitbox-version): Print the version

## dropgitbox

Git-backed folder sync.

```text
dropgitbox COMMAND
```

dropgitbox keeps your files in sync between your devices through a server you run yourself. Every change is committed to git before it is synced, so the full history of every file is kept on every device and on the server.

What it syncs are repos: a git repository on the server, with a copy in a directory on each device that syncs it.

Set up the server node:

```text
sudo dropgitbox service install server   run the server, from boot on
sudo dropgitbox device add NAME          register a device and print its invite
```

Set up each device:

```text
dropgitbox join INVITE                   connect to the server
dropgitbox repo add NAME [DIR]           sync a repo into a directory
dropgitbox service install client        keep every repo in sync, from login on
```

Settings are read from a TOML config file: `--config` FILE, $DROPGITBOX_CONFIG, or the first that exists of $XDG_CONFIG_HOME/dropgitbox/config.toml, $XDG_CONFIG_DIRS and /etc/dropgitbox/config.toml (`dropgitbox config` shows which is used).

Commands that act on synced repos take `--dir` DIR. Without it they act on the repo containing the current directory, or else on every repo in the config.

Commands:

- [server](#dropgitbox-server): Run the server
- [device](#dropgitbox-device): Manage the devices allowed to sync
- [join](#dropgitbox-join): Connect this device to a server
- [repo](#dropgitbox-repo): List, add and delete repos
- [watch](#dropgitbox-watch): Run the sync daemon
- [sync](#dropgitbox-sync): Commit and sync once
- [status](#dropgitbox-status): Show the daemon's state and repo details
- [events](#dropgitbox-events): Stream sync events from the daemon
- [notify](#dropgitbox-notify): Check notifications
- [resolve](#dropgitbox-resolve): Mark conflicted files resolved
- [log](#dropgitbox-log): Show a repo's history
- [restore](#dropgitbox-restore): Bring files back from an earlier commit
- [service](#dropgitbox-service): Run the client or server as a service
- [config](#dropgitbox-config): Show which config file is used
- [version](#dropgitbox-version): Print the version

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--version` |  | print the version |


## dropgitbox server

Run the server.

```text
dropgitbox server [flags]
```

Run the dropgitbox server in the foreground until interrupted. It is usually run as a service that starts at boot instead:

```text
sudo dropgitbox service install server
```

The server stores one git repository per repo in its data directory, lets in only registered devices (see `dropgitbox device`), and tells connected devices when another device pushes, so they sync within seconds.

Settings come from the [server] table in the config; flags override them. Set server.public_url to the URL devices use to reach the server, so `dropgitbox device add` can build invites. Exposed beyond a trusted network, serve HTTPS: with `--tls-cert` and `--tls-key`, or behind a reverse proxy (see docs/deployment.md).

Examples:

```sh
dropgitbox server --config /etc/dropgitbox/config.toml
dropgitbox server --addr 127.0.0.1:8080 --data ~/dropgitbox-data -v
dropgitbox server --addr :8443 --tls-cert cert.pem --tls-key key.pem
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--addr ADDR` |  | listen on ADDR (config: server.addr, default ":8080") |
| `--data DIR` |  | keep repositories and devices in DIR (config: server.data_dir, default $XDG_DATA_HOME/dropgitbox) |
| `--no-auth` |  | disable authentication; trusted networks only (config: server.no_auth) |
| `--tls-cert FILE` |  | serve HTTPS with the certificate in FILE (config: server.tls_cert) |
| `--tls-key FILE` |  | private key FILE for --tls-cert (config: server.tls_key) |
| `--token TOKEN` |  | also accept the shared TOKEN besides device tokens ($DROPGITBOX_TOKEN, config: server.token) |
| `-v`, `--verbose` |  | log in more detail |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox device

Manage the devices allowed to sync.

```text
dropgitbox device COMMAND
```

Register, inspect and revoke the devices allowed to sync with this server.

Run these on the server node, as the server's user or with sudo: they work on the server's data directory directly, and take effect on the running server immediately.

Commands:

- [add](#dropgitbox-device-add): Register a device and print its invite
- [list](#dropgitbox-device-list): List devices and their sync status
- [show](#dropgitbox-device-show): Show one device's repos in detail
- [rotate](#dropgitbox-device-rotate): Replace a device's token
- [revoke](#dropgitbox-device-revoke): Revoke a device's access

Examples:

```sh
sudo dropgitbox device add laptop
sudo dropgitbox device list
sudo dropgitbox device revoke old-phone
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox device add

Register a device and print its invite.

```text
dropgitbox device add NAME [flags]
```

Register a new device called NAME and print an invite for it. On that device, run `dropgitbox join INVITE`.

The invite holds the server's URL (server.public_url, or `--url`) and the device's new access token, so send it over a private channel. add then checks that the URL answers as a dropgitbox server from here, and warns if it doesn't.

Examples:

```sh
dropgitbox device add laptop
dropgitbox device add phone --url https://box.example.com
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--url URL` |  | put URL in the invite as the server's address (config: server.public_url) |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |


## dropgitbox device list

List devices and their sync status.

```text
dropgitbox device list
```

List the registered devices: when each was last seen and last pushed, its sync status across its folders (in sync, behind, CONFLICT, ERROR), and the dropgitbox version it runs.

Aliases: `ls`

Examples:

```sh
dropgitbox device list
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |


## dropgitbox device show

Show one device's repos in detail.

```text
dropgitbox device show NAME
```

Show device NAME in detail: when it was added and last seen, from which address, and for each of its folders the state it last reported, when it last fetched and pushed, and whether it has the server's latest commit.

Examples:

```sh
dropgitbox device show laptop
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |


## dropgitbox device rotate

Replace a device's token.

```text
dropgitbox device rotate NAME [flags]
```

Issue a new access token for device NAME and print a new invite. The old token stops working immediately.

On that device, run `dropgitbox join --force INVITE` to switch to the new token. Its repos stay as they are.

Examples:

```sh
dropgitbox device rotate laptop
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--url URL` |  | put URL in the invite as the server's address (config: server.public_url) |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |


## dropgitbox device revoke

Revoke a device's access.

```text
dropgitbox device revoke NAME
```

Revoke device NAME's access immediately: its token stops working and its open connections are closed. The files already on that device stay there.

Aliases: `remove`, `rm`

Examples:

```sh
dropgitbox device revoke old-phone
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |


## dropgitbox join

Connect this device to a server.

```text
dropgitbox join INVITE [flags]
```

Connect this device to a dropgitbox server, using an invite printed by `dropgitbox device add NAME` on the server.

The invite is checked with the server, then the device's token is saved to a file readable only by you, and the server URL and device name are saved to the config. join then lists the repos on the server; sync them to this device with `dropgitbox repo add`.

To move to a new token (after `dropgitbox device rotate`) or another server, join again with `--force`. Repos already set up stay as they are.

Examples:

```sh
dropgitbox join dgb1.eyJzIjoiaHR0cHM6Ly9ib3guZXhhbXBsZS5jb20i...
dropgitbox join --force dgb1.eyJ...      # after the token was rotated
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--device NAME` |  | name this device NAME in commit messages (default: the name in the invite) |
| `--force` |  | replace the server or token already in the config |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox repo

List, add and delete repos.

```text
dropgitbox repo COMMAND
```

A repo is what dropgitbox syncs: a git repository on the server, with a copy in a directory on each device that syncs it.

On a device, "repo list" shows the repos on the server and "repo add" syncs one into a directory. On the server node, "repo delete" deletes one: it works on the server's data directory directly, so no device can delete a repo.

Commands:

- [list](#dropgitbox-repo-list): List the repos on the server
- [add](#dropgitbox-repo-add): Sync a repo into a directory on this device
- [delete](#dropgitbox-repo-delete): Delete a repo from the server (on the server node)

Examples:

```sh
dropgitbox repo list
dropgitbox repo add Notes ~/Notes
sudo dropgitbox repo delete Notes
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox repo list

List the repos on the server.

```text
dropgitbox repo list [flags]
```

List the repos on the server, with each one's latest commit and the directory it is synced in on this device ("-" if it isn't).

Aliases: `ls`

Examples:

```sh
dropgitbox repo list
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--server URL` |  | ask the server at URL (config: client.server) |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox repo add

Sync a repo into a directory on this device.

```text
dropgitbox repo add NAME [DIR] [flags]
```

Sync the repo NAME into the directory DIR (default: NAME, in the current directory), creating the repo on the server if it doesn't exist yet.

DIR is created if it doesn't exist. If it does, the files already in it are kept and merged with what is on the server, so an existing directory can be turned into a repo: `dropgitbox repo add Notes .` syncs the current directory. The repo is then added to the config, so the daemon keeps it in sync; a running daemon picks it up within seconds.

A repo's directory can't be inside another repo's, and can't contain other git repositories: their files wouldn't sync.

Examples:

```sh
dropgitbox repo add Notes ~/Notes
cd ~/Photos && dropgitbox repo add Photos .
dropgitbox repo add scratch /tmp/scratch --no-register
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--device NAME` |  | name this device NAME in commit messages (config: client.device, default: hostname) |
| `--no-register` |  | don't add the repo to the config file |
| `--server URL` |  | use the server at URL (config: client.server) |
| `--token TOKEN` |  | authenticate with TOKEN ($DROPGITBOX_TOKEN, config: client.token_file) |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox repo delete

Delete a repo from the server (on the server node).

```text
dropgitbox repo delete NAME [flags]
```

Delete the repo NAME from the server. Run it on the server node, as the server's user or with sudo: it works on the server's data directory, and takes effect on the running server at once.

It asks you to type the repo's name to confirm; `--yes` skips that, for scripts. The repo is moved to the trash directory in the data directory (trash/NAME-TIME.git), from where it can be restored by moving it back; nothing empties the trash. `--purge` deletes it for good instead.

Devices keep their copies, with the full history, but stop syncing the repo and show it as STOPPED. Remove it from [[repos]] in their configs first: a device that lists the repo but hasn't set it up yet would create it again, empty, when its daemon starts.

Examples:

```sh
sudo dropgitbox repo delete Notes
sudo dropgitbox repo delete --yes --purge scratch
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--data DIR` |  | the server's data directory DIR (config: server.data_dir) |
| `--purge` |  | delete the repo for good instead of moving it to the trash |
| `--yes` |  | don't ask for confirmation |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox watch

Run the sync daemon.

```text
dropgitbox watch [flags]
```

Run the sync daemon in the foreground until interrupted. It is usually run as a service that starts at login instead:

```text
dropgitbox service install
```

Each repo is synced when its files change (once they have been quiet for `--debounce`), as soon as the server announces changes from another device, and every `--poll` as a safety net. On a merge conflict, syncing of that repo pauses until you resolve it (`dropgitbox resolve`); other repos carry on.

Without `--dir`, every repo in the config is synced, and repos added to or removed from the config are picked up while the daemon runs. Configured repos not yet set up on this device are set up first.

The daemon shows desktop notifications for conflicts and lost connections, and can run a command on events ([notify] in the config). `dropgitbox status`, "events" and "sync" talk to it while it runs. Only one daemon runs per user.

Examples:

```sh
dropgitbox watch
dropgitbox watch --dir ~/Notes -v
dropgitbox watch --debounce 10s --no-desktop-notify
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--debounce duration` | `2s` | commit once files have been quiet this long (config: client.debounce) |
| `--dir DIR` |  | sync only the repo in DIR (default: every configured repo) |
| `--max-delay duration` | `30s` | longest a burst of changes may postpone a commit (config: client.max_delay) |
| `--no-desktop-notify` |  | don't show desktop notifications (config: notify.desktop) |
| `--poll duration` | `5m0s` | sync at least this often, in case a notification is missed (config: client.poll) |
| `-v`, `--verbose` |  | log in more detail |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox sync

Commit and sync once.

```text
dropgitbox sync [flags]
```

Commit local changes and sync with the server once, then exit.

If the daemon is running, sync asks it to sync the repos it manages, so two processes never run git in the same repo at once; it waits for the result. `--direct` syncs in this process anyway. Configured repos not yet set up on this device are set up first.

Examples:

```sh
dropgitbox sync
dropgitbox sync --dir ~/Notes
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--dir DIR` |  | act on the repo in DIR (default: the one containing the current directory, or every configured repo) |
| `--direct` |  | sync in this process even if the daemon is running |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox status

Show the daemon's state and repo details.

```text
dropgitbox status [flags]
```

Show whether the daemon is running and, for each repo, its directory and server, the daemon's live state (in sync, pending, syncing, PAUSED on a conflict, retrying, OFFLINE, ACCESS DENIED or STOPPED), and how far it is ahead of or behind the server.

`--short` prints one line for status bars and shell prompts, naming the most urgent state across all repos, such as `dropgitbox: synced` or `dropgitbox: CONFLICT notes`. `--json` prints the daemon's full live state. Neither needs the config.

Examples:

```sh
dropgitbox status
dropgitbox status --short
dropgitbox status --json | jq '.folders[] | {folder, state}'
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--dir DIR` |  | act on the repo in DIR (default: the one containing the current directory, or every configured repo) |
| `--json` |  | print the daemon's live state as JSON |
| `--short` |  | print one line summarising the daemon's state |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox events

Stream sync events from the daemon.

```text
dropgitbox events [flags]
```

Print the running daemon's events as they happen, until interrupted: one line per event with its time, type and description.

Event types: pending, syncing, synced, remote_changes, conflict, resolved, error, offline, online, unauthorized.

`--json` prints each event as a JSON object on its own line, for scripts. To run a command on events instead, set notify.command in the config.

Examples:

```sh
dropgitbox events
dropgitbox events --json | jq -r 'select(.type == "conflict") | .folder'
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--json` |  | print events as JSON lines |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox notify

Check notifications.

```text
dropgitbox notify COMMAND
```

Check how the daemon notifies you about sync events: desktop notifications, and the command run on events (notify.command in the config).

Commands:

- [test](#dropgitbox-notify-test): Send a test notification and run the hook command

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox notify test

Send a test notification and run the hook command.

```text
dropgitbox notify test
```

Send a test desktop notification, and run notify.command (if configured) with a test event, reporting whether each worked. Use it after changing the [notify] settings in the config.

Examples:

```sh
dropgitbox notify test
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox resolve

Mark conflicted files resolved.

```text
dropgitbox resolve [--ours | --theirs] [PATH...] [flags]
```

Mark conflicted files resolved, like "git add" during a merge. Once no conflicted file is left, the merge is committed and the repo syncs again.

When changes on this device conflict with changes from the server, syncing of that repo pauses; `dropgitbox status` lists the conflicted files. For each one, either:

```text
- edit it: keep what you want and remove the <<<<<<< ======= >>>>>>>
  markers, then run "dropgitbox resolve FILE";
- or keep one side with --ours (this device's version) or --theirs (the
  server's version), which may mean deleting the file if that side did.
```

PATHs are files or directories, relative to the current directory (or to `--dir`). Without PATHs, resolve acts on every conflicted file. It refuses files that still have conflict markers (unless `--force`), and, unless named or given a side, files that have no markers to edit: binary files and files deleted on one side.

Only the merge and the resolved files are committed. Other changes made while the repo was paused are synced afterwards, as their own commit. The sync goes through the daemon when it is running.

Examples:

```sh
dropgitbox status                  # what is conflicted
dropgitbox resolve notes.txt       # after editing out the markers
dropgitbox resolve --theirs photo.jpg
dropgitbox resolve                 # every conflicted file, as edited
dropgitbox resolve --dir ~/Notes --ours
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--dir DIR` | `.` | the repo in DIR; PATHs are relative to it |
| `--force` |  | accept files that still contain conflict markers |
| `--no-sync` |  | commit the merge but don't sync |
| `--ours` |  | keep this device's version of the files |
| `--theirs` |  | keep the server's version of the files |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox log

Show a repo's history.

```text
dropgitbox log [PATH...] [flags]
```

Show a repo's history: the latest commits, newest first, each with its date, a summary, and the files it changed. PATHs (files or directories, relative to the current directory or to `--dir`) limit the history to commits that touched them.

Use a commit's ID with `dropgitbox restore` to bring files back.

Examples:

```sh
dropgitbox log
dropgitbox log -n 5 notes/todo.md
dropgitbox log --dir ~/Notes
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--dir DIR` | `.` | the repo in DIR |
| `-n`, `--number int` | `20` | show at most this many commits |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox restore

Bring files back from an earlier commit.

```text
dropgitbox restore --rev REV PATH... [flags]
```

Bring PATHs back to how they were at commit REV, as listed by `dropgitbox log`. PATHs are relative to the current directory (or to `--dir`). The restored files are ordinary changes: they are committed and synced like any other edit, so restoring never rewrites history and can itself be undone.

Examples:

```sh
dropgitbox log notes/todo.md
dropgitbox restore --rev 3f2a1c9 notes/todo.md
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--dir DIR` | `.` | the repo in DIR |
| `--rev REV` |  | restore from commit REV (see dropgitbox log) |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service

Run the client or server as a service.

```text
dropgitbox service COMMAND
```

Install and control dropgitbox's two long-running processes as services, so they start by themselves and restart if they fail:

```text
client   the sync daemon ("dropgitbox watch") of a device. It runs as you,
         from login on: a systemd user unit on Linux, a launchd agent on
         macOS.
server   the server ("dropgitbox server"). It runs from boot on as a
         sandboxed systemd system service, on Linux. Use sudo.
```

"service install" works however dropgitbox was installed: the service runs the dropgitbox binary that installs it. Run it again after moving or upgrading the binary.

Commands:

- [install](#dropgitbox-service-install): Install the client or server as a service and start it
- [status](#dropgitbox-service-status): Show whether the services are installed and running
- [restart](#dropgitbox-service-restart): Restart a service
- [stop](#dropgitbox-service-stop): Stop a service until it is started again
- [start](#dropgitbox-service-start): Start a service
- [uninstall](#dropgitbox-service-uninstall): Stop a service and remove it

Examples:

```sh
dropgitbox service install client
sudo dropgitbox service install server --public-url https://box.example.com
dropgitbox service status
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service install

Install the client or server as a service and start it.

```text
dropgitbox service install client|server [flags]
```

Install the service, enable it so it starts by itself, and start it (restarting it if it was running, so it runs this binary).

client: run it as the user who owns the synced repos, not as root. On Linux it writes ~/.config/systemd/user/dropgitbox.service (or enables the unit from the .deb/.rpm package when that already runs this binary); on macOS, ~/Library/LaunchAgents/com.github.dhruvasagar.dropgitbox.plist, logging to ~/Library/Logs/dropgitbox.log. The daemon uses the config file this command uses (`--config` or $DROPGITBOX_CONFIG). Until this device has joined a server and has repos to sync, the daemon exits and is retried every 30 seconds.

server: Linux with systemd, as root. It creates /etc/dropgitbox/config.toml if it doesn't exist (`--config` picks another file), sets server.public_url in it with `--public-url`, and writes /etc/systemd/system/dropgitbox-server.service (or enables the packaged unit when that already runs this binary). The service runs sandboxed as an unprivileged user with its data in /var/lib/dropgitbox, so the binary can't be in a home directory: install it to /usr/local/bin.

git's directory is added to the service's PATH when it isn't on it already.

Examples:

```sh
dropgitbox service install client
dropgitbox --config ~/box.toml service install client --no-start
sudo dropgitbox service install server --public-url https://box.example.com
```

Flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--no-start` |  | install and enable the service, but don't start it now |
| `--public-url URL` |  | server: set server.public_url, the URL devices use to reach it |

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service status

Show whether the services are installed and running.

```text
dropgitbox service status [client|server]
```

Show each service (or just the one named): its file, the command it runs, whether it starts by itself, whether it is running, and where its log is. For the client, it also shows the running sync daemon, and notes when that is an older version than this binary.

For the state of the synced repos, use `dropgitbox status`.

Examples:

```sh
dropgitbox service status
dropgitbox service status client
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service restart

Restart a service.

```text
dropgitbox service restart client|server
```

Restart the service, or start it if it is stopped.

Restart it after upgrading dropgitbox, so the new version runs, and after changing the config. For the client, also after `dropgitbox join --force`, since the daemon reads the token when it starts; changes to the list of repos don't need a restart.

Examples:

```sh
dropgitbox service restart client
sudo dropgitbox service restart server
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service stop

Stop a service until it is started again.

```text
dropgitbox service stop client|server
```

Stop the service. It stays stopped until "service start", or until it would start by itself again: at the next login (client) or boot (server).

Stop the client to run `dropgitbox watch` in a terminal, or while moving a repo's directory.

Examples:

```sh
dropgitbox service stop client
sudo dropgitbox service stop server
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service start

Start a service.

```text
dropgitbox service start client|server
```

Start the service if it isn't running.

Examples:

```sh
dropgitbox service start client
sudo dropgitbox service start server
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox service uninstall

Stop a service and remove it.

```text
dropgitbox service uninstall client|server
```

Stop the service, disable it so it no longer starts by itself, and remove the file "service install" wrote. A unit from the .deb or .rpm package is disabled; it is removed with the package.

Nothing else is removed: for the client, the synced repos, the config and the token; for the server, /etc/dropgitbox and the data in /var/lib/dropgitbox.

Examples:

```sh
dropgitbox service uninstall client
sudo dropgitbox service uninstall server
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox config

Show which config file is used.

```text
dropgitbox config
```

Show which config file is used, the order config files are searched in, and the file that commands such as join and setup save settings to.

packaging/config.example.toml in the release archive (or /usr/share/doc/dropgitbox/config.example.toml from a package) documents every setting.

Examples:

```sh
dropgitbox config
dropgitbox --config ~/box.toml config
```

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |


## dropgitbox version

Print the version.

```text
dropgitbox version
```

Print dropgitbox's version, and the commit and date it was built from.

Inherited flags:

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` |  | read settings from FILE (default: search $XDG_CONFIG_HOME, $XDG_CONFIG_DIRS, /etc) |

