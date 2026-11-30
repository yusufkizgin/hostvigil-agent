#!/bin/sh
set -e

# On upgrade dpkg passes "upgrade"; keep the service running in that case.
if [ "$1" = "remove" ] && [ -d /run/systemd/system ]; then
    systemctl disable --now hostvigil-agent.service hostvigil-docker.service
fi
