# jobs

Recurrence (RFC 5545) and keyed occurrences. S13 task 1 is built: `ParseRule`,
`Schedule.Occurrences` and `Schedule.Next`. The durable job table, leases and
catch-up policies arrive in S13 task 2.

- DAILY, WEEKLY, MONTHLY and YEARLY with INTERVAL, COUNT, UNTIL, BYMONTH,
  BYMONTHDAY, BYYEARDAY, BYDAY (numbered too), BYHOUR, BYMINUTE, BYSECOND,
  BYSETPOS and WKST, plus EXDATE and RDATE. Sub-daily frequencies, BYWEEKNO
  and BYEASTER are refused with `ErrUnsupported`.
- Every schedule is anchored in a named IANA zone. An occurrence key is its
  wall-clock start in that zone; the instant is derived from it.
- A wall time the clocks skip runs once, after the gap; a wall time that
  happens twice runs once, the first time (TIME-01).

See [spec §12.7](../../../docs/FamLogic-Rebuild.md#delivery).
