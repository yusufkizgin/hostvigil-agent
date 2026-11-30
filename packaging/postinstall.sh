#!/bin/sh
set -e

if ! getent group hostvigil >/dev/null; then
    groupadd --system hostvigil
fi
if ! getent passwd hostvigil >/dev/null; then
    useradd --system --gid hostvigil --no-create-home --home-dir /nonexistent \
        --shell /usr/sbin/nologin hostvigil
fi

# Used only by the optional Docker reader.
if ! getent passwd hostvigil-docker >/dev/null; then
    useradd --system --gid hostvigil --no-create-home --home-dir /nonexistent \
        --shell /usr/sbin/nologin hostvigil-docker
fi

chown root:hostvigil /etc/hostvigil/agent.env
chmod 0640 /etc/hostvigil/agent.env

if [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    # Restart only if it is already running; a fresh install is started by the user
    # after the configuration has been filled in.
    systemctl try-restart hostvigil-agent.service hostvigil-docker.service
fi
