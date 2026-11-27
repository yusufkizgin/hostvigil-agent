# Agent–server protocol (draft)

Nothing in this document is implemented yet. It lists what has to be agreed before
the first network code is written.

## Principles

- The agent only makes outbound HTTPS connections. It opens no port to the internet.
- Every request is authenticated with a per-host token that can be revoked.
- Query text is sent only with literal values removed.
- The server must never be able to run arbitrary commands on a host.
- A server that is down or slow must not affect the host: short timeouts, bounded buffers.

## Messages

| Message | Purpose |
|---|---|
| register | Introduce the host and the agent version |
| heartbeat | Show that the agent is alive |
| discovery | List containers and databases found on the host |
| probe result | Report queries that are running or waiting |
| snapshot | Capture running queries and container usage when an alert fires |

## Open questions

- Which metrics come from existing exporters, and which does the agent collect itself?
- How does the server ask for a snapshot when the agent only connects outbound?
- How is the protocol versioned?
- How long does the agent buffer data while the server is unreachable?
