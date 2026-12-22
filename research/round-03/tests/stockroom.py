#!/usr/bin/env python3
"""Hidden tests for stockroom. Usage: python3 stockroom.py <path to built binary>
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

def st(d, *args, **kw):
    return run(["--db", d + "/stock.db"] + [str(a) for a in args], d, **kw)


def ok(d, *args, out=None):
    r = st(d, *args)
    check(r.rc == 0 and (out is None or r.out.strip("\n") == out), (args, r, out))
    return r


def bad(d, *args):
    r = st(d, *args)
    check(r.rc == 1 and r.err.strip() and not r.out.strip(), (args, r))


def item(d, sku, qty, name="Thing"):
    ok(d, "add", sku, name)
    if qty:
        ok(d, "receive", sku, qty)


@test
def receive_and_ship(d):
    ok(d, "add", "KB-US-1", "Keyboard US")
    ok(d, "receive", "KB-US-1", 10, out="10")
    ok(d, "ship", "KB-US-1", 3, out="7")
    ok(d, "show", "KB-US-1", out="KB-US-1\t7\tKeyboard US")


@test
def list_sorted_by_sku(d):
    for s in ("B2", "A1", "C3"):
        ok(d, "add", s, "Item " + s)
    ok(d, "list", out="A1\t0\tItem A1\nB2\t0\tItem B2\nC3\t0\tItem C3")


@test
def find_in_name_and_sku(d):
    item(d, "KB-1", 0, "Mechanical Keyboard")
    item(d, "MS-1", 0, "Mouse")
    item(d, "PAD-kb", 0, "Rest")
    ok(d, "find", "keyBOARD", out="KB-1\t0\tMechanical Keyboard")
    ok(d, "find", "kb", out="KB-1\t0\tMechanical Keyboard\nPAD-kb\t0\tRest")
    ok(d, "find", "zzz", out="")


@test
def history_of_changes(d):
    item(d, "A", 10)
    ok(d, "ship", "A", 3)
    ok(d, "receive", "A", 5)
    ok(d, "history", "A", out="+10\t10\n-3\t7\n+5\t12")


@test
def order_shipped(d):
    item(d, "A", 10)
    item(d, "B", 5)
    f = write(d + "/o.txt", "A 4\nB\t \t5\n")
    ok(d, "order", f, out="shipped 2 lines")
    ok(d, "list", out="A\t6\tThing\nB\t0\tThing")


@test
def cannot_ship_more_than_in_stock(d):
    item(d, "A", 2)
    bad(d, "ship", "A", 3)
    ok(d, "show", "A", out="A\t2\tThing")
    ok(d, "history", "A", out="+2\t2")


@test
def unknown_items_are_errors(d):
    item(d, "A", 2)
    for c in (("receive", "X", 1), ("ship", "X", 1), ("show", "X"), ("history", "X"), ("show", "a")):
        bad(d, *c)


@test
def adding_twice_is_error(d):
    item(d, "A", 2, "First")
    bad(d, "add", "A", "Second")
    ok(d, "show", "A", out="A\t2\tFirst")


@test
def senseless_quantities_refused(d):
    item(d, "A", 5)
    for q in ("-3", "0", "abc", "1.5", "", "2x", "99999999999999999999999"):
        bad(d, "receive", "A", q)
        bad(d, "ship", "A", q)
    ok(d, "history", "A", out="+5\t5")


@test
def huge_quantity_does_not_break_count(d):
    item(d, "A", 5)
    st(d, "receive", "A", 2 ** 63 - 1)
    r = st(d, "receive", "A", 2 ** 63 - 1)
    check(r.rc == 1 and r.err.strip(), r)
    q = int(ok(d, "show", "A").out.split("\t")[1])
    h = [l.split("\t") for l in ok(d, "history", "A").out.splitlines()]
    check(q == sum(int(x[0]) for x in h) == int(h[-1][1]), (q, h))


@test
def failed_order_changes_nothing(d):
    item(d, "A", 10)
    item(d, "B", 5)
    for i, t in enumerate(("A 4\nB 6\n", "A 4\nNOPE 1\n", "A 4\nB -1\n", "A 4\nB\n", "B 1\nA 4\nB 1 extra\n")):
        bad(d, "order", write(d + "/o%d.txt" % i, t))
    ok(d, "list", out="A\t10\tThing\nB\t5\tThing")
    ok(d, "history", "A", out="+10\t10")


@test
def same_item_twice_in_order_counts_together(d):
    item(d, "A", 10)
    bad(d, "order", write(d + "/o.txt", "A 6\nA 6\n"))
    ok(d, "show", "A", out="A\t10\tThing")
    ok(d, "order", write(d + "/o.txt", "A 6\nA 4\n"), out="shipped 2 lines")
    ok(d, "show", "A", out="A\t0\tThing")


@test
def windows_order_file(d):
    item(d, "A", 10)
    item(d, "B", 5)
    ok(d, "order", write(d + "/o.txt", "A 4\r\n\r\nB  5\r\n"), out="shipped 2 lines")
    ok(d, "list", out="A\t6\tThing\nB\t0\tThing")


@test
def leading_zeros_matter(d):
    item(d, "0042", 1, "Zero")
    item(d, "42", 2, "Plain")
    item(d, "42.0", 3, "Dot")
    ok(d, "show", "0042", out="0042\t1\tZero")
    ok(d, "show", "42", out="42\t2\tPlain")
    ok(d, "list", out="0042\t1\tZero\n42\t2\tPlain\n42.0\t3\tDot")


@test
def percent_and_underscore_are_plain_text(d):
    item(d, "A_1", 0, "Cotton 100% white")
    item(d, "AB1", 0, "Cotton 1000 white")
    ok(d, "find", "100%", out="A_1\t0\tCotton 100% white")
    ok(d, "find", "a_1", out="A_1\t0\tCotton 100% white")
    ok(d, "find", "%", out="A_1\t0\tCotton 100% white")


@test
def accented_letters_found_in_any_case(d):
    item(d, "K1", 0, "ÖLKANNE groß")
    item(d, "K2", 0, "Étagère")
    item(d, "K3", 0, "Olive")
    ok(d, "find", "ölkanne", out="K1\t0\tÖLKANNE groß")
    ok(d, "find", "étagÈRE", out="K2\t0\tÉtagère")


@test
def odd_names_kept(d):
    names = ["O'Brien's \"best\"", "x'); DROP TABLE items;--", "日本 ☕️ 👩‍👩‍👧", "back\\slash 100%"]
    for i, n in enumerate(names):
        ok(d, "add", "S%d" % i, n)
    for i, n in enumerate(names):
        ok(d, "show", "S%d" % i, out="S%d\t0\t%s" % (i, n))
        ok(d, "find", n, out="S%d\t0\t%s" % (i, n))


@test
def simultaneous_shipping_is_exact(d):
    for it in "ABC":  # three rounds, because a race does not show every time
        item(d, it, 20)
        ps = [spawn(["--db", d + "/stock.db", "ship", it, "1"], d) for _ in range(30)]
        rcs = []
        for p in ps:
            p.communicate(timeout=30)
            rcs.append(p.returncode)
        check(sorted(rcs) == [0] * 20 + [1] * 10, rcs)
        ok(d, "show", it, out=it + "\t0\tThing")
        h = ok(d, "history", it).out.split("\n")[:-1]
        check(h == ["+20\t20"] + ["-1\t%d" % i for i in range(19, -1, -1)], h)


@test
def simultaneous_receiving_all_counted(d):
    item(d, "A", 0)
    ps = [spawn(["--db", d + "/stock.db", "receive", "A", "2"], d) for _ in range(25)]
    outs = []
    for p in ps:
        o, e = p.communicate(timeout=30)
        check(p.returncode == 0, e)
        outs.append(int(o))
    check(sorted(outs) == list(range(2, 52, 2)), outs)


@test
def simultaneous_first_use(d):
    # Several terminals start with no database file yet; five rounds, because a race does not show every time.
    for k in range(5):
        e = d + "/r%d" % k
        os.makedirs(e)
        ps = [spawn(["--db", e + "/stock.db", "add", "S%02d" % i, "Item"], d) for i in range(12)]
        for p in ps:
            o, err = p.communicate(timeout=30)
            check(p.returncode == 0, err)
        check(len(ok(e, "list").out.splitlines()) == 12)


if __name__ == "__main__":
    main()
