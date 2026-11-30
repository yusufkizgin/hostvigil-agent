# hostvigil-agent

Open source server-side agent for HostVigil, a monitoring system for servers,
containers and databases.

This repository contains the agent only. The HostVigil server is a separate product
and is not open source. The wire protocol between them is documented here.

> **Status: pre-alpha.** The agent enrolls with a server, sends heartbeats and, if
> enabled, reports containers. It does not check databases yet.

## Install

Debian and Ubuntu, amd64 or arm64. Add the apt repository once, as root:

```sh
curl -fsSL https://yusufkizgin.github.io/hostvigil-agent/key.gpg -o /usr/share/keyrings/hostvigil-agent.gpg
echo "deb [signed-by=/usr/share/keyrings/hostvigil-agent.gpg] https://yusufkizgin.github.io/hostvigil-agent stable main" > /etc/apt/sources.list.d/hostvigil-agent.list
apt update
NEEDRESTART_MODE=l apt install hostvigil-agent
```

Installing does not start the service; configure it first.

To update later:

```sh
apt update && NEEDRESTART_MODE=l apt install --only-upgrade hostvigil-agent
```

The package restarts only its own services. `NEEDRESTART_MODE=l` keeps `needrestart`, if
installed, from restarting other services after the installation. The packages are also attached to
each [release](https://github.com/yusufkizgin/hostvigil-agent/releases), with `SHA256SUMS`.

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
