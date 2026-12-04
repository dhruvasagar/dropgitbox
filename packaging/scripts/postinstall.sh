#!/bin/sh
set -e
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
	systemctl daemon-reload || true
fi
cat <<'MSG'
dropgitbox installed.

  Server node:   sudo dropgitbox service install server --public-url URL
                 sudo dropgitbox device add laptop
  Client device: dropgitbox join <invite>
                 dropgitbox repo add NAME ~/NAME
                 dropgitbox service install client

Docs: https://github.com/dhruvasagar/dropgitbox
MSG
