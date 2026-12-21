# jobs

Recurrence (RFC 5545), keyed occurrences and the durable job engine (S13).

**Recurrence** (`ParseRule`, `Schedule.Occurrences`, `Schedule.Next`)

- DAILY, WEEKLY, MONTHLY and YEARLY with INTERVAL, COUNT, UNTIL, BYMONTH,
  BYMONTHDAY, BYYEARDAY, BYDAY (numbered too), BYHOUR, BYMINUTE, BYSECOND,
  BYSETPOS and WKST, plus EXDATE and RDATE. Sub-daily frequencies, BYWEEKNO
  and BYEASTER are refused with `ErrUnsupported`.
- Every schedule is anchored in a named IANA zone. An occurrence key is its
  wall-clock start in that zone; the instant is derived from it.
- A wall time the clocks skip runs once, after the gap; a wall time that
  happens twice runs once, the first time (TIME-01).

**Engine** (`Engine`, tables `job_sources` and `job_runs`)

- A module registers a handler per kind and `Put`s sources (a schedule, a
  catch-up policy `run_once`, `skip` or `run_all`, a grace period, a payload).
- `Tick` records occurrences that have come due (each exactly once, by key),
  claims runs with a lease, runs them and settles them. Several engines can
  share one database; a run whose lease expired is taken over and only the
  holder can settle it.
- A handler may be called again after a crash, so it must dedupe on
  `Run.Key()`. This is the rule that keeps chore points and alarms from being
  awarded twice.
- Jobs pause while the post-restore outbound hold is on.

See [spec §12.7](../../../docs/FamLogic-Rebuild.md#delivery).
