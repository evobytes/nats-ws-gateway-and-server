# 0001. Record architecture decisions

- Status: Accepted
- Date: 2026-12-02

## Context

This gateway is small, but its choices are not obvious from the code: why the overlay binds one
websocket to one topic, why `ping` is swallowed, why the embedded server runs without auth, why
native NATS websocket rides on the overlay's port. That reasoning lives in conversations, often
with AI agents, which won't be available to the next person or agent.

## Decision

Keep lightweight ADRs in `doc/adr/`, one file per decision, numbered, using
[template.md](template.md), in the style of Runly's. [AGENTS.md](../../AGENTS.md) summarises how to
work on the repo; ADRs keep the why.

## Consequences

New significant decisions get an ADR in the same change. Reversals get a new ADR that
supersedes the old one, never an edit that erases it.
