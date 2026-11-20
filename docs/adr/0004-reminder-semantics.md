# ADR 0004: Reminder semantics

**Status:** Accepted

## Context

A faulty reminder system fails in two harmful ways: it misses deadlines, or it floods the user
until they mute the bot. The bot can also go down, Discord can fail, and lecturers can change
deadlines.

## Decision

1. **Pure engine.** `reminder.Evaluate(policy, now, items, sent)` performs no I/O and never reads
   the clock.
2. **One message per item per evaluation.** When several offsets elapse at once, send the most
   urgent one and mark all of them handled.
3. **Record, send, roll back on failure.** Delivery failures are retried; database failures never
   cause a reminder to be resent every minute. The residual risk, a crash between recording and
   sending, loses a single reminder and is accepted because it is rare.
4. **Quiet hours defer, never drop,** and do not apply to deadlines that are already very close.
5. **A changed deadline resets reminder history and snoozes,** because the old offsets no longer
   apply.
6. **An empty feed is never trusted** as a signal that every task was deleted.

## Consequences

Behavior is testable with case tables and a fake clock, and every rule above is covered by tests.
