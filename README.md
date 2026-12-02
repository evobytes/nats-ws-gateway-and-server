[![Build and Release](https://github.com/evobytes/nats-ws-gateway-and-server/actions/workflows/build-apps.yml/badge.svg?branch=main)](https://github.com/evobytes/nats-ws-gateway-and-server/actions/workflows/build-apps.yml)

## nats-ws-gateway-and-server

An all-in-one NATS.io server c/w a WebSocket http server.

### Build (Linux / MacOS / WSL2)

Using a Linux/Unix system, pull the repo and

- Use **make** to run or build for your current processor architecture - i.e. X86 or Arm.

Note that Arm/MacOS builds are untested by me but assumed to work.

### Testing during or after development

- Run the server - e.g. cd cmd/nats-ws-gateway-and-server; go run .
- Open the file client-examples/local-test.html on two browsers and use the "Send" button to exchange messages, via NATS in the middle. The pre-set topic is "a-topic" but of course that could be any of your choosing should you change that file to suit.

#### Tested environment

This app was developed on Ubuntu 24.04 LTS Linux so no guarantees of completeness on other development platforms are made.

### Clients

Examples of various clients using WebSockets to connect are provided.

- C#
- Go
- Python
- Javascript in HTML

While the examples provided should work, they do not feature any security provision.
This should be the responsibility of the proxy environment.
Client apps running on the same host as the server app could use ws://127.1:8080/ to connect.
Native NATS is run on port 5050.

## Native NATS over WebSocket

Alongside the topic-per-URL WebSocket above, the same port serves native NATS clients over
WebSocket on one reserved path, `/native/ws` (behind the Apache `/nats/` location:
`wss://<dns>/nats/native/ws`). A native client gets everything NATS offers on one connection:
any subjects, wildcards, request/reply, queue groups and headers.

```js
import { wsconnect } from "https://cdn.jsdelivr.net/npm/@nats-io/nats-core@3.5.0/+esm";

const nc = await wsconnect({ servers: "wss://<dns>/nats/native/ws" });
nc.subscribe("a-topic", { callback: (err, msg) => console.log(msg.subject, msg.string()) });
nc.publish("a-topic", "hello from a native client");
```

Go: `nats.Connect("wss://<dns>/nats/native/ws")`. A browser example is in
client-examples/native-test.html.

Both kinds of client share one subject space: a native publish to `a-topic` reaches WebSocket
clients on `/a-topic`, and the reverse. WebSocket (topic) clients receive the payload only, not
NATS headers or reply subjects; the `ping` they send is swallowed, but a native client's `ping`
is delivered as a message.

| Variable | Default | |
| --- | --- | --- |
| `NATS_WS_NATIVE` | `1` | `0` turns native WebSocket off |
| `NATS_WS_NATIVE_PATH` | `/native/ws` | Must not be a valid topic (so include an inner `/`), nor end `/leafnode` or `/mqtt` |

There is no separate port: the embedded server listens on an ephemeral loopback port that only
the gateway forwards to. Native clients have no authentication of their own; as with the topic
WebSocket, that is the front proxy's job. The reasoning is in
[ADR 0002](doc/adr/0002-native-nats-websocket-on-a-reserved-path.md).

## Special methods

The http api supports a `/status` endpoint that must be requested using the `QUERY` method.
It returns status for the server, including observed topics and info for each.

```bash
$ curl -X QUERY http://127.0.0.1:8080/status
{
  "uptime": "48.394s",
  "topics": [
    {
      "name": "testing123",
      "lastMessage": "2026-07-31T15:16:05Z",
      "messageCount": 1
    }
  ]
}
```
