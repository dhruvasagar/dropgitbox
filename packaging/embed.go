// Package packaging holds the files shipped in the release archives and
// packages. The service definitions and the server config are embedded, so
// that `dropgitbox service install` writes the same files the packages
// install.
package packaging

import _ "embed"

// SystemdUserUnit is the per-user systemd unit for the sync daemon. It runs
// /usr/bin/dropgitbox, the packaged binary.
//
//go:embed systemd/dropgitbox.service
var SystemdUserUnit string

// LaunchdAgent is the macOS launchd agent for the sync daemon, with
// @BINDIR@ and @LOGDIR@ placeholders.
//
//go:embed launchd/com.github.dhruvasagar.dropgitbox.plist
var LaunchdAgent string

// SystemdServerUnit is the server's sandboxed systemd unit. It runs
// /usr/bin/dropgitbox with /etc/dropgitbox/config.toml.
//
//go:embed systemd/dropgitbox-server.service
var SystemdServerUnit string

// ServerConfig is the server config installed as /etc/dropgitbox/config.toml.
//
//go:embed config.server.toml
var ServerConfig string
