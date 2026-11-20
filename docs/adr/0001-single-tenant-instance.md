# ADR 0001: One instance per person

**Status:** Accepted

## Context

Heed targets Universitas Brawijaya students. Storing many people's credentials on one server means
a single breach exposes every account, and a SIAM password also unlocks Brone and likely the
student's university email.

## Decision

Each person runs their own instance with a dedicated Discord bot, database, and encryption key.
Two people on the same Discord server use two bots and two instances.

## Consequences

- The core has no user table, channel mapping, or ownership checks. The guard in the Discord
  adapter (`Authorized`) is a second line of defense alongside channel permissions.
- Data sharing between people is handled by services built for it, such as shared calendars in
  Google Calendar, not by communication between instances.
- No operator ever holds another person's credentials.
- Every user needs somewhere to host the bot. A small static image without CGO keeps that cost
  close to zero.
