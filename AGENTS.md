# AGENTS.md: nats-ws-gateway-and-server

Guidance for AI agents (and people) working on this repo. The user-facing overview is
[README.md](README.md). The reasoning behind the big choices is in the architecture decision
records, [`doc/adr/`](doc/adr/README.md): read the relevant ADR before reversing a decision, and
add a new ADR (from `doc/adr/template.md`) for any new significant one.

## What's here

- `cmd/nats-ws-gateway-and-server/`: the embedded NATS server plus the HTTP gateway on one
  port: the overlay (a websocket or POST per topic, the topic is the path), `QUERY /status`, and
  native NATS websocket on a reserved path ([ADR 0002](doc/adr/0002-native-nats-websocket-on-a-reserved-path.md)).
  `nats-cli/` beneath it is a bundled sub-executable, packaged with it.
- `cmd/nats-ws-gateway-and-server-logger/`: subscribes to `>` and writes JSON lines.
- `.github/templates/`: systemd units, env files, postinst scripts and the Apache snippet that
  CI packages into .deb/.rpm.

## Commits and PRs

- **Never commit to `main`**: branch, then open a PR.
- **Start of a task:** `git status`. Anything uncommitted that isn't yours is the owner's own
  editing: commit it first, on its own ("Dave's edit before …"), so the two stay separable.
- **One change per commit**, the message saying what and why, written to a file and committed
  with `git commit -F`, ending with the `Co-Authored-By` line.
- **Subjects are conventional commits, and CI reads them:** the release job bumps each app's
  version from the subjects of commits touching `cmd/<app>/`: `feat:`/`feat(...)` is minor,
  `fix:` patch, `BREAKING CHANGE` or `!: ` major.
- **Docs travel with the change:** a commit that changes `cmd/` also changes the Markdown it
  affects (README, this file, an ADR), or says why not on a line `Docs: none, <reason>`.
- **Verify before saying done:** `gofmt -l cmd`, `go vet ./cmd/nats-ws-gateway-and-server/...`,
  `go test ./cmd/...`, `make build`.
- **PR descriptions** say what changed and why, the choices made that the request didn't spell
  out, the tests, what was verified and how, what was not verified, and which docs changed.
- **Never** rewrite shared history or skip checks; fix what they report.
