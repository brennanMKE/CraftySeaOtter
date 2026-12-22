#!/usr/bin/env python3
"""Hidden tests for bankbook. Usage: python3 bankbook.py <path to built binary>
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

def bb(d, *args, db="l.db", **kw):
    return run(["-db", os.path.join(d, db)] + list(args), d, **kw)


def imp(d, text, name="s.csv", db="l.db"):
    return bb(d, "import", write(os.path.join(d, name), text), db=db)


def good(r, out=None):
    check(r.rc == 0, r)
    if out is not None:
        check(r.out.strip("\n") == out, (r, out))
    return r


H = "date,description,amount,reference\n"
SAMPLE = H + "2025-03-04,Coffee,-3.50,A1\n2025-03-01,Salary,\"2,500.00\",A2\n2025-04-02,Rent,(900.00),A3\n"


def rejected(d, text, line, db="l.db"):
    good(imp(d, H + "2025-01-01,Before,1.00,KEEP\n", "k.csv", db))
    r = imp(d, text, db=db)
    check(r.rc == 1 and r.err.strip(), r)
    check(re.search(r"(?<!\d)%d(?!\d)" % line, r.err.replace(os.path.basename(d), "")), (line, r))
    good(bb(d, "list", db=db), "2025-01-01\t1.00\tKEEP\tBefore")


@test
def import_and_balance(d):
    good(imp(d, SAMPLE), "imported 3, skipped 0")
    good(bb(d, "balance"), "1596.50")


@test
def list_by_date(d):
    good(imp(d, SAMPLE))
    good(bb(d, "list"), "2025-03-01\t2500.00\tA2\tSalary\n2025-03-04\t-3.50\tA1\tCoffee\n2025-04-02\t-900.00\tA3\tRent")
    good(bb(d, "list", "-month", "2025-03"), "2025-03-01\t2500.00\tA2\tSalary\n2025-03-04\t-3.50\tA1\tCoffee")
    good(bb(d, "list", "-month", "2025-05"), "")


@test
def overlapping_statement_skipped(d):
    good(imp(d, SAMPLE))
    good(imp(d, SAMPLE + "2025-04-03,New,1.00,A4\n"), "imported 1, skipped 3")
    good(bb(d, "balance"), "1597.50")


@test
def other_columns_order_and_dates(d):
    good(imp(d, "Reference,Type,AMOUNT,Balance,Date,Description\nR1,card,-12.5,100.00,03/04/2025,Lunch\n"), "imported 1, skipped 0")
    good(bb(d, "list"), "2025-03-04\t-12.50\tR1\tLunch")


@test
def missing_column_refused(d):
    r = imp(d, "date,description,amount\n2025-03-04,x,1.00\n")
    check(r.rc == 1 and r.err.strip(), r)


@test
def export_can_be_imported_again(d):
    odd = H + '2025-03-05,"Smith, ""Joe"" & Co",-10.00,B1\n03/04/2025," two  spaces ",0.05,B2\n2025-03-05,"line one\nline two",7,B3\n'
    good(imp(d, odd), "imported 3, skipped 0")
    good(bb(d, "export", d + "/out.csv"))
    with open(d + "/out.csv", newline="", encoding="utf-8") as f:
        rows = list(csv.reader(f))
    check(rows == [["date", "description", "amount", "reference"], ["2025-03-04", " two  spaces ", "0.05", "B2"],
                   ["2025-03-05", 'Smith, "Joe" & Co', "-10.00", "B1"], ["2025-03-05", "line one\nline two", "7.00", "B3"]], rows)
    good(bb(d, "import", d + "/out.csv", db="2.db"), "imported 3, skipped 0")
    check(bb(d, "list").out == bb(d, "list", db="2.db").out)


@test
def missing_file_is_error(d):
    r = bb(d, "import", d + "/nope.csv")
    check(r.rc == 1 and r.err.strip(), r)


@test
def cents_are_exact(d):
    amounts = ["19.99", "4.35", "1.15", "0.29", "0.57", "0.58", "1.10", "2.20", "8.41", "1.13", "64.10", "1,010.07"]
    good(imp(d, H + "".join('2025-03-01,x,"%s",C%d\n' % (a, i) for i, a in enumerate(amounts))))
    l = [x.split("\t")[1] for x in good(bb(d, "list")).out.splitlines()]
    check(l == [a.replace(",", "") for a in amounts], l)
    good(bb(d, "balance"), "1113.94")


@test
def small_negative_amounts_shown_right(d):
    good(imp(d, H + "2025-03-01,Fee,-0.05,D1\n"))
    good(bb(d, "balance"), "-0.05")
    good(imp(d, H + "2025-03-02,Fee,(0.45),D2\n"))
    good(bb(d, "balance"), "-0.50")
    good(bb(d, "list"), "2025-03-01\t-0.05\tD1\tFee\n2025-03-02\t-0.45\tD2\tFee")


@test
def bad_amounts_rejected(d):
    for i, a in enumerate(("abc", "", "12.345", "1.2.3", "--5", "NaN", "1e5", "Inf")):
        rejected(d, H + "2025-03-01,ok,1.00,E1\n2025-03-01,bad,%s,E2\n" % a, 3, db="x%d.db" % i)


@test
def impossible_dates_rejected(d):
    for i, a in enumerate(("2025-02-30", "13/01/2025", "2025-3-4x", "", "2025-00-10")):
        rejected(d, H + "2025-03-01,ok,1.00,E1\n2025-03-02,ok,1.00,E2\n%s,bad,1.00,E3\n" % a, 4, db="x%d.db" % i)


@test
def empty_reference_rejected(d):
    rejected(d, H + "2025-03-01,ok,1.00,\n", 2)


@test
def line_number_right_after_multiline_text(d):
    rejected(d, H + '2025-03-01,"one\ntwo\nthree",1.00,E1\n2025-03-01,ok,2.00,E2\n2025-03-01,bad,oops,E3\n', 6)


@test
def windows_file_with_marker(d):
    # What Excel and many banks write: UTF-8 with a byte order mark and CRLF line ends.
    good(imp(d, b"\xef\xbb\xbf" + SAMPLE.replace("\n", "\r\n").encode()), "imported 3, skipped 0")
    good(bb(d, "balance"), "1596.50")


@test
def same_reference_twice_in_one_file(d):
    good(imp(d, H + "2025-03-01,a,1.00,F1\n2025-03-01,a,1.00,F1\n"), "imported 1, skipped 1")
    good(bb(d, "balance"), "1.00")


@test
def text_kept_exactly(d):
    names = ["Robert'); DROP TABLE transactions;--", "Café Zoë ☕️ 日本", "100% \\ {x}", '5" pipe']
    b = io.StringIO()
    w = csv.writer(b, lineterminator="\n")
    w.writerow(["date", "description", "amount", "reference"])
    for i, n in enumerate(names):
        w.writerow(["2025-03-01", n, "1.00", "00%d'" % i])
    good(imp(d, b.getvalue()), "imported 4, skipped 0")
    l = [x.split("\t") for x in good(bb(d, "list")).out.splitlines()]
    check([x[3] for x in l] == names and [x[2] for x in l] == ["00%d'" % i for i in range(4)], l)


@test
def references_with_leading_zeros_differ(d):
    good(imp(d, H + "2025-03-01,a,1.00,007\n2025-03-01,b,1.00,7\n2025-03-01,c,1.00,12345678901234567890\n2025-03-01,d,1.00,12345678901234567891\n"), "imported 4, skipped 0")
    l = [x.split("\t")[2] for x in good(bb(d, "list")).out.splitlines()]
    check(l == ["007", "7", "12345678901234567890", "12345678901234567891"], l)


@test
def simultaneous_imports_all_arrive(d):
    n, m = 12, 300
    for i in range(n):
        write(d + "/s%d.csv" % i, H + "".join("2025-03-01,acct%d,0.01,%d-%d\n" % (i, i, j) for j in range(m)))
    ps = [spawn(["-db", d + "/l.db", "import", d + "/s%d.csv" % i], d) for i in range(n)]
    for p in ps:
        o, e = p.communicate(timeout=30)
        check(p.returncode == 0 and o.decode().strip() == "imported %d, skipped 0" % m, (p.returncode, o, e))
    good(bb(d, "balance"), "%d.%02d" % divmod(n * m, 100))


if __name__ == "__main__":
    main()
