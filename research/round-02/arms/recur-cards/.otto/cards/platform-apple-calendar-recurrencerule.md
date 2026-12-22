# Calendar.RecurrenceRule (platform:apple/foundation/calendar-recurrencerule)
Ships with macOS 15 and later in Foundation. Keywords: calendar, recurrence, rrule.
Use when: computing the dates of a repeating event. It covers the RFC 5545 rule parts, but does not parse RRULE text or iCalendar files.
`rule.recurrences(of: start, in: range)` returns a lazy sequence; the time zone comes from the rule's `calendar`.
Pitfalls (verified on macOS 27):
- With `in: range`, `.afterOccurrences(n)` counts from the start of the range, not from the event's start. To respect COUNT, iterate without a range and filter.
- The default matching policy moves missing days: a monthly event on the 31st lands on March 1. RFC 5545 skips such months; use `matchingPolicy: .strict`.
- `.strict` also drops a time skipped by daylight saving. RFC 5545 keeps it, shifted by the gap (02:30 becomes 03:30). Match days strictly, then set the time yourself.
- Negative `setPositions` with plain weekdays gives wrong dates (last workday of February 2026 came back as March 6). Expand the period and pick the position yourself.
- Week start (WKST) comes from `calendar.firstWeekday`. RFC 5545 defaults to Monday; a Gregorian calendar here defaults to Sunday. It changes results when the interval is above 1.
