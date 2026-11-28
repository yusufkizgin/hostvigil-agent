# hostvigil-agent

Open source server-side agent for HostVigil, a monitoring system for servers,
containers and databases.

This repository contains the agent only. The HostVigil server is a separate product
and is not open source. The wire protocol between them is documented here.

> **Status: pre-alpha.** The agent enrolls with a server and sends heartbeats. It does
> not discover containers or check databases yet.

## Install

There are no releases yet. Debian packages are built and install-tested in CI.
A public apt repository is planned.

## Configure

Edit `/etc/hostvigil/agent.env`, then:

```sh
sudo systemctl enable --now hostvigil-agent
journalctl -u hostvigil-agent -f
```

| Variable | Required | Default |
|---|---|---|
| `HOSTVIGIL_SERVER_URL` | yes (https only) | |
| `HOSTVIGIL_TOKEN` | to enroll (single use) | |
| `HOSTVIGIL_INTERVAL` | no, minimum 5s | `10s` |
| `HOSTVIGIL_STATE_DIR` | no | `/var/lib/hostvigil` |

## Develop

```sh
go test ./...
go run ./cmd/hostvigil-agent version
```

See [docs/protocol.md](docs/protocol.md) for the draft protocol.

## License

[Apache-2.0](LICENSE)
