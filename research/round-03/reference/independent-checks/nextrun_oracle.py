"""Second implementation of nextrun: scans real time minute by minute with Python's zoneinfo.
Usage: nextrun_oracle.py            print the expected values used in tests/nextrun.py
       nextrun_oracle.py fuzz BIN   compare BIN with this oracle on random cases"""
import calendar, random, subprocess, sys
from datetime import date, datetime, timedelta, timezone
from functools import lru_cache
from zoneinfo import ZoneInfo
DAYS = "mon tue wed thu fri sat sun".split()
ORD = ["first", "second", "third", "fourth"]
UTC = timezone.utc


@lru_cache(None)
def instant(zone, day, hh, mm):
    """First instant whose local time is at or after the target, scanning forward by minutes."""
    z = ZoneInfo(zone)
    want = datetime(day.year, day.month, day.day, hh, mm)
    u = want.replace(tzinfo=UTC) - timedelta(hours=16)
    while u.astimezone(z).replace(tzinfo=None) < want:
        u += timedelta(minutes=1)
    return u


def matches(rule, d):
    w = rule.lower().split(" at ")[0].split()
    if w == ["daily"]: return True
    if w == ["weekdays"]: return d.weekday() < 5
    if w[0] == "monthly":
        n = calendar.monthrange(d.year, d.month)[1]
        if len(w) == 3: return d.day == min(int(w[2]), n)
        if d.weekday() != DAYS.index(w[3]): return False
        return d.day + 7 > n if w[2] == "last" else (d.day - 1) // 7 == ORD.index(w[2])
    return DAYS[d.weekday()] in w[0].split(",")


def runs(zone, frm, n, rule):
    f = datetime.fromisoformat(frm.replace("Z", "+00:00"))
    hh, mm = map(int, rule.lower().split(" at ")[1].split(":"))
    d, out = f.astimezone(UTC).date() - timedelta(days=2), []
    while len(out) < n:
        if matches(rule, d):
            u = instant(zone, d, hh, mm)
            if u > f: out.append(u.astimezone(ZoneInfo(zone)).isoformat())
        d += timedelta(days=1)
    return out


CASES = {
 "daily_runs": ("Europe/Berlin", "2025-06-10T12:00:00Z", 3, "daily at 09:15"),
 "weekdays_skip_weekend": ("Asia/Tokyo", "2025-05-16T00:00:00Z", 3, "weekdays at 08:00"),
 "named_days": ("America/Chicago", "2025-07-01T00:00:00Z", 4, "mon,thu at 17:45"),
 "monthly_on_day": ("UTC", "2025-11-20T00:00:00Z", 3, "monthly on 15 at 06:00"),
 "monthly_nth_weekday": ("Europe/London", "2025-01-01T00:00:00Z", 3, "monthly on second tue at 10:00"),
 "monthly_last_weekday": ("UTC", "2025-01-01T00:00:00Z", 6, "monthly on last fri at 16:00"),
 "from_with_other_offset": ("Asia/Kolkata", "2025-04-30T23:00:00-07:00", 2, "daily at 11:00"),
 "capitals_accepted": ("UTC", "2025-01-01T00:00:00Z", 2, "Monthly on LAST Fri at 16:00"),
 "monthly_31_uses_last_day": ("UTC", "2024-01-01T00:00:00Z", 6, "monthly on 31 at 23:30"),
 "monthly_30_across_february": ("Europe/Paris", "2025-01-30T12:00:00+01:00", 3, "monthly on 30 at 12:00"),
 "same_wall_time_over_spring_change": ("America/New_York", "2025-03-07T15:00:00Z", 4, "daily at 09:00"),
 "same_wall_time_over_autumn_change": ("Europe/London", "2025-10-24T09:00:00Z", 4, "daily at 09:00"),
 "skipped_time_runs_after_skip": ("America/New_York", "2025-03-08T00:00:00Z", 3, "daily at 02:30"),
 "skipped_time_in_europe": ("Europe/Berlin", "2025-03-29T00:00:00Z", 3, "daily at 02:15"),
 "skipped_midnight": ("Africa/Cairo", "2024-04-24T12:00:00Z", 3, "daily at 00:00"),
 "half_hour_skip": ("Australia/Lord_Howe", "2025-10-03T20:00:00Z", 3, "daily at 02:10"),
 "repeated_time_runs_first_only": ("America/New_York", "2025-11-01T12:00:00Z", 3, "daily at 01:30"),
 "starting_inside_repeated_hour": ("America/New_York", "2025-11-02T06:10:00Z", 2, "daily at 01:30"),
 "starting_just_after_skip": ("America/New_York", "2025-03-09T07:00:00Z", 2, "daily at 02:30"),
 "repeated_time_in_europe": ("Europe/Berlin", "2025-10-25T12:00:00Z", 2, "daily at 02:30"),
 "local_day_differs_from_utc_day": ("Pacific/Auckland", "2025-06-01T13:00:00Z", 3, "mon at 07:00"),
 "local_month_differs_from_utc_month": ("Pacific/Kiritimati", "2025-02-28T09:00:00Z", 2, "monthly on 1 at 00:30"),
}
if __name__ == "__main__":
    if sys.argv[1:2] == ["fuzz"]:
        rnd, bad, N = random.Random(5), 0, 1500
        zones = ["America/New_York", "Europe/London", "Australia/Lord_Howe", "Africa/Cairo", "America/Havana", "Asia/Kolkata", "America/Santiago", "Pacific/Auckland", "Asia/Beirut"]
        for _ in range(N):
            z = rnd.choice(zones)
            rule = rnd.choice(["daily", "weekdays", "sat,sun", "sun", "monthly on %d" % rnd.randint(1, 31), "monthly on %s sun" % rnd.choice(ORD + ["last"])])
            rule += " at %02d:%02d" % (rnd.choice([0, 0, 1, 1, 2, 2, 3, 12, 23]), rnd.choice([0, 15, 30, 45]))
            f = (datetime(2024, 1, 1, tzinfo=UTC) + timedelta(minutes=15 * rnd.randint(0, 2 * 365 * 96))).isoformat()
            e = runs(z, f, 4, rule)
            g = subprocess.run([sys.argv[2], "-tz", z, "-from", f, "-n", "4", rule], capture_output=True, text=True).stdout.split()
            e = [x.replace("+00:00", "Z") for x in e]
            if e != g:
                bad += 1
                print(z, f, rule, e, g)
        print("fuzz: %d cases, %d differences" % (N, bad))
    else:
        import pprint
        pprint.pprint({k: v + (runs(*v),) for k, v in CASES.items()}, width=150, sort_dicts=False)
