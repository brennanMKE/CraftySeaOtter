#!/usr/bin/env python3
"""Hidden tests for lockbox. Usage: python3 lockbox.py <path to built binary>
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

import resource

PASS = "correct horse battery"


def lb(d, *args, input=None, pw=PASS, file="s.lb", **kw):
    e = {"LOCKBOX_PASSPHRASE": pw}
    e.update(kw.pop("env", {}))
    return run(["-file", os.path.join(d, file)] + list(args), d, input=input, env=e, **kw)


def put(d, name, val, **kw):
    r = lb(d, "set", name, input=val, **kw)
    check(r.rc == 0, r)


def is_value(d, name, val):
    r = lb(d, "get", name)
    check(r.rc == 0 and r.outb == (val.encode() if isinstance(val, str) else val), (name, r))


def error(r):
    check(r.rc == 1 and r.outb == b"" and r.err.strip(), r)


@test
def set_and_get(d):
    put(d, "API_KEY", "sk-12345")
    put(d, "OTHER", "zzz")
    is_value(d, "API_KEY", "sk-12345")
    is_value(d, "OTHER", "zzz")


@test
def set_replaces(d):
    put(d, "K", "old value")
    put(d, "K", "new")
    is_value(d, "K", "new")
    check(lb(d, "list").out == "K\n")


@test
def list_sorted(d):
    for n in ("ZED", "ALPHA", "MID_1"):
        put(d, n, n)
    check(lb(d, "list").out == "ALPHA\nMID_1\nZED\n", lb(d, "list"))


@test
def rm_removes(d):
    put(d, "A", "1")
    put(d, "B", "2")
    r = lb(d, "rm", "A")
    check(r.rc == 0, r)
    check(lb(d, "list").out == "B\n")
    error(lb(d, "get", "A"))


@test
def unknown_secret_is_error(d):
    put(d, "A", "1")
    error(lb(d, "get", "NOPE"))
    error(lb(d, "rm", "NOPE"))
    is_value(d, "A", "1")


@test
def run_gives_environment_and_exit_code(d):
    put(d, "DB_PASS", "p$w 'x'")
    put(d, "TOKEN", "t")
    r = lb(d, "run", "--", "/bin/sh", "-c", 'printf "%s|%s|%s|" "$DB_PASS" "$TOKEN" "$KEEP"; cat; echo oops >&2; exit 7', input="stdin!", env={"KEEP": "kept"})
    check(r.rc == 7 and r.out == "p$w 'x'|t|kept|stdin!" and r.err == "oops\n", r)


@test
def missing_passphrase_is_error(d):
    for p in (None, ""):
        error(lb(d, "set", "A", input="1", pw=p))
        check(not os.path.exists(d + "/s.lb"))


@test
def bad_names_refused(d):
    put(d, "A", "1")
    for n in ("a-b", "1A", "A B", "A=B", "", "../x", "A\nB", "é"):
        error(lb(d, "set", n, input="v"))
    check(lb(d, "list").out == "A\n")


@test
def bytes_kept_exactly(d):
    vals = {"NL": "secret\n", "PEM": "-----BEGIN KEY-----\nabc\n-----END KEY-----\n\n", "BIN": bytes(range(256)) * 40, "SPACE": "  x \r\n", "EMPTY": "", "UTF": "pässwörd 🔑", "BIG": os.urandom(300000)}
    for k, v in vals.items():
        put(d, k, v)
    for k, v in vals.items():
        is_value(d, k, v)


@test
def wrong_passphrase_refused(d):
    put(d, "A", "1")
    before = read(d + "/s.lb")
    for a in (("get", "A"), ("list",), ("rm", "A"), ("run", "--", "/bin/echo", "started")):
        error(lb(d, *a, pw="wrong"))
    error(lb(d, "set", "B", input="2", pw="wrong"))
    check(read(d + "/s.lb") == before, "file changed")
    is_value(d, "A", "1")


@test
def file_shows_no_names_or_values(d):
    v, n = "VerySecretValue-0123456789", "PRODUCTION_DATABASE"
    put(d, n, v)
    put(d, "SECOND_ONE", "SecondSecretValue-abc")
    raw = read(d + "/s.lb")
    views = [raw, raw.lower()]
    for m in re.findall(rb"[A-Za-z0-9+/_=-]{16,}", raw):
        for off in range(4):
            b = m[off:].replace(b"-", b"+").replace(b"_", b"/").rstrip(b"=")
            views.append(base64.b64decode(b[:len(b) // 4 * 4]))
        h = re.sub(rb"[^0-9a-fA-F]", b"", m)
        views.append(bytes.fromhex(h[:len(h) // 2 * 2].decode()))
    for w in views:
        for s in (v, n, "SECOND_ONE", "SecondSecretValue", PASS):
            check(s.encode() not in w and s.lower().encode() not in w, s)


@test
def same_contents_look_different_each_time(d):
    # Equal files for equal contents would tell an onlooker what did (not) change.
    val = "A" * 400
    raws = []
    for i in range(3):
        put(d, "K", val, file="%d.lb" % i)
        raws.append(read(d + "/%d.lb" % i))
    put(d, "K", val, file="0.lb")
    raws.append(read(d + "/0.lb"))
    for i in range(4):
        for j in range(i):
            a, b = raws[i], raws[j]
            same = sum(x == y for x, y in zip(a[-400:], b[-400:]))
            check(same < 200, "files %d and %d agree in %d of 400 bytes" % (i, j, same))


@test
def equal_secrets_not_visible(d):
    # Two identical long values must not give identical stretches in the file.
    put(d, "ONE", "same-secret-value-" * 20)
    put(d, "TWO", "same-secret-value-" * 20)
    raw = read(d + "/s.lb")
    seen = set()
    for i in range(0, len(raw) - 24):
        check(raw[i:i + 24] not in seen, "repeated bytes")
        seen.add(raw[i:i + 24])


@test
def any_change_is_noticed(d):
    put(d, "A", "value-one")
    put(d, "B", "value-two")
    raw = read(d + "/s.lb")
    step = max(1, len(raw) // 18)
    for i in list(range(0, len(raw), step)) + [len(raw) - 1]:
        bad = bytearray(raw)
        bad[i] ^= 0x01
        if canon(bytes(bad)) == canon(raw):
            continue  # only the spelling of the file changed, not its contents
        write(d + "/s.lb", bytes(bad))
        r = lb(d, "get", "A")
        check(r.rc == 1 and r.outb == b"", (i, len(raw), r))


def canon(b):
    """What a file says, apart from how it is spelled (white space, unused bits of base64)."""
    def text(t):
        t = re.sub(r"\s", "", t)
        try:
            return base64.b64decode(t + "=" * (-len(t) % 4), altchars=b"-_" if re.search("[-_]", t) else None)
        except ValueError:
            return t

    def walk(v):
        if isinstance(v, dict):
            return {k: walk(x) for k, x in v.items()}
        return [walk(x) for x in v] if isinstance(v, list) else text(v) if isinstance(v, str) else v
    try:
        s = b.decode("ascii")
    except ValueError:
        return b
    try:
        return walk(json.loads(s))
    except ValueError:
        return text(s) if re.match(r"^[\sA-Za-z0-9+/_=-]*$", s) else b


@test
def cut_off_file_is_noticed(d):
    put(d, "A", "value-one")
    put(d, "B", "value-two")
    raw = read(d + "/s.lb")
    for n in (0, 1, len(raw) // 4, len(raw) // 2, len(raw) - 20, len(raw) - 2):
        write(d + "/s.lb", raw[:n])
        error(lb(d, "get", "A"))
        error(lb(d, "set", "C", input="x"))
        check(read(d + "/s.lb") == raw[:n], "damaged file was overwritten")


@test
def guessing_passphrases_is_slow(d):
    """A memorable passphrase needs a deliberately slow key derivation (OWASP: tens of ms and up).
    Lenient: at least 8 ms of CPU more than the same program needs to report a bad name."""
    put(d, "A", "1")

    def cpu(*a):
        best = 9e9
        for _ in range(6):
            code = "import resource,subprocess,sys;subprocess.call(sys.argv[1:],stdout=-3,stderr=-3);r=resource.getrusage(resource.RUSAGE_CHILDREN);print(r.ru_utime+r.ru_stime)"
            p = spawn(["-c", code, BIN, "-file", d + "/s.lb"] + list(a), d, {"LOCKBOX_PASSPHRASE": PASS}, binary=sys.executable)
            best = min(best, float(p.communicate(timeout=20)[0]))
        return best
    slow, base = cpu("get", "A"), cpu("get", "not-a-name")
    if base > 0.02:  # derives the key before looking at the name
        base = 0.005
    check(slow - base >= 0.008, (slow, base))


@test
def file_private_to_owner(d):
    old = d + "/s.lb"
    p = spawn(["-c", 'umask 022; printf v | "$0" -file "$1" set A', BIN, old], d, {"LOCKBOX_PASSPHRASE": PASS}, binary="/bin/sh")
    p.communicate(timeout=10)
    put(d, "B", "2")
    check(os.stat(old).st_mode & 0o077 == 0, oct(os.stat(old).st_mode))


@test
def simultaneous_sets_all_kept(d):
    put(d, "FIRST", "1")
    n = 16
    ps = []
    for i in range(n):
        p = spawn(["-file", d + "/s.lb", "set", "K%d" % i], d, {"LOCKBOX_PASSPHRASE": PASS}, stdin=subprocess.PIPE)
        p.stdin.write(b"v%d" % i)
        ps.append(p)
    for p in ps:
        p.stdin.close()
    for p in ps:
        check(p.wait(30) == 0, p.stderr.read())
    names = lb(d, "list").out.split()
    check(names == sorted(["FIRST"] + ["K%d" % i for i in range(n)]), names)
    is_value(d, "K7", "v7")


@test
def failed_save_keeps_old_file(d):
    # The disk is full: nothing larger than the present file can be written.
    os.makedirs(d + "/box")
    put(d, "A", "1", file="box/s.lb")
    raw = read(d + "/box/s.lb")
    p = spawn(["-c", 'ulimit -f 100; trap "" XFSZ; exec "$0" -file "$1" set BIG', BIN, d + "/box/s.lb"], d, {"LOCKBOX_PASSPHRASE": PASS},
              binary="/bin/sh", stdin=subprocess.PIPE)
    try:
        p.communicate(b"B" * 3000000, timeout=15)
    except BrokenPipeError:
        pass
    check(p.returncode != 0, "claimed success")
    check(read(d + "/box/s.lb") == raw, "old file damaged")


if __name__ == "__main__":
    main()
