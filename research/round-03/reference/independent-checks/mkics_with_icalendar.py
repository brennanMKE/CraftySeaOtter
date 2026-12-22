"""Reads a mkics result with the icalendar package (a second reader besides the one in tests/mkics.py).
uv run --with icalendar --with x-wr-timezone mkics_with_icalendar.py BIN"""
import csv, subprocess, sys, tempfile, os
from datetime import date, datetime, timezone
import icalendar
rows = [('Dinner; "Café", 5\\6: Zoë', "2025-03-29 22:00", "2025-03-30 08:00", "Main St 5, London; UK", "First\nSecond, line; \\n in it\n\nEnd"),
        ("Camp", "2025-08-30", "2025-09-01", "", ""), ("Summer", "2025-07-01 09:00", "", "", "Zoë 🎂 日本語 " * 30 + "x"), ("Fair", "2025-03-04", "", "", "")]
want = [(datetime(2025, 3, 29, 22, tzinfo=timezone.utc), datetime(2025, 3, 30, 7, tzinfo=timezone.utc)), (date(2025, 8, 30), date(2025, 9, 2)),
        (datetime(2025, 7, 1, 8, tzinfo=timezone.utc), datetime(2025, 7, 1, 9, tzinfo=timezone.utc)), (date(2025, 3, 4), date(2025, 3, 5))]
with tempfile.TemporaryDirectory() as d:
    with open(d + "/a.csv", "w", newline="") as f:
        csv.writer(f).writerows([("title", "start", "end", "location", "notes")] + rows)
    subprocess.run([sys.argv[1], "--tz", "Europe/London", d + "/a.csv", d + "/a.ics"], check=True)
    cal = icalendar.Calendar.from_ical(open(d + "/a.ics", "rb").read())
for row, (s, e), ev in zip(rows, want, cal.walk("VEVENT"), strict=True):
    u = lambda x: x.astimezone(timezone.utc) if isinstance(x, datetime) else x
    got = (str(ev["SUMMARY"]), str(ev.get("LOCATION", "")), str(ev.get("DESCRIPTION", "")), u(ev["DTSTART"].dt), u(ev["DTEND"].dt))
    assert got == (row[0], row[3], row[4], s, e), (got, row)
    assert not ev.errors, ev.errors
print("icalendar", icalendar.__version__, "agrees on", len(rows), "events")
