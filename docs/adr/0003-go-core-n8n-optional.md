# ADR 0003: Go core, n8n optional

**Status:** Accepted

## Context

n8n is attractive for wiring many services together, but:

- Interactive Discord chat (slash commands, buttons, modals) requires an always-on gateway
  connection, and n8n has no reliable Discord trigger for it.
- The reminder engine carries state and subtle rules (idempotency, snoozing, quiet hours) that are
  clearer and easier to test as code.
- Other users must be able to install Heed in a few steps. Adding n8n means one more system to
  install, configure, and maintain, and its license is not OSI-approved open source.

## Decision

The core is written in Go. n8n or a similar tool may run **alongside** Heed, never inside it. Heed
will provide outbound webhooks and a small HTTP API (send a notification, add an item) in a later
milestone, so users can connect Gmail, Notion, and other services through n8n without changing
the core.

## Consequences

- The product stands on its own; n8n is never a requirement.
- Heavy third-party integrations such as Gmail can grow as n8n workflows rather than Go code.
