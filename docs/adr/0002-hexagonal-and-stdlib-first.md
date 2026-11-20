# ADR 0002: Hexagonal architecture, standard library first

**Status:** Accepted

## Context

The application will grow to cover SIAM, Google Calendar, and possibly an LLM agent. Data sources
and chat platforms will change or multiply, and campus sites change without notice.

## Decision

- Business logic (`domain`, `reminder`, `app`) depends only on the interfaces in `ports`.
- Third-party libraries appear only in adapters: `discordgo` in `adapters/discord` and the SQLite
  driver in `cmd/heed/drivers.go`.
- Everything else uses the standard library. The iCal parser, encryption, scheduler, and CLI
  (`flag`) are implemented in-house because they are small and easy to test.
- Configuration comes only from the environment at this stage. Nested structures such as calendar
  lists and contacts will justify YAML when they arrive.

## Consequences

- The core is fully testable without a network, Discord, or a real database.
- A small dependency surface means fewer security updates, faster builds, and a smaller image.
- Some small code, such as the iCal parser, is maintained in-house. Its scope is deliberately
  limited to the subset Moodle emits, and it is tested.
