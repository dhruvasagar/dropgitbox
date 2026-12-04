# Command line

One binary, `dropgitbox`, provides every command, for the server node and
for devices alike. This page covers what all commands have in common. The
[command reference](cli-reference.md) documents each command and flag, and
is generated from the same definitions as `--help`.

## Commands

| Command | What it does | Where |
| --- | --- | --- |
| `server` | Run the server in the foreground | Server |
| `device add\|list\|show\|rotate\|revoke` | Invite devices, check on them, replace or revoke their tokens | Server |
| `repo delete NAME` | Delete a repo from the server (to its trash), after confirmation | Server |
| `join INVITE` | Connect this device to a server | Device |
| `repo list` | List the repos on the server, and where each is synced here | Device |
| `repo add NAME [DIR]` | Start syncing a repo, creating it on the server if new | Device |
| `watch` | Run the sync daemon in the foreground | Device |
| `sync` | Commit and sync now | Device |
| `status [--short\|--json]` | The daemon's state, and each repo's details | Device |
| `events [--json]` | Stream the daemon's events | Device |
| `notify test` | Check desktop notifications and the hook command | Device |
| `resolve [--ours\|--theirs] [PATH...]` | Mark conflicted files resolved; the last one finishes the merge | Device |
| `log [PATH...]` | Show a repo's history | Device |
| `restore --rev REV PATH...` | Bring files back from an earlier commit | Device |
| `service install\|uninstall\|start\|stop\|restart client\|server` | Run the sync daemon (`client`) or the server (`server`) as a background service | Both |
| `service status [client\|server]` | Whether the services are installed and running | Both |
| `config` | Show which config file is used | Both |
| `version` | Print the version | Both |
| `completion bash\|zsh\|fish` | Print a shell completion script | Both |

## Getting help

Every command and subcommand explains itself, with a description, examples
and its flags:

```sh
dropgitbox --help              # every command, grouped
dropgitbox repo add --help     # one command; also: dropgitbox help repo add
dropgitbox device add --help
man dropgitbox                 # everything on one page
```

`install.sh` and the packages install the man page. The release archives
have it in `man/dropgitbox.1`.

## Flags

- Long flags take two dashes: `--dir ~/Box`, or `--dir=$HOME/Box`. A long
  flag typed with one dash gets a hint to use two.
- The one-letter flags are `-h` (help), `-v` (`--verbose`, for `server`
  and `watch`) and `-n` (`log --number`). The version is
  `dropgitbox --version` or `dropgitbox version`.
- Flags and arguments can come in any order: `device add laptop --url URL`
  and `device add --url URL laptop` are the same. After `--`, everything is
  an argument, for file names starting with a dash.
- `--config FILE` works with every command.

## Which repo

Commands that act on synced repos take `--dir DIR`, the directory of a
repo on this device:

- `sync`, `status` and `watch` act on the repo in `--dir`; else on the
  synced repo containing the current directory; else on every repo in the
  config.
- `resolve`, `log` and `restore` act on one repo: the one in `--dir`, or
  the one containing the current directory. Their PATH arguments are relative to
  the current directory, as in git, or to `--dir` when it's given, like
  `git -C`.

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | The command failed. The reason is printed on stderr, starting `dropgitbox:` |
| `2` | The command was used wrongly: an unknown command or flag, a missing argument, or flags that can't go together. A hint points to its `--help` |

For example, `sync` exits with `1` if any repo failed to sync, and
`status --short` always exits with `0`, so it's safe in a status bar.

## Renamed commands

Some commands were renamed in v0.3.0. The old commands still work for
now, with a notice, but are no longer documented. `-v` no longer prints the
version:

| Before | Now |
| --- | --- |
| `setup --repo NAME --dir DIR` | `repo add NAME DIR` |
| `repos` | `repo list` |
| `-v` for the version | `--version` (`-v` now always means `--verbose`) |

## Shell completion

Completion covers commands and flags, plus device names for
`device show`, `rotate` and `revoke`, the repos on the server for
`repo add`, and the conflicted files for `resolve`.

The `.deb` and `.rpm` packages install it for bash, zsh and fish. The
release archives carry the scripts in `completions/`. Otherwise, generate
them from the binary:

```sh
# bash (needs the bash-completion package)
dropgitbox completion bash > ~/.local/share/bash-completion/completions/dropgitbox
# zsh: add  fpath=(~/.zfunc $fpath)  before compinit in ~/.zshrc
mkdir -p ~/.zfunc && dropgitbox completion zsh > ~/.zfunc/_dropgitbox
# fish
dropgitbox completion fish > ~/.config/fish/completions/dropgitbox.fish
```

Start a new shell afterwards.
