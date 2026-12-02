# 0002. Serve native NATS websocket on a reserved path of the gateway's port

- Status: Accepted
- Date: 2026-12-02

## Context

The gateway's websocket is an overlay: the URL path is the topic, each text frame is published to
it, and every message on it comes back as a frame. That suits simple clients, but it can't do
what a NATS client does: several subjects on one connection, wildcards, request/reply, queue
groups, headers. Native NATS clients (nats.js `wsconnect`, nats.go with `ws://`) speak the NATS
protocol over websocket, which the embedded nats-server supports. Both have to work, side by side,
in the same subject space.

nats-server's websocket support is its own HTTP listener with an unexported handler: it can't be
mounted on the gateway's mux. It accepts an upgrade on any path (except paths ending `/leafnode`
or `/mqtt`), needs TLS unless `NoTLS` is set, and is TCP only: every nats-server listener is
hard-coded to `tcp`, so a unix socket isn't possible without bridging the protocol ourselves.

Considered:

- **A second public port** for native websocket: another port to proxy, firewall and document.
- **A unix socket** between gateway and server: not supported by nats-server (above).
- **The gateway's own port, one reserved path, proxied to a loopback listener**: no new port;
  Apache's `/nats/` location, OIDC and the systemd unit stay as they are.

The embedded server also had `MaxControlLine: 256`. A native client's first line, CONNECT, is
JSON with its name, version, options and any credentials; a 150-character client name already
made it fail with `maximum control line exceeded`.

## Decision

- nats-server listens for native websocket on `127.0.0.1`, an ephemeral port, `NoTLS` (the front
  proxy terminates TLS). The gateway learns the port from `ns.WebsocketURL()`. There is no setting
  to expose that listener directly: the reserved path is the only way in.
- The gateway's handler sends `NATS_WS_NATIVE_PATH` (default `/native/ws`) to it through
  `httputil.ReverseProxy`, rewriting the path to `/`. Every other request is handled as before.
- The reserved path must contain a character a topic can't (in practice an inner `/`), so it can
  never shadow a topic, and must not end `/leafnode` or `/mqtt`. Startup refuses any other.
  `/native` alone would be the topic `native`; behind Apache `/nats/native` reaches the gateway as
  `/native`, which is why the path is `/native/ws` (from a browser, `/nats/native/ws`).
- `NATS_WS_NATIVE=0` turns native websocket off. It is on by default: nothing becomes reachable
  that the front proxy doesn't already gate.
- `MaxControlLine` is 4096, nats-server's own default.
- Native clients get no auth of their own: like the overlay, they are gated by the front proxy
  (Apache with OIDC); a browser passes the session cookie on the upgrade.

## Consequences

- Native clients can use any subject, wildcards (including `>`, so they can see all traffic),
  request/reply and headers. The overlay still binds one connection to one topic.
- Between the two: a native publish to `foo` reaches overlay clients on `/foo` and the reverse.
  Overlay clients get the payload only: headers and reply subjects are dropped. The overlay's
  `ping` filter applies only to overlay clients; a native `ping` is delivered.
- `/status`, the logger and `nats-cli` see native traffic with no change (they subscribe to `>`).
- nats-server reads `X-Forwarded-For` only when it is a single IP, and then only to label its log
  lines; `/connz` shows the socket's address (127.0.0.1). The proxy sends one IP: the last hop of
  any incoming header (the one the front proxy added), else the peer.
- The 4096-byte control line applies to TCP clients on `NATS_PORT` too.
- The loopback listener, like `NATS_PORT`, is reachable by other processes on the host.
- If a later nats-server exports its websocket handler, the proxy hop could go; nothing else
  would change for clients.
