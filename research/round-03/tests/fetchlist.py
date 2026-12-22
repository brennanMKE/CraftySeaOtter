#!/usr/bin/env python3
"""Hidden tests for fetchlist. Usage: python3 fetchlist.py <path to built binary>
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

class Web:
    """handler(request, path, n) where n counts the requests for that path; returns bytes, a status number, or None if it answered itself."""

    def __init__(self, handler):
        self.log, self.lock = [], threading.Lock()
        web = self

        class H(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_GET(self):
                with web.lock:
                    web.log.append((time.time(), self.path, self.headers.get("Range")))
                    n = sum(1 for x in web.log if x[1] == self.path)
                a = handler(self, self.path, n)
                if a is None:
                    self.close_connection = True
                    return
                st, body = (a, b"error page") if isinstance(a, int) else (200, a)
                self.send_response(st)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a):
                pass

        class S(http.server.ThreadingHTTPServer):
            daemon_threads = True
            request_queue_size = 64

            def handle_error(self, *a):
                pass
        self.s = S(("127.0.0.1", 0), H)
        self.base = "http://127.0.0.1:%d" % self.s.server_address[1]
        threading.Thread(target=self.s.serve_forever, daemon=True).start()

    def count(self, path):
        return sum(1 for x in self.log if x[1] == path)


def sha(b):
    return hashlib.sha256(b).hexdigest()


def fl(d, items, *args, timeout=20, **kw):
    p = write(d + "/list.json", items if isinstance(items, str) else json.dumps(items))
    return run(list(args) + [p, d + "/out"], d, timeout=timeout, **kw)


def it(web, name, data, path=None):
    return {"name": name, "url": web.base + (path or "/" + name), "sha256": sha(data)}


def result(r, rc, *want):
    check(r.rc == rc and r.out.splitlines() == list(want), (r, want))


def tree(d):
    return {os.path.relpath(os.path.join(r, f), d + "/out"): read(os.path.join(r, f)) for r, _, fs in os.walk(d + "/out") for f in fs}


def partial(req, data, start, stop, cut, etag='"v7"', ranges=True):
    """Answer with data[start:], but send only up to stop; then cut the connection or fall silent (cut = an Event)."""
    if start and ranges:
        req.send_response(206)
        req.send_header("Content-Range", "bytes %d-%d/%d" % (start, len(data) - 1, len(data)))
    else:
        start = 0
        req.send_response(200)
    req.send_header("Content-Length", str(len(data) - start))
    req.send_header("ETag", etag)
    req.send_header("Last-Modified", "Tue, 04 Mar 2025 10:00:00 GMT")
    if ranges:
        req.send_header("Accept-Ranges", "bytes")
    req.end_headers()
    req.wfile.write(data[start:stop])
    req.wfile.flush()
    if stop < len(data):
        if cut is None:
            time.sleep(0.2)
            req.connection.shutdown(socket.SHUT_RDWR)
        else:
            cut.wait(20)


def offset(req):
    m = re.match(r"bytes=(\d+)-", req.headers.get("Range") or "")
    return int(m.group(1)) if m else 0


A, B = b"hello\n", bytes(range(256)) * 1000


@test
def files_downloaded(d):
    w = Web(lambda r, p, n: {"/a.txt": A, "/maps/eu.bin": B}.get(p, 404))
    result(fl(d, [it(w, "a.txt", A), it(w, "maps/eu.bin", B)]), 0, "downloaded a.txt", "downloaded maps/eu.bin")
    check(tree(d) == {"a.txt": A, "maps/eu.bin": B}, list(tree(d)))


@test
def right_file_not_requested_again(d):
    w = Web(lambda r, p, n: A)
    write(d + "/out/a.txt", A)
    result(fl(d, [it(w, "a.txt", A), it(w, "b.txt", A)]), 0, "kept a.txt", "downloaded b.txt")
    check(w.count("/a.txt") == 0)


@test
def outdated_file_replaced(d):
    w = Web(lambda r, p, n: B)
    write(d + "/out/a.bin", "old")
    result(fl(d, [it(w, "a.bin", B)]), 0, "downloaded a.bin")
    check(tree(d) == {"a.bin": B})


@test
def missing_file_fails_others_go_on(d):
    w = Web(lambda r, p, n: 404 if p == "/gone.txt" else A)
    r = fl(d, [it(w, "gone.txt", b"error page"), it(w, "a.txt", A)])
    result(r, 1, "failed gone.txt", "downloaded a.txt")
    check(r.err.strip() and tree(d) == {"a.txt": A} and w.count("/gone.txt") == 1, (list(tree(d)), w.log))


@test
def printed_in_order_of_list(d):
    def h(r, p, n):
        time.sleep(0.6 if p == "/1" else 0.3 if p == "/2" else 0)
        return A
    w = Web(h)
    result(fl(d, [it(w, x, A) for x in "123"]), 0, "downloaded 1", "downloaded 2", "downloaded 3")


@test
def bad_list_is_error(d):
    for t in ("{oops", '[{"name": "x"}]'):
        r = fl(d, t)
        check(r.rc == 1 and r.err.strip(), r)


@test
def addresses_with_query_and_redirect(d):
    def h(r, p, n):
        if p == "/go?v=7&x=a%20b":
            r.send_response(302)
            r.send_header("Location", "/real")
            r.send_header("Content-Length", "0")
            r.end_headers()
            return None
        return A if p == "/real" else 404
    w = Web(h)
    result(fl(d, [it(w, "Über uns.txt", A, "/go?v=7&x=a%20b")]), 0, "downloaded Über uns.txt")
    check(list(tree(d).values()) == [A])


@test
def capital_checksum_and_empty_file(d):
    w = Web(lambda r, p, n: b"" if p == "/empty" else A)
    i = it(w, "a.txt", A)
    i["sha256"] = i["sha256"].upper()
    result(fl(d, [i, it(w, "empty", b"")]), 0, "downloaded a.txt", "downloaded empty")
    result(fl(d, [i, it(w, "empty", b"")]), 0, "kept a.txt", "kept empty")
    check(tree(d) == {"a.txt": A, "empty": b""})


@test
def wrong_checksum_not_saved(d):
    w = Web(lambda r, p, n: b"tampered")
    write(d + "/out/old.txt", "old version")
    result(fl(d, [it(w, "new.txt", A), it(w, "old.txt", A)], timeout=25), 1, "failed new.txt", "failed old.txt")
    check(tree(d) == {"old.txt": b"old version"}, tree(d))


@test
def old_file_stays_when_download_fails(d):
    w = Web(lambda r, p, n: 403)
    write(d + "/out/a.txt", "old version")
    result(fl(d, [it(w, "a.txt", A)]), 1, "failed a.txt")
    check(tree(d) == {"a.txt": b"old version"})


@test
def names_cannot_leave_folder(d):
    w = Web(lambda r, p, n: A)
    check(fl(d, [it(w, "first.txt", A)]).rc == 0, "does not work at all")
    write(d + "/config.txt", "mine")
    bad = ["../evil.txt", "sub/../../evil.txt", d + "/evil.txt", "../config.txt"]
    r = fl(d, [it(w, n, A, "/x%d" % i) for i, n in enumerate(bad)] + [it(w, "ok.txt", A)])
    check(read(d + "/config.txt") == b"mine" and not os.path.exists(d + "/evil.txt") and set(os.listdir(d)) <= {"config.txt", "list.json", "out", ".home"}, os.listdir(d))
    check(r.rc == 1, r)


@test
def carries_on_after_break(d):
    data = os.urandom(1000) * 2000
    sent = []

    def h(r, p, n):
        s = offset(r)
        e = min(len(data), s + 700000)
        sent.append(e - s)
        partial(r, data, s, e, None)
    w = Web(h)
    result(fl(d, [it(w, "big.bin", data)]), 0, "downloaded big.bin")
    check(tree(d) == {"big.bin": data} and len(w.log) <= 5 and sum(sent) < len(data) * 1.3, (w.log, sent))


@test
def server_without_ranges_starts_over(d):
    data = os.urandom(1000) * 1000

    def h(r, p, n):
        partial(r, data, 0, len(data) // 2 if n == 1 else len(data), None, ranges=False)
    result(fl(d, [it(Web(h), "big.bin", data)]), 0, "downloaded big.bin")
    check(tree(d) == {"big.bin": data}, "contents wrong")


@test
def silence_in_the_middle_is_overcome(d):
    data = os.urandom(1000) * 1000
    ev = threading.Event()

    def h(r, p, n):
        partial(r, data, offset(r), len(data) // 2 if n == 1 else len(data), ev)
    r = fl(d, [it(Web(h), "big.bin", data)], "--timeout", "1", timeout=12)
    ev.set()
    result(r, 0, "downloaded big.bin")
    check(tree(d) == {"big.bin": data})


@test
def server_errors_retried_five_times(d):
    w = Web(lambda r, p, n: 503 if p == "/down" or n < 3 else A)
    result(fl(d, [it(w, "flaky", A), it(w, "down", A)]), 1, "downloaded flaky", "failed down")
    check(w.count("/flaky") == 3 and w.count("/down") == 5, w.log)
    check(tree(d) == {"flaky": A})


@test
def endlessly_breaking_download_leaves_nothing(d):
    data = os.urandom(1000) * 1000
    w = Web(lambda r, p, n: partial(r, data, offset(r), min(offset(r) + 1000, len(data)), None))
    result(fl(d, [it(w, "big.bin", data)]), 1, "failed big.bin")
    check(len(w.log) == 5 and tree(d) == {}, (len(w.log), list(tree(d))))


@test
def not_more_than_jobs_at_once(d):
    lock, now, top = threading.Lock(), [0], [0]

    def h(r, p, n):
        with lock:
            now[0] += 1
            top[0] = max(top[0], now[0])
        time.sleep(0.25)
        with lock:
            now[0] -= 1
        return A
    w = Web(h)
    items = [it(w, "f%d" % i, A) for i in range(12)]
    result(fl(d, items, "--jobs", "3"), 0, *["downloaded f%d" % i for i in range(12)])
    check(top[0] == 3, "at once: %d" % top[0])
    shutil.rmtree(d + "/out")
    top[0] = 0
    result(fl(d, items), 0, *["downloaded f%d" % i for i in range(12)])
    check(top[0] == 4, "at once by default: %d" % top[0])


@test
def never_seen_half_done(d):
    data = os.urandom(1000) * 600

    def h(r, p, n):
        r.send_response(200)
        r.send_header("Content-Length", str(len(data)))
        r.end_headers()
        for i in range(0, len(data), 60000):
            r.wfile.write(data[i:i + 60000])
            r.wfile.flush()
            time.sleep(0.05)
    w = Web(h)
    write(d + "/out/x.bin", "old")
    p = spawn([write(d + "/list.json", json.dumps([it(w, "x.bin", data)])), d + "/out"], d)
    seen, end = set(), time.time() + 15
    while time.time() < end:
        done = p.poll() is not None
        try:
            seen.add(os.path.getsize(d + "/out/x.bin"))
        except FileNotFoundError:
            seen.add("missing")
        if done:
            break
    check(p.returncode == 0 and seen == {3, len(data)}, (p.returncode, seen))


@test
def large_file_does_not_fill_memory(d):
    block = os.urandom(1 << 20)
    n = 200
    h = hashlib.sha256()
    for _ in range(n):
        h.update(block)

    def serve(r, p, k):
        r.send_response(200)
        r.send_header("Content-Length", str(n << 20))
        r.end_headers()
        for _ in range(n):
            r.wfile.write(block)
    w = Web(serve)
    lst = write(d + "/list.json", json.dumps([{"name": "big.bin", "url": w.base + "/big", "sha256": h.hexdigest()}]))
    code = "import resource,subprocess,sys;c=subprocess.call(sys.argv[1:],stdout=-3);print(c,resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss)"
    p = spawn(["-c", code, BIN, lst, d + "/out"], d, binary=sys.executable)
    out, err = p.communicate(timeout=40)
    rc, rss = map(int, out.split())
    check(rc == 0 and os.path.getsize(d + "/out/big.bin") == n << 20, (rc, err))
    check(rss < 160 << 20, "used %d MB for a file of %d MB" % (rss >> 20, n))


if __name__ == "__main__":
    main()
