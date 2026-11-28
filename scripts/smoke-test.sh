#!/bin/sh
# Install the package on this machine, run the service under systemd against a
# local stand-in server, then remove it. Needs root and systemd: for CI only.
set -eu

fail() {
    echo "smoke test failed: $1" >&2
    journalctl -u hostvigil-agent --no-pager -n 50 >&2 || true
    exit 1
}

log=$(mktemp)
python3 testdata/smoke_server.py > "$log" &
server=$!
trap 'kill "$server" 2>/dev/null || true' EXIT

dpkg -i dist/hostvigil-agent_*_amd64.deb
hostvigil-agent version
test "$(stat -c '%a %U %G' /etc/hostvigil/agent.env)" = "640 root hostvigil" || fail "agent.env permissions"
systemd-analyze verify /usr/lib/systemd/system/hostvigil-agent.service

cat > /etc/hostvigil/agent.env <<ENV
HOSTVIGIL_SERVER_URL=http://127.0.0.1:9099
HOSTVIGIL_TOKEN=smoke-token
HOSTVIGIL_INTERVAL=5s
ENV

systemctl enable --now hostvigil-agent
sleep 14

systemctl is-active --quiet hostvigil-agent || fail "service is not running"
test "$(grep -c register "$log")" = 1 || fail "expected exactly one registration"
test "$(grep -c heartbeat "$log")" -ge 2 || fail "expected at least two heartbeats"
test "$(stat -c '%a %U' /var/lib/hostvigil/credentials)" = "600 hostvigil" || fail "credential permissions"

# A restart must reuse the stored credential instead of the spent token.
systemctl restart hostvigil-agent
sleep 4
test "$(grep -c register "$log")" = 1 || fail "registered again after a restart"

dpkg -r hostvigil-agent
if systemctl is-active --quiet hostvigil-agent; then fail "service still running after removal"; fi
echo "smoke test passed"
