#!/usr/bin/env python3
"""Hidden tests for nextrun. Usage: python3 nextrun.py <path to built binary>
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


# name: zone, from, n, schedule, expected. Expected values come from reference/independent-checks/nextrun_oracle.py.
CASES = {'daily_runs': ('Europe/Berlin',
                '2025-06-10T12:00:00Z',
                3,
                'daily at 09:15',
                ['2025-06-11T09:15:00+02:00', '2025-06-12T09:15:00+02:00', '2025-06-13T09:15:00+02:00']),
 'weekdays_skip_weekend': ('Asia/Tokyo',
                           '2025-05-16T00:00:00Z',
                           3,
                           'weekdays at 08:00',
                           ['2025-05-19T08:00:00+09:00', '2025-05-20T08:00:00+09:00', '2025-05-21T08:00:00+09:00']),
 'named_days': ('America/Chicago',
                '2025-07-01T00:00:00Z',
                4,
                'mon,thu at 17:45',
                ['2025-07-03T17:45:00-05:00', '2025-07-07T17:45:00-05:00', '2025-07-10T17:45:00-05:00', '2025-07-14T17:45:00-05:00']),
 'monthly_on_day': ('UTC',
                    '2025-11-20T00:00:00Z',
                    3,
                    'monthly on 15 at 06:00',
                    ['2025-12-15T06:00:00+00:00', '2026-01-15T06:00:00+00:00', '2026-02-15T06:00:00+00:00']),
 'monthly_nth_weekday': ('Europe/London',
                         '2025-01-01T00:00:00Z',
                         3,
                         'monthly on second tue at 10:00',
                         ['2025-01-14T10:00:00+00:00', '2025-02-11T10:00:00+00:00', '2025-03-11T10:00:00+00:00']),
 'monthly_last_weekday': ('UTC',
                          '2025-01-01T00:00:00Z',
                          6,
                          'monthly on last fri at 16:00',
                          ['2025-01-31T16:00:00+00:00',
                           '2025-02-28T16:00:00+00:00',
                           '2025-03-28T16:00:00+00:00',
                           '2025-04-25T16:00:00+00:00',
                           '2025-05-30T16:00:00+00:00',
                           '2025-06-27T16:00:00+00:00']),
 'from_with_other_offset': ('Asia/Kolkata',
                            '2025-04-30T23:00:00-07:00',
                            2,
                            'daily at 11:00',
                            ['2025-05-02T11:00:00+05:30', '2025-05-03T11:00:00+05:30']),
 'capitals_accepted': ('UTC', '2025-01-01T00:00:00Z', 2, 'Monthly on LAST Fri at 16:00', ['2025-01-31T16:00:00+00:00', '2025-02-28T16:00:00+00:00']),
 'monthly_31_uses_last_day': ('UTC',
                              '2024-01-01T00:00:00Z',
                              6,
                              'monthly on 31 at 23:30',
                              ['2024-01-31T23:30:00+00:00',
                               '2024-02-29T23:30:00+00:00',
                               '2024-03-31T23:30:00+00:00',
                               '2024-04-30T23:30:00+00:00',
                               '2024-05-31T23:30:00+00:00',
                               '2024-06-30T23:30:00+00:00']),
 'monthly_30_across_february': ('Europe/Paris',
                                '2025-01-30T12:00:00+01:00',
                                3,
                                'monthly on 30 at 12:00',
                                ['2025-02-28T12:00:00+01:00', '2025-03-30T12:00:00+02:00', '2025-04-30T12:00:00+02:00']),
 'same_wall_time_over_spring_change': ('America/New_York',
                                       '2025-03-07T15:00:00Z',
                                       4,
                                       'daily at 09:00',
                                       ['2025-03-08T09:00:00-05:00',
                                        '2025-03-09T09:00:00-04:00',
                                        '2025-03-10T09:00:00-04:00',
                                        '2025-03-11T09:00:00-04:00']),
 'same_wall_time_over_autumn_change': ('Europe/London',
                                       '2025-10-24T09:00:00Z',
                                       4,
                                       'daily at 09:00',
                                       ['2025-10-25T09:00:00+01:00',
                                        '2025-10-26T09:00:00+00:00',
                                        '2025-10-27T09:00:00+00:00',
                                        '2025-10-28T09:00:00+00:00']),
 'skipped_time_runs_after_skip': ('America/New_York',
                                  '2025-03-08T00:00:00Z',
                                  3,
                                  'daily at 02:30',
                                  ['2025-03-08T02:30:00-05:00', '2025-03-09T03:00:00-04:00', '2025-03-10T02:30:00-04:00']),
 'skipped_time_in_europe': ('Europe/Berlin',
                            '2025-03-29T00:00:00Z',
                            3,
                            'daily at 02:15',
                            ['2025-03-29T02:15:00+01:00', '2025-03-30T03:00:00+02:00', '2025-03-31T02:15:00+02:00']),
 'skipped_midnight': ('Africa/Cairo',
                      '2024-04-24T12:00:00Z',
                      3,
                      'daily at 00:00',
                      ['2024-04-25T00:00:00+02:00', '2024-04-26T01:00:00+03:00', '2024-04-27T00:00:00+03:00']),
 'half_hour_skip': ('Australia/Lord_Howe',
                    '2025-10-03T20:00:00Z',
                    3,
                    'daily at 02:10',
                    ['2025-10-05T02:30:00+11:00', '2025-10-06T02:10:00+11:00', '2025-10-07T02:10:00+11:00']),
 'repeated_time_runs_first_only': ('America/New_York',
                                   '2025-11-01T12:00:00Z',
                                   3,
                                   'daily at 01:30',
                                   ['2025-11-02T01:30:00-04:00', '2025-11-03T01:30:00-05:00', '2025-11-04T01:30:00-05:00']),
 'starting_inside_repeated_hour': ('America/New_York',
                                   '2025-11-02T06:10:00Z',
                                   2,
                                   'daily at 01:30',
                                   ['2025-11-03T01:30:00-05:00', '2025-11-04T01:30:00-05:00']),
 'starting_just_after_skip': ('America/New_York',
                              '2025-03-09T07:00:00Z',
                              2,
                              'daily at 02:30',
                              ['2025-03-10T02:30:00-04:00', '2025-03-11T02:30:00-04:00']),
 'repeated_time_in_europe': ('Europe/Berlin',
                             '2025-10-25T12:00:00Z',
                             2,
                             'daily at 02:30',
                             ['2025-10-26T02:30:00+02:00', '2025-10-27T02:30:00+01:00']),
 'local_day_differs_from_utc_day': ('Pacific/Auckland',
                                    '2025-06-01T13:00:00Z',
                                    3,
                                    'mon at 07:00',
                                    ['2025-06-02T07:00:00+12:00', '2025-06-09T07:00:00+12:00', '2025-06-16T07:00:00+12:00']),
 'local_month_differs_from_utc_month': ('Pacific/Kiritimati',
                                        '2025-02-28T09:00:00Z',
                                        2,
                                        'monthly on 1 at 00:30',
                                        ['2025-03-01T00:30:00+14:00', '2025-04-01T00:30:00+14:00'])}



def nr(d, *args):
    return run(args, d)


def same(line, want):
    return line == want or line == want.replace("+00:00", "Z")


def case(name, a):
    def f(d):
        zone, frm, n, rule, want = a
        r = nr(d, "-tz", zone, "-from", frm, "-n", n, rule)
        got = r.out.split("\n")
        check(r.rc == 0 and got[-1] == "" and len(got) == n + 1 and all(same(g, w) for g, w in zip(got, want)), (r, want))
    f.__name__ = name
    test(f)


for _n, _a in CASES.items():
    case(_n, _a)


@test
def defaults_start_now(d):
    r = nr(d, "-tz", "UTC", "daily at 12:00")
    l = r.out.split()
    now = datetime.datetime.utcnow().strftime("%Y-%m-%dT%H:%M")
    check(r.rc == 0 and len(l) == 5 and l == sorted(l) and l[0] > now and all("T12:00:00" in x for x in l), r)


@test
def run_exactly_at_start_not_listed(d):
    r = nr(d, "-tz", "UTC", "-from", "2025-05-01T06:00:00Z", "-n", 1, "daily at 06:00")
    check(r.rc == 0 and same(r.out.strip(), "2025-05-02T06:00:00+00:00"), r)


@test
def mistakes_reported(d):
    ok = ["-tz", "UTC", "-from", "2025-05-01T06:00:00Z", "-n", "1"]
    for a in (["-tz", "Mars/Base", "daily at 06:00"], ok + ["sometimes"], ok + ["daily at 25:00"], ok + ["daily at 12:60"],
              ok + ["monthly on 32 at 10:00"], ok + ["monthly on 0 at 10:00"], ok + ["mon,xyz at 10:00"], ok + ["monthly on fifth mon at 10:00"],
              ["daily at 06:00"], ["-tz", "UTC", "-n", "0", "daily at 06:00"], ["-tz", "UTC", "-from", "yesterday", "daily at 06:00"], ok):
        r = nr(d, *a)
        check(r.rc == 2 and r.out == "" and r.err.strip(), (a, r))


if __name__ == "__main__":
    main()
