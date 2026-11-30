# Agent–server protocol, version 1 (draft)

Status: draft. The agent implements enrollment (section 4), heartbeat (section 5,
without `probes`), container discovery (section 7.1, without `databases`) and failure
handling for enrollment and heartbeat (section 10).

The key words MUST, MUST NOT, SHOULD and MAY are used as in RFC 2119.

## 1. Scope

This protocol covers what the agent and the monitoring server say to each other:
enrollment, liveness, discovery, database wait probes, snapshots and commands.

It does **not** carry metric history. Host and database metrics are collected by
existing exporters and shipped to the metrics store on their own channel. Discovery
carries only the latest CPU and memory use of each container.

The agent reports facts. The server decides what is an alert. Thresholds, hold
times and notification settings live only on the server.

## 2. Principles

- The agent MUST only make outbound HTTPS connections and MUST NOT listen on a
  network port.
- The server MUST NOT be able to run arbitrary commands on a host. Commands are a
  closed list (section 8).
- Database credentials MUST stay on the host. They are never sent to the server.
- Query text MUST have literal values removed before it leaves the host.
- A slow or unavailable server MUST NOT affect the host: short timeouts, bounded
  buffers, no unbounded retries.
- The agent MUST NOT update itself. Updates come from the package manager.

## 3. Transport

- HTTPS with certificate verification. There is no option to disable it. The only
  exception is plain HTTP to a server on the same machine (loopback), for development.
- Redirects are not followed.
- Base path `/api/agent/v1`. JSON, UTF-8. Timestamps are RFC 3339 in UTC.
- Request bodies are at most 1 MiB and MAY be gzip compressed.
- Request timeout: 10 s, except the command long poll (35 s).
- Every request sends `Authorization: Bearer <credential>` and
  `User-Agent: hostvigil-agent/<version>`.
- Both sides MUST ignore unknown JSON fields. Adding fields is compatible; removing
  or changing the meaning of a field requires `/v2`.

## 4. Enrollment

1. The operator adds a host on the server and receives an **enrollment token**:
   single use, valid for one hour.
2. The agent sends it to `POST /register`.
3. The server returns a `host_id` and a long lived **host credential**.
4. The agent stores both in `/var/lib/hostvigil/credentials` (mode 0600) and does
   not use the enrollment token again.

`HOSTVIGIL_TOKEN` in the configuration is the enrollment token. Putting a new token
there makes the agent enroll again. A stored credential is only ever sent to the
server that issued it.

```json
// POST /register   (Authorization: Bearer <enrollment token>)
{
  "hostname": "web-1",
  "agent_version": "0.1.0",
  "os": "ubuntu 24.04",
  "arch": "amd64"
}
// 201
{ "host_id": "h_01H...", "credential": "..." }
```

The server stores only a hash of the credential. Revoking it on the server stops
the agent from being accepted.

## 5. Heartbeat

`POST /heartbeat` every `interval` (default 10 s).

```json
{
  "sent_at": "2026-01-01T12:00:00Z",
  "agent_version": "0.1.0",
  "uptime_s": 86400,
  "probes": [{ "target": "db-main", "ok": true, "last_ok_at": "2026-01-01T11:59:58Z" }],
  "dropped_messages": 0
}
// 200
{ "server_time": "2026-01-01T12:00:00Z", "config_version": 7 }
```

- The server SHOULD treat a host as unreachable after **three missed intervals**
  (30 s by default).
- If `config_version` differs from the agent's, the agent calls `GET /config`.
- If the clocks differ by more than 5 s, the agent logs a warning. The server
  orders events by its own receive time when skew is detected.

## 6. Configuration from the server

`GET /config`

```json
{
  "config_version": 7,
  "interval_s": 10,
  "probes": [{ "target": "db-main", "enabled": true, "interval_s": 10, "min_wait_s": 3 }]
}
```

The server can enable, disable and pace probes for targets that are **already
defined on the host**. It cannot add a target, set an address or provide
credentials. The agent clamps intervals to at least 5 s.

## 7. Reports

All reports carry a `message_id` (unique per message) so the server can discard
duplicates after a retry.

### 7.1 Discovery — `POST /discovery`

Sent after start, then every 30 s while the container snapshot is fresh, and when
commanded.

```json
{
  "message_id": "m_...",
  "observed_at": "2026-01-01T12:00:00Z",
  "containers": [{ "name": "shop-web", "image": "shop-web:42", "state": "running",
                   "cpu_percent": 12.5, "memory_bytes": 2177000000 }],
  "databases": [{ "target": "db-main", "engine": "mariadb", "version": "10.11" }]
}
```

`cpu_percent` (share of the whole host, 0 to 100) and `memory_bytes` are optional.
A Swarm service with several tasks is one entry, with the use of its tasks added up.

Container environment variables, labels and command lines MUST NOT be sent; they
often contain secrets.

### 7.2 Probe result — `POST /probes`

```json
{
  "message_id": "m_...",
  "target": "db-main",
  "observed_at": "2026-01-01T12:00:00Z",
  "running": 6,
  "waiting": 27,
  "longest_wait_s": 48,
  "top": [
    {
      "query": "update `tokens` set `last_used_at` = ? where `id` = ?",
      "state": "Waiting for table level lock",
      "role": "waiting",
      "seconds": 48,
      "count": 22
    }
  ]
}
```

- `waiting` counts every kind of wait, including table and metadata locks, not
  only row locks.
- `role` is `waiting`, `blocking` or `running`.
- `top` has at most 20 entries and only those older than `min_wait_s`.
- `query` is normalised (section 9) and cut at 2000 characters.

### 7.3 Snapshot — `POST /snapshots`

The agent keeps the **last five minutes** of probe results and container usage in
memory. A snapshot sends that history plus the current state, so the evidence
survives even if the problem has already passed when the request arrives.

```json
{
  "message_id": "m_...",
  "command_id": "c_...",
  "taken_at": "2026-01-01T12:00:05Z",
  "history": [ { "observed_at": "...", "target": "db-main", "waiting": 3, "top": [] } ],
  "containers": [ { "name": "shop-web", "cpu_percent": 535.2, "memory_bytes": 2177000000 } ]
}
```

## 8. Commands

The agent keeps one long poll open: `GET /commands?wait=25`. The server answers as
soon as it has a command, or with an empty list after `wait` seconds.

```json
{ "commands": [ { "id": "c_...", "type": "snapshot", "expires_at": "..." } ] }
```

| `type` | Effect |
|---|---|
| `snapshot` | Send a snapshot (7.3) |
| `discover` | Send discovery (7.1) |
| `reload_config` | Call `GET /config` |

The agent MUST ignore unknown types and expired commands. There is no command
that takes a path, a query, a script or any other free text.

## 9. Query normalisation

Before sending, the agent replaces string, numeric, hexadecimal and date literals
with `?`, removes comments, and collapses value lists to `(?)`.

If a statement cannot be parsed with confidence, the agent sends only its leading
keyword and the table names it is sure of. **When in doubt, send less.**

## 10. Failures

| Response | Agent behaviour |
|---|---|
| Network error, 5xx | Retry with exponential backoff and jitter, at most 60 s apart |
| 401, 403 | Stop sending, log an error, retry once every 5 minutes |
| 413 | Drop that message and count it |
| 426 | Log that an upgrade is required, keep sending heartbeats only |
| 429 | Wait for `Retry-After` |

While the server is unreachable the agent buffers reports for up to **10 minutes
or 8 MiB**, whichever comes first, dropping the oldest. Reports older than two
minutes on arrival are stored as history and MUST NOT raise new alerts.

## 11. Open questions

- Should a credential rotate on a schedule?
- Should the agent also accept application events from a client library over a
  local socket, or should applications talk to the server directly?
- Which database engines come after MariaDB and MySQL?
- How is a host moved to another monitoring server?
