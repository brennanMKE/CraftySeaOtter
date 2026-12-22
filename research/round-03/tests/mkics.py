#!/usr/bin/env python3
"""Hidden tests for mkics. Usage: python3 mkics.py <path to built binary>
Prints one JSON object {test name: true/false}. Set TEST_DEBUG=1 for reasons on stderr."""
import base64, concurrent.futures, csv, datetime, hashlib, http.client, http.server, io, json, os, re
import shutil, signal, socket, sqlite3, stat, struct, subprocess, sys, tarfile, tempfile, threading, time
import traceback, urllib.parse, zipfile, zlib

BIN = os.path.abspath(sys.argv[1]) if len(sys.argv) > 1 else sys.exit("usage: test <binary>")
ROOT = os.path.realpath(tempfile.mkdtemp(prefix="hidden-"))
LIMIT = 52.0          # whole-run limit in seconds
TESTS, PROCS, RESULTS = [], [], {}
# A test run started in the background may ignore these, and programs would inherit that.
signal.signal(signal.SIGINT, signal.default_int_handler)
signal.signal(signal.SIGTERM, signal.SIG_DFL)
signal.signal(signal.SIGHUP, signal.SIG_DFL)
SPAWN, STOP = threading.Lock(), []


def test(f):
    TESTS.append(f)
    return f


class R:
    def __init__(self, rc, out, err):
        self.rc, self.outb, self.errb = rc, out, err
        self.out, self.err = out.decode("utf-8", "replace"), err.decode("utf-8", "replace")

    def __repr__(self):
        return "rc=%r out=%r err=%r" % (self.rc, self.out[:600], self.err[:600])


def environ(d, extra=None):
    home = os.path.join(d, ".home")
    os.makedirs(home, exist_ok=True)
    e = {"HOME": home, "CFFIXED_USER_HOME": home, "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "TMPDIR": home, "LANG": "en_US.UTF-8"}
    e.update(extra or {})
    return {k: v for k, v in e.items() if v is not None}


def spawn(args, d, env=None, binary=None, **kw):
    kw.setdefault("stdin", subprocess.DEVNULL)
    kw.setdefault("stdout", subprocess.PIPE)
    kw.setdefault("stderr", subprocess.PIPE)
    with SPAWN:
        check(not STOP, "out of time")
        p = subprocess.Popen([binary or BIN] + [str(a) for a in args], cwd=kw.pop("cwd", d),
                             env=environ(d, env), start_new_session=True, **kw)
        PROCS.append(p)
    return p


def killpg(p):
    try:
        os.killpg(p.pid, signal.SIGKILL)
    except OSError:
        pass
    try:
        p.kill()
    except OSError:
        pass


def run(args, d, input=None, env=None, timeout=10, **kw):
    p = spawn(args, d, env, stdin=subprocess.PIPE if input is not None else subprocess.DEVNULL, **kw)
    if isinstance(input, str):
        input = input.encode()
    try:
        out, err = p.communicate(input, timeout=timeout)
    except subprocess.TimeoutExpired:
        raise AssertionError("timed out: %r" % (args,))
    finally:
        killpg(p)
    return R(p.returncode, out, err)


def write(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as f:
        f.write(data.encode() if isinstance(data, str) else data)
    return path


def read(path):
    with open(path, "rb") as f:
        return f.read()


def check(cond, info=""):
    if not cond:
        raise AssertionError(info)


def main():
    def one(f):
        d = os.path.join(ROOT, f.__name__)
        os.makedirs(d)
        try:
            f(d)
            RESULTS[f.__name__] = True
        except BaseException:
            RESULTS[f.__name__] = False
            if os.environ.get("TEST_DEBUG"):
                sys.stderr.write("--- %s\n%s\n" % (f.__name__, traceback.format_exc()))
    ts = []
    ok = os.path.isfile(BIN) and os.access(BIN, os.X_OK)
    if ok:
        q = list(TESTS)
        lock = threading.Lock()

        def worker():
            while True:
                with lock:
                    if not q or STOP:
                        return
                    f = q.pop(0)
                one(f)
        ts = [threading.Thread(target=worker, daemon=True) for _ in range(6)]
        end = time.time() + LIMIT
        [t.start() for t in ts]
        [t.join(max(0.0, end - time.time())) for t in ts]
    res = {f.__name__: bool(RESULTS.get(f.__name__, False)) for f in TESTS}
    with SPAWN:
        STOP.append(1)
    for p in PROCS:
        if p.poll() is None:
            killpg(p)
    [t.join(0.3) for t in ts]
    subprocess.call(["pkill", "-9", "-f", ROOT], stderr=subprocess.DEVNULL)  # strays the program left behind
    subprocess.call(["chmod", "-R", "u+rwX", ROOT], stderr=subprocess.DEVNULL)
    shutil.rmtree(ROOT, ignore_errors=True)
    print(json.dumps(res, indent=1))
    sys.stdout.flush()
    os._exit(0)

import zoneinfo

HEAD = "title,start,end,location,notes\n"


def make(d, text, tz="Europe/London", env=None, out="out.ics", args=None):
    write(d + "/in.csv", text)
    return run(args or ["--tz", tz, d + "/in.csv", d + "/" + out], d, env=env)


def rows(*rs):
    b = io.StringIO()
    csv.writer(b, lineterminator="\n").writerows(rs)
    return HEAD + b.getvalue()


def parse(raw):
    """A small strict reader for RFC 5545, written from the RFC. Returns the tree of components."""
    text = re.sub(rb"\r?\n[ \t]", b"", raw).decode("utf-8")
    stack = [{"name": None, "props": {}, "kids": []}]
    for ln in text.replace("\r\n", "\n").split("\n"):
        if not ln:
            continue
        m = re.match(r'([A-Za-z0-9-]+)((?:;[A-Za-z0-9-]+=(?:"[^"]*"|[^";:,]*)(?:,(?:"[^"]*"|[^";:,]*))*)*):(.*)$', ln, re.S)
        check(m, "not a content line: %r" % ln)
        name, val = m.group(1).upper(), m.group(3)
        params = {k.upper(): v.strip('"') for k, v in re.findall(r';([A-Za-z0-9-]+)=("[^"]*"|[^";:]*)', m.group(2))}
        if name == "BEGIN":
            stack.append({"name": val.upper(), "props": {}, "kids": []})
        elif name == "END":
            c = stack.pop()
            check(c["name"] == val.upper(), "END does not match")
            stack[-1]["kids"].append(c)
        else:
            stack[-1]["props"].setdefault(name, []).append((params, val))
    check(len(stack) == 1 and len(stack[0]["kids"]) == 1 and stack[0]["kids"][0]["name"] == "VCALENDAR", "structure")
    return stack[0]["kids"][0]


def untext(s):
    check(not re.search(r"(?<!\\)(?:\\\\)*[,;]", s), "unescaped , or ; in text: %r" % s)
    return re.sub(r"\\(.)", lambda m: {"n": "\n", "N": "\n"}.get(m.group(1), m.group(1)), s)


def when(p):
    params, v = p
    if params.get("VALUE") == "DATE":
        return datetime.datetime.strptime(v, "%Y%m%d").date()
    if v.endswith("Z"):
        return datetime.datetime.strptime(v, "%Y%m%dT%H%M%SZ").replace(tzinfo=datetime.timezone.utc)
    check("TZID" in params, "a time without time zone: %r" % v)
    return datetime.datetime.strptime(v, "%Y%m%dT%H%M%S").replace(tzinfo=zoneinfo.ZoneInfo(params["TZID"])).astimezone(datetime.timezone.utc)


def dur(s):
    m = re.match(r"\+?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$", s)
    w, dd, h, mi, se = (int(x or 0) for x in m.groups())
    return datetime.timedelta(weeks=w, days=dd, hours=h, minutes=mi, seconds=se)


class Ev:
    def __init__(self, c):
        p = c["props"]
        one = lambda k: p[k][0][1] if k in p else ""
        self.uid, self.title, self.loc, self.notes = one("UID"), untext(one("SUMMARY")), untext(one("LOCATION")), untext(one("DESCRIPTION"))
        self.start = when(p["DTSTART"][0])
        if "DTEND" in p:
            self.end = when(p["DTEND"][0])
        elif "DURATION" in p:
            self.end = self.start + dur(p["DURATION"][0][1])
        else:
            self.end = self.start + datetime.timedelta(days=1) if not isinstance(self.start, datetime.datetime) else self.start
        self.props = p


def events(d, text, **kw):
    r = make(d, text, **kw)
    check(r.rc == 0, r)
    return [Ev(c) for c in parse(read(d + "/out.ics"))["kids"] if c["name"] == "VEVENT"]


def utc(*a):
    return datetime.datetime(*a, tzinfo=datetime.timezone.utc)


@test
def simple_event(d):
    r = make(d, rows(["Club night", "2025-01-14 19:30", "2025-01-14 22:00", "Hall", "Bring cake"]))
    check(r.rc == 0 and r.out.strip() == "1 events", r)
    e, = [Ev(c) for c in parse(read(d + "/out.ics"))["kids"] if c["name"] == "VEVENT"]
    check((e.title, e.loc, e.notes, e.start, e.end) == ("Club night", "Hall", "Bring cake", utc(2025, 1, 14, 19, 30), utc(2025, 1, 14, 22, 0)), vars(e))


@test
def several_events_and_column_order(d):
    es = events(d, "notes,end,start,title,location\n,,2025-01-14 19:30,One,\nn,,2025-01-15 10:00,Two,L\n")
    check([(e.title, e.loc, e.notes) for e in es] == [("One", "", ""), ("Two", "L", "n")], [vars(e) for e in es])


@test
def missing_end_means_one_hour(d):
    e, = events(d, rows(["A", "2025-01-14 23:30", "", "", ""]))
    check(e.end == utc(2025, 1, 15, 0, 30), e.end)


@test
def one_day_event(d):
    e, = events(d, rows(["Fair", "2025-03-04", "", "", ""]))
    check(e.start == datetime.date(2025, 3, 4) and e.end == datetime.date(2025, 3, 5), vars(e))


@test
def bad_input_refused(d):
    for t in (HEAD + "A,tomorrow,,,\n", "title,start,location,notes\nA,2025-01-14 19:30,,\n"):
        r = make(d, t)
        check(r.rc == 1 and r.err.strip() and not os.path.exists(d + "/out.ics"), r)
    r = make(d, "", args=["--tz", "UTC", d + "/none.csv", d + "/out.ics"])
    check(r.rc == 1 and r.err.strip() and not os.path.exists(d + "/out.ics"), r)


@test
def required_properties_present(d):
    make(d, rows(["A", "2025-01-14 19:30", "", "", ""], ["B", "2025-01-14", "", "", ""]))
    c = parse(read(d + "/out.ics"))
    check(c["props"].get("VERSION") == [({}, "2.0")] and c["props"].get("PRODID"), c["props"])
    for k in c["kids"]:
        if k["name"] == "VEVENT":
            check(len(k["props"].get("UID", [])) == 1 and k["props"]["UID"][0][1], "UID")
            check(re.match(r"^\d{8}T\d{6}Z$", k["props"].get("DTSTAMP", [({}, "")])[0][1]), "DTSTAMP")


@test
def last_day_of_long_event_included(d):
    e, = events(d, rows(["Camp", "2025-08-30", "2025-09-01", "", ""]))
    check(e.start == datetime.date(2025, 8, 30) and e.end == datetime.date(2025, 9, 2), vars(e))


@test
def summer_and_winter_time(d):
    es = events(d, rows(["W", "2025-03-29 10:00", "2025-03-29 11:00", "", ""], ["S", "2025-03-31 10:00", "2025-03-31 11:00", "", ""],
                        ["Night", "2025-03-29 22:00", "2025-03-30 08:00", "", ""]))
    check([(e.start, e.end) for e in es] == [(utc(2025, 3, 29, 10), utc(2025, 3, 29, 11)), (utc(2025, 3, 31, 9), utc(2025, 3, 31, 10)),
                                             (utc(2025, 3, 29, 22), utc(2025, 3, 30, 7))], [(e.start, e.end) for e in es])


@test
def zone_of_computer_does_not_matter(d):
    t = rows(["A", "2025-07-01 09:00", "", "", ""], ["B", "2025-07-01", "", "", ""])
    for z in ("Asia/Tokyo", "America/Los_Angeles"):
        a, b = events(d, t, tz="America/New_York", env={"TZ": z})
        check(a.start == utc(2025, 7, 1, 13) and b.start == datetime.date(2025, 7, 1), (z, a.start, b.start))


@test
def time_zone_defined_if_named(d):
    make(d, rows(["A", "2025-07-01 09:00", "", "", ""]))
    c = parse(read(d + "/out.ics"))
    used = {p[0].get("TZID") for k in c["kids"] if k["name"] == "VEVENT" for ps in k["props"].values() for p in ps} - {None}
    have = {k["props"]["TZID"][0][1] for k in c["kids"] if k["name"] == "VTIMEZONE"}
    check(used <= have, (used, have))


@test
def special_characters_kept(d):
    title, notes, loc = 'Dinner; "Café", 5\\6: Zoë', "First line\nSecond, line; with \\n in it\n\nEnd", "Main St 5, London; UK"
    e, = events(d, rows([title, "2025-01-14 19:30", "", loc, notes]))
    check((e.title, e.loc, e.notes) == (title, loc, notes), vars(e))


@test
def windows_line_ends_and_marker(d):
    t = rows(["A, B", "2025-01-14 19:30", "", "", "x"], ["C", "2025-01-15 19:30", "", "Hall", ""])
    es = events(d, b"\xef\xbb\xbf" + t.replace("\n", "\r\n").encode())
    check([(e.title, e.loc, e.notes) for e in es] == [("A, B", "", "x"), ("C", "Hall", "")], [vars(e) for e in es])


@test
def notes_with_windows_line_breaks(d):
    e, = events(d, HEAD.replace("\n", "\r\n") + 'A,2025-01-14 19:30,,,"one\r\ntwo"\r\n')
    check(e.notes in ("one\ntwo", "one\r\ntwo"), repr(e.notes))


@test
def lines_end_with_crlf(d):
    make(d, rows(["A", "2025-01-14 19:30", "", "", "one\ntwo"]))
    raw = read(d + "/out.ics")
    check(raw.endswith(b"END:VCALENDAR\r\n") and b"\n" not in raw.replace(b"\r\n", b"") and b"\r" not in raw.replace(b"\r\n", b""), raw)


@test
def long_lines_folded(d):
    notes = "Zoë brings the 🎂 and naïve jokes, äöü ÄÖÜ 日本語 " * 12
    e, = events(d, rows(["T" * 200, "2025-01-14 19:30", "", "", notes.strip()]))
    check(e.title == "T" * 200 and e.notes == notes.strip(), vars(e))
    longest = max(len(x) for x in read(d + "/out.ics").split(b"\r\n"))
    check(longest <= 75, "line of %d bytes" % longest)


@test
def ids_differ_between_events(d):
    rs = [["Training", "2025-01-%02d 19:30" % i, "", "Hall", ""] for i in range(1, 20)] + [["Yoga", "2025-01-01 19:30", "", "Hall", ""], ["Training", "2025-01-01", "", "Hall", ""]]
    es = events(d, rows(*rs))
    check(len(es) == 21 and len({e.uid for e in es}) == 21, [e.uid for e in es])


@test
def same_ids_when_exported_again(d):
    a, b, c = ["A", "2025-01-14 19:30", "", "Hall", "x, y"], ["B", "2025-01-15", "", "", ""], ["C", "2025-01-16 10:00", "2025-01-16 12:00", "", ""]
    ids = lambda es: {e.title: e.uid for e in es}
    one = ids(events(d, rows(a, b, c)))
    time.sleep(1.1)
    two = ids(events(d, rows(["New", "2025-01-02", "", "", ""], c, a)))
    check(two["A"] == one["A"] and two["C"] == one["C"], (one, two))


@test
def impossible_dates_leave_old_file(d):
    write(d + "/out.ics", "OLD")
    for s, e in (("2025-02-30 10:00", ""), ("2025-06-31", ""), ("2025-01-14 25:00", ""), ("2025-01-14 10:00", "2025-01-14 09:00"), ("2025-01-14", "2025-01-13"),
                 ("2025-01-14 10:61", ""), ("", ""), ("2025-01-14 10:00", "whenever")):
        r = make(d, rows(["Fine", "2025-01-01", "", "", ""], ["Bad", s, e, "", ""]))
        check(r.rc == 1 and "3" in r.err, ((s, e), r))
        check(read(d + "/out.ics") == b"OLD", "old file changed")


@test
def unknown_time_zone_refused(d):
    r = make(d, rows(["A", "2025-01-01 10:00", "", "", ""]), tz="Europe/Atlantis")
    check(r.rc == 1 and r.err.strip() and not os.path.exists(d + "/out.ics"), r)


if __name__ == "__main__":
    main()
