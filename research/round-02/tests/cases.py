# makes recur cases with python-dateutil as the reference
import json
from datetime import datetime as D, timezone as Z
from zoneinfo import ZoneInfo
from dateutil.rrule import rrulestr
C=[("daily_count","America/New_York","20260101T090000","FREQ=DAILY;COUNT=5","2026-01-01","2026-02-01",[]),
("count_before_range","America/New_York","20260101T090000","FREQ=DAILY;COUNT=5","2026-01-04","2026-02-01",[]),
("weekly_dst","America/New_York","20260302T090000","FREQ=WEEKLY;COUNT=3","2026-01-01","2027-01-01",[]),
("monthly_31","Europe/Paris","20260131T090000","FREQ=MONTHLY;COUNT=6","2026-01-01","2028-01-01",[]),
("leap_day","America/New_York","20240229T090000","FREQ=YEARLY;COUNT=3","2024-01-01","2040-01-01",[]),
("dst_gap","America/New_York","20260307T023000","FREQ=DAILY;COUNT=4","2026-01-01","2027-01-01",[]),
("biweekly_wkst_default","America/New_York","20260106T090000","FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,SU;COUNT=4","2026-01-01","2027-01-01",[]),
("biweekly_wkst_su","America/New_York","20260106T090000","FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,SU;COUNT=4;WKST=SU","2026-01-01","2027-01-01",[]),
("last_workday","America/New_York","20260130T090000","FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=5","2026-01-01","2027-01-01",[]),
("last_friday","America/New_York","20260130T090000","FREQ=MONTHLY;BYDAY=-1FR;COUNT=4","2026-01-01","2027-01-01",[]),
("last_day","America/New_York","20260131T090000","FREQ=MONTHLY;BYMONTHDAY=-1;COUNT=4","2026-01-01","2027-01-01",[]),
("thanksgiving","America/New_York","20261126T120000","FREQ=YEARLY;BYMONTH=11;BYDAY=4TH;COUNT=3","2026-01-01","2030-01-01",[]),
("friday_13","America/New_York","20260213T090000","FREQ=MONTHLY;BYDAY=FR;BYMONTHDAY=13;COUNT=4","2026-01-01","2030-01-01",[]),
("until_inclusive","UTC","20260101T090000","FREQ=DAILY;UNTIL=20260103T090000Z","2026-01-01","2027-01-01",[]),
("exdate_counts","America/New_York","20260101T090000","FREQ=DAILY;COUNT=5","2026-01-01","2027-01-01",["20260103T090000"]),
("yearly_byday_all","America/New_York","20260518T090000","FREQ=YEARLY;BYDAY=20MO;COUNT=2","2026-01-01","2030-01-01",[]),
("daily_bymonth","UTC","20260130T090000","FREQ=DAILY;BYMONTH=1,3;COUNT=4","2026-01-01","2027-01-01",[]),
("far_range","America/New_York","20000103T090000","FREQ=WEEKLY;BYDAY=MO","2026-06-01","2026-06-16",[]),
("no_rule","America/New_York","20260101T090000","","2026-01-01","2027-01-01",[])]
out=[]
for n,tz,s,r,a,b,ex in C:
    z=ZoneInfo(tz); start=D.strptime(s,"%Y%m%dT%H%M%S"); lo=D.fromisoformat(a).replace(tzinfo=Z.utc); hi=D.fromisoformat(b).replace(tzinfo=Z.utc)
    import itertools
    rr=[start] if not r else itertools.takewhile(lambda d:d.year<2041,rrulestr(r.replace('090000Z','090000'),dtstart=start))
    exs={D.strptime(e,"%Y%m%dT%H%M%S") for e in ex}
    e=[u.strftime("%Y-%m-%dT%H:%M:%SZ") for d in rr if d not in exs for u in [d.replace(tzinfo=z).astimezone(Z.utc)] if lo<=u<hi]
    L=["BEGIN:VCALENDAR","VERSION:2.0","PRODID:-//t//t//EN","BEGIN:VEVENT","UID:1","DTSTAMP:20250101T000000Z","SUMMARY:x",f"DTSTART:{s}Z" if tz=="UTC" else f"DTSTART;TZID={tz}:{s}"]
    if r:
        l="RRULE:"+r; L.append(l if len(l)<40 else l[:30]+"\r\n "+l[30:])
    L+=[f"EXDATE;TZID={tz}:{x}" for x in ex]+["END:VEVENT","END:VCALENDAR",""]
    out.append(dict(name=n,ics="\r\n".join(L),lo=a+"T00:00:00Z",hi=b+"T00:00:00Z",want=e))
json.dump(out,open("recur.json","w"),indent=1)
for o in out: print(o['name'],o['want'][:5])
