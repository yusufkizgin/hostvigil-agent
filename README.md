# hostvigil-agent

Open source server-side agent for HostVigil, a monitoring system for servers,
containers and databases.

This repository contains the agent only. The HostVigil server is a separate product
and is not open source. The wire protocol between them is documented here.

> **Status: pre-alpha.** The agent enrolls with a server, sends heartbeats and, if
> enabled, reports containers. It does not check databases yet.

## Install

Debian and Ubuntu, amd64 or arm64. Download the package for your architecture and
`SHA256SUMS` from the [releases page](https://github.com/yusufkizgin/hostvigil-agent/releases),
then:

```sh
sha256sum --check --ignore-missing SHA256SUMS
sudo dpkg -i hostvigil-agent_*.deb
```

Installing does not start the service; configure it first. A public apt repository is planned.

## Configure

Edit `/etc/hostvigil/agent.env`, then:

```sh
sudo systemctl enable --now hostvigil-agent
journalctl -u hostvigil-agent -f
```

## Containers (optional)

```sh
sudo systemctl enable --now hostvigil-docker
```

Access to the Docker socket is as powerful as root, so the agent itself never gets it.
A separate service, `hostvigil-docker`, has that access. It has no network, takes no
input and writes one file with the name, image, state, CPU and memory use of each
container. The agent reads that file and sends it to the server. Environment variables,
commands, mounts and labels are never included.

## Settings

| Variable | Required | Default |
|---|---|---|
| `HOSTVIGIL_SERVER_URL` | yes (https only) | |
| `HOSTVIGIL_TOKEN` | to enroll (single use) | |
| `HOSTVIGIL_INTERVAL` | no, minimum 5s | `10s` |
| `HOSTVIGIL_STATE_DIR` | no | `/var/lib/hostvigil` |
| `HOSTVIGIL_DOCKER_SNAPSHOT` | no | `/run/hostvigil-docker/containers.json` |

## Develop

```sh
go test ./...
go run ./cmd/hostvigil-agent version
```

See [docs/protocol.md](docs/protocol.md) for the draft protocol.

## License

[Apache-2.0](LICENSE)
