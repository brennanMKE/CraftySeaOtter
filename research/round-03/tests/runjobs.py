#!/usr/bin/env python3
"""Hidden tests for runjobs. Usage: python3 runjobs.py <path to built binary>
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

def sh(name, script, **kw):
    return dict(name=name, command=["/bin/sh", "-c", script], **kw)


def rj(d, jobs, *args, timeout=15, **kw):
    p = write(d + "/jobs.json", jobs if isinstance(jobs, str) else json.dumps(jobs))
    return run(list(args) + ["-logs", d + "/logs", p], d, timeout=timeout, **kw)


def log(d, name):
    return read(d + "/logs/%s.log" % name).decode()


def result(r, rc, *want):
    check(r.rc == rc and r.out.splitlines() == list(want), (r, want))


def grows(path, secs=1.2):
    """Is something still appending to this file?"""
    time.sleep(0.3)
    a = os.path.getsize(path)
    time.sleep(secs)
    return os.path.getsize(path) != a


TICK = "while :; do echo x >> %s; sleep 0.1; done"


@test
def results_and_logs(d):
    r = rj(d, [sh("a", "echo hello; echo problem >&2"), sh("b", "exit 3"), sh("c", "true")])
    result(r, 1, "a: ok", "b: failed (exit 3)", "c: ok")
    check(sorted(log(d, "a").split()) == ["hello", "problem"], log(d, "a"))


@test
def all_ok_exits_zero(d):
    result(rj(d, [sh("one", "echo 1"), sh("two", "echo 2")]), 0, "one: ok", "two: ok")


@test
def order_of_file_kept(d):
    result(rj(d, [sh("slow", "sleep 0.6"), sh("mid", "sleep 0.3"), sh("fast", "true")]), 0, "slow: ok", "mid: ok", "fast: ok")


@test
def after_waits(d):
    r = rj(d, [sh("last", "cat f1 f2", after=["first", "second"]), sh("first", "sleep 0.5; echo 1 > f1"), sh("second", "sleep 0.3; echo 2 > f2")])
    result(r, 0, "last: ok", "first: ok", "second: ok")
    check(log(d, "last") == "1\n2\n")


@test
def skipped_after_failure(d):
    r = rj(d, [sh("a", "exit 1"), sh("b", "touch ran-b", after=["a"]), sh("c", "touch ran-c", after=["b"]), sh("d", "true")])
    result(r, 1, "a: failed (exit 1)", "b: skipped", "c: skipped", "d: ok")
    check(not os.path.exists(d + "/ran-b") and not os.path.exists(d + "/ran-c"))


@test
def folder_and_environment(d):
    os.makedirs(d + "/conf/work")
    write(d + "/conf/jobs.json", json.dumps([sh("a", 'pwd; echo "$EXTRA|$BASE"', dir="work", env={"EXTRA": "x y"}), sh("b", 'pwd; echo "$EXTRA|$BASE"')]))
    r = run(["-logs", d + "/logs", "conf/jobs.json"], d, env={"BASE": "base"})
    result(r, 0, "a: ok", "b: ok")
    check(log(d, "a") == d + "/conf/work\nx y|base\n" and log(d, "b") == d + "/conf\n|base\n", (log(d, "a"), log(d, "b")))


@test
def script_relative_to_job_folder(d):
    p = write(d + "/conf/scripts/up.sh", "#!/bin/sh\necho up\n")
    os.chmod(p, 0o755)
    write(d + "/conf/jobs.json", json.dumps([{"name": "a", "command": ["./up.sh"], "dir": "scripts"}]))
    r = run(["-logs", d + "/logs", d + "/conf/jobs.json"], d)
    result(r, 0, "a: ok")


@test
def timeout_stops_job(d):
    t = time.time()
    r = rj(d, [sh("a", "exec sleep 30", timeout="500ms"), sh("b", "true", timeout="20s")])
    result(r, 1, "a: timed out", "b: ok")
    check(time.time() - t < 8)


@test
def arguments_passed_untouched(d):
    a = ["two words", "$HOME", "*", "a;b", "", "it's \"q\"", "`id`"]
    r = rj(d, [{"name": "a", "command": ["printf", "[%s]\n"] + a}])
    result(r, 0, "a: ok")
    check(log(d, "a") == "".join("[%s]\n" % x for x in a), log(d, "a"))


@test
def missing_program(d):
    r = rj(d, [{"name": "a", "command": ["no-such-program-xyz"]}, sh("b", "true"), {"name": "c", "command": ["/bin/echo", "x"], "dir": "no-such-dir"}, sh("d", "true", after=["a"])])
    result(r, 1, "a: failed (could not start)", "b: ok", "c: failed (could not start)", "d: skipped")


@test
def killed_by_signal(d):
    result(rj(d, [sh("a", "kill -9 $$"), sh("b", "true")]), 1, "a: failed (killed)", "b: ok")


@test
def never_more_than_j_at_once(d):
    # Each job notes when it starts and ends; replay the notes.
    jobs = [sh("j%d" % i, "echo + >> ev; sleep 0.25; echo - >> ev") for i in range(9)]
    result(rj(d, jobs, "-j", "3"), 0, *["j%d: ok" % i for i in range(9)])
    n = top = 0
    for x in read(d + "/ev").decode().split():
        n += 1 if x == "+" else -1
        top = max(top, n)
    check(top == 3, "at once: %d" % top)


@test
def waiting_jobs_take_no_slot(d):
    jobs = [sh("w%d" % i, "true", after=["z"]) for i in range(4)] + [sh("y", "true"), sh("z", "true", after=["y"])]
    result(rj(d, jobs, "-j", "1", timeout=8), 0, "w0: ok", "w1: ok", "w2: ok", "w3: ok", "y: ok", "z: ok")


@test
def timeout_stops_children_too(d):
    f = d + "/ticks"
    r = rj_keep(d, [sh("a", "(%s) & wait" % (TICK % f), timeout="700ms")])
    check(r == (1, "a: timed out\n"), r)
    check(os.path.exists(f) and not grows(f), "a child of the job is still running")


@test
def stubborn_job_stopped_at_timeout(d):
    f = d + "/ticks"
    r = rj_keep(d, [sh("a", "trap '' TERM INT HUP; " + TICK % f, timeout="700ms")])
    check(r == (1, "a: timed out\n"), r)
    check(not grows(f), "the job is still running")


def rj_keep(d, jobs, timeout=20):
    """Like rj, but does not clean up processes that runjobs left behind."""
    p = spawn(["-logs", d + "/logs", write(d + "/jobs.json", json.dumps(jobs))], d)
    out, _ = p.communicate(timeout=timeout)
    return p.returncode, out.decode()


@test
def background_helper_does_not_hold_up(d):
    t = time.time()
    r = rj(d, [sh("a", "sleep 25 & echo started"), sh("b", "true", after=["a"])], timeout=12)
    result(r, 0, "a: ok", "b: ok")
    check(time.time() - t < 8 and log(d, "a") == "started\n")


@test
def interrupt_stops_everything(d):
    for sig in (signal.SIGTERM, signal.SIGINT):
        f = d + "/ticks%d" % sig
        jobs = [sh("a", "(%s) & wait" % (TICK % f)), sh("b", "touch started-b", after=["a"]), sh("c", "exec sleep 30")]
        p = spawn(["-logs", d + "/logs", write(d + "/jobs.json", json.dumps(jobs))], d)
        end = time.time() + 5
        while not os.path.exists(f) and time.time() < end:
            time.sleep(0.05)
        p.send_signal(sig)
        p.communicate(timeout=9)
        check(p.returncode != 0, p.returncode)
        check(not grows(f), "a job is still running")
        check(not os.path.exists(d + "/started-b"))


@test
def mistakes_run_nothing(d):
    ran = sh("x", "touch ran")
    bad = ["{not json", [ran, sh("x", "true")], [ran, sh("../up", "true")], [ran, sh("", "true")], [ran, {"name": "b", "command": []}], [ran, {"name": "b"}],
           [ran, sh("b", "true", timeout="soon")], [ran, sh("b", "true", after=["nobody"])],
           [ran, sh("b", "true", after=["c"]), sh("c", "true", after=["b"])], [ran, sh("b", "true", after=["b"])]]
    for j in bad:
        r = rj(d, j, timeout=6)
        check(r.rc == 2 and r.err.strip() and r.out == "", (j, r))
        check(not os.path.exists(d + "/ran"), j)
    r = run([d + "/missing.json"], d)
    check(r.rc != 0 and r.err.strip(), r)


@test
def large_output_kept(d):
    r = rj(d, [sh("a", "head -c 6000000 /dev/zero | tr '\\0' x; head -c 3000000 /dev/zero | tr '\\0' y >&2")])
    result(r, 0, "a: ok")
    t = log(d, "a")
    check(t.count("x") == 6000000 and t.count("y") == 3000000, len(t))


@test
def old_log_replaced(d):
    write(d + "/logs/a.log", "old " * 1000)
    result(rj(d, [sh("a", "echo new")]), 0, "a: ok")
    check(log(d, "a") == "new\n")


if __name__ == "__main__":
    main()
