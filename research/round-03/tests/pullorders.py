#!/usr/bin/env python3
"""Hidden tests for pullorders. Usage: python3 pullorders.py <path to built binary>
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

import email.utils

TOKEN = "tok-5f0c9b7e21"


class Api:
    """Runs handler(api, request_number, path, headers) -> bytes|str|dict or (status, headers, body)."""

    def __init__(self, handler, host="127.0.0.1"):
        self.log, self.lock = [], threading.Lock()
        api = self

        class H(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_GET(self):
                with api.lock:
                    api.log.append((time.time(), self.path, dict((k.lower(), v) for k, v in self.headers.items())))
                    n = len(api.log)
                a = handler(self, n, self.path)
                if a is None:
                    self.close_connection = True
                    return
                st, hd, body = a if isinstance(a, tuple) else (200, {}, a)
                if isinstance(body, dict):
                    body = json.dumps(body)
                body = body.encode() if isinstance(body, str) else body
                self.send_response(st)
                for k, v in hd.items():
                    self.send_header(k, v)
                if "Content-Type" not in hd:
                    self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a):
                pass

        class S(http.server.ThreadingHTTPServer):
            daemon_threads = True
            address_family = socket.AF_INET

            def handle_error(self, *a):
                pass
        self.s = S(("127.0.0.1", 0), H)
        self.base = "http://%s:%d" % (host, self.s.server_address[1])
        self.url = self.base + "/api/orders"
        threading.Thread(target=self.s.serve_forever, daemon=True).start()

    def paths(self):
        return [p for _, p, _ in self.log]


def pull(d, url, token=TOKEN, timeout=20, extra=()):
    return run(["-url", url, "-out", d + "/orders.jsonl"] + list(extra), d, env={"ORDERS_TOKEN": token}, timeout=timeout)


def lines(d):
    return [json.loads(x) for x in read(d + "/orders.jsonl").decode().splitlines()]


def O(*ids):
    return [{"id": i, "customer": "C%d" % i, "total": i + 0.5} for i in ids]


def pages(h, n, path):
    return {"/api/orders": {"orders": O(1, 2), "next": "/api/orders?cursor=p2"},
            "/api/orders?cursor=p2": {"orders": O(3), "next": None}}.get(path, (404, {}, "{}"))


def fails_keeping_file(d, api, **kw):
    write(d + "/orders.jsonl", '{"id":"last night"}\n')
    r = pull(d, api.url, **kw)
    check(r.rc == 1 and r.err.strip(), r)
    check(read(d + "/orders.jsonl") == b'{"id":"last night"}\n', "file changed")
    check(TOKEN not in r.err + r.out, "token shown")
    left = [f for f in os.listdir(d) if f not in ("orders.jsonl", ".home")]
    check(not left, left)
    return r


@test
def all_pages_written(d):
    a = Api(pages)
    r = pull(d, a.url)
    check(r.rc == 0 and r.out.strip() == "3 orders", r)
    check(lines(d) == O(1, 2, 3), read(d + "/orders.jsonl"))
    check(all(h.get("authorization") == "Bearer " + TOKEN for _, _, h in a.log))


@test
def complete_next_address(d):
    a = Api(lambda h, n, p: {"orders": O(n), "next": a.base + "/api/orders?page=%d" % (n + 1)} if n < 4 else {"orders": O(n)})
    check(pull(d, a.url).rc == 0 and lines(d) == O(1, 2, 3, 4))


@test
def next_relative_to_current_page(d):
    a = Api(lambda h, n, p: {"/v2/shop/orders?limit=5": {"orders": O(1), "next": "?limit=5&after=1"},
                             "/v2/shop/orders?limit=5&after=1": {"orders": O(2), "next": "more/orders"},
                             "/v2/shop/more/orders": {"orders": O(3), "next": None}}.get(p, (404, {}, "{}")))
    r = pull(d, a.base + "/v2/shop/orders?limit=5")
    check(r.rc == 0 and lines(d) == O(1, 2, 3), (r, a.paths()))


@test
def replaces_old_file(d):
    write(d + "/orders.jsonl", "old\n" * 500)
    check(pull(d, Api(pages).url).rc == 0 and lines(d) == O(1, 2, 3))


@test
def no_orders(d):
    r = pull(d, Api(lambda h, n, p: {"orders": [], "next": None}).url)
    check(r.rc == 0 and r.out.strip() == "0 orders" and read(d + "/orders.jsonl") == b"", r)


@test
def missing_token_contacts_nothing(d):
    a = Api(pages)
    for t in (None, ""):
        r = pull(d, a.url, token=t)
        check(r.rc == 1 and r.err.strip() and not a.log, r)


@test
def server_error_is_retried(d):
    a = Api(lambda h, n, p: (503, {}, "busy") if n in (2, 3) else pages(h, n, p))
    r = pull(d, a.url)
    check(r.rc == 0 and lines(d) == O(1, 2, 3), r)
    t = [x[0] for x in a.log]
    check(len(t) == 4 and t[2] - t[1] >= 0.9 and t[3] - t[2] >= 0.9, "waits")


@test
def unauthorized_stops_at_once(d):
    a = Api(lambda h, n, p: (401, {}, '{"error":"bad token"}'))
    fails_keeping_file(d, a)
    check(len(a.log) == 1, len(a.log))


@test
def gives_up_after_five_tries(d):
    a = Api(lambda h, n, p: pages(h, n, p) if n == 1 else (500, {}, "no"))
    fails_keeping_file(d, a)
    check(len(a.log) == 6, len(a.log))


@test
def not_found_on_later_page_keeps_old_file(d):
    a = Api(lambda h, n, p: pages(h, n, p) if n == 1 else (404, {}, "{}"))
    fails_keeping_file(d, a)
    check(len(a.log) == 2, len(a.log))


@test
def retry_after_seconds(d):
    a = Api(lambda h, n, p: (429, {"Retry-After": "3"}, "slow down") if n == 1 else pages(h, n, p))
    r = pull(d, a.url)
    check(r.rc == 0 and lines(d) == O(1, 2, 3), r)
    check(2.9 <= a.log[1][0] - a.log[0][0] < 6, a.log[1][0] - a.log[0][0])


@test
def retry_after_date(d):
    due = []

    def h(_, n, p):
        if n == 1:
            due.append(int(time.time()) + 4)
            return 503, {"Retry-After": email.utils.formatdate(due[0], usegmt=True)}, "later"
        return pages(_, n, p)
    a = Api(h)
    r = pull(d, a.url)
    check(r.rc == 0 and lines(d) == O(1, 2, 3), r)
    check(a.log[1][0] >= due[0] - 0.6, a.log[1][0] - due[0])


@test
def silent_server_times_out_and_is_retried(d):
    stop = threading.Event()

    def h(_, n, p):
        if n == 1:
            stop.wait(15)
            return None
        return pages(_, n, p)
    r = pull(d, Api(h).url, timeout=12, extra=["-timeout", "1s"])
    stop.set()
    check(r.rc == 0 and lines(d) == O(1, 2, 3), r)


@test
def answer_stuck_halfway_is_retried(d):
    stop = threading.Event()

    def h(r, n, p):
        if n == 2:
            r.send_response(200)
            r.send_header("Content-Length", "500")
            r.end_headers()
            r.wfile.write(b'{"orders": [{"id": 3')
            r.wfile.flush()
            stop.wait(15)
            return None
        return pages(r, n, p)
    r = pull(d, Api(h).url, timeout=12, extra=["-timeout", "1s"])
    stop.set()
    check(r.rc == 0 and lines(d) == O(1, 2, 3), r)


@test
def answer_cut_off_is_retried(d):
    def h(r, n, p):
        if n == 1:
            r.send_response(200)
            r.send_header("Content-Length", "500")
            r.end_headers()
            r.wfile.write(b'{"orders": [{"id": 9}, ')
            return None
        return pages(r, n, p)
    r = pull(d, Api(h).url)
    check(r.rc == 0 and lines(d) == O(1, 2, 3), r)


@test
def values_kept_exactly(d):
    raw = '{"id": 9007199254740993, "total": 1234567890.10, "ref": "00<a&b>\\u2028é", "n": 123456789012345678901234567890, "none": null, "sub": {"z": 1, "a": [1.0, 2]}}'
    a = Api(lambda h, n, p: '{"orders": [%s, {"id": 9007199254740992}], "next": null}' % raw)
    r = pull(d, a.url)
    check(r.rc == 0 and r.out.strip() == "2 orders", r)
    keep = lambda s: json.loads(s, parse_int=str, parse_float=str)
    l = read(d + "/orders.jsonl").decode().split("\n")
    check(keep(l[0]) == keep(raw) and keep(l[1]) == {"id": "9007199254740992"}, l)


@test
def spread_out_json_still_one_line_each(d):
    a = Api(lambda h, n, p: json.dumps({"orders": O(1, 2), "next": None}, indent=4))
    r = pull(d, a.url)
    check(r.rc == 0 and lines(d) == O(1, 2), read(d + "/orders.jsonl"))


@test
def repeated_order_written_once(d):
    first = {"id": 2, "customer": "early", "total": 1}
    a = Api(lambda h, n, p: {"orders": O(1) + [first], "next": "/api/orders?c=2"} if n == 1 else {"orders": O(2, 3), "next": None})
    r = pull(d, a.url)
    check(r.rc == 0 and r.out.strip() == "3 orders" and lines(d) == O(1) + [first] + O(3), (r, read(d + "/orders.jsonl")))


@test
def token_not_given_to_another_server(d):
    check(pull(d, Api(pages).url).rc == 0, "does not work at all")
    # Another host name; whatever the program does with such a link, the token must stay with the shop.
    other = Api(lambda h, n, p: {"orders": O(7), "next": None}, host="localhost")
    pull(d, Api(lambda h, n, p: {"orders": O(1), "next": other.base + "/api/orders?page=2"}).url)
    pull(d, Api(lambda h, n, p: (302, {"Location": other.base + "/login"}, "")).url)
    check(all(TOKEN not in json.dumps(h) + p for _, p, h in other.log), other.log)


@test
def html_answer_is_an_error(d):
    fails_keeping_file(d, Api(lambda h, n, p: pages(h, n, p) if n == 1 else (200, {"Content-Type": "text/html"}, "<html>Maintenance</html>")))


@test
def file_never_half_written(d):
    # While the pages come in slowly, a reader looks at the file all the time.
    old = '{"id":"last night"}\n'
    write(d + "/orders.jsonl", old)

    def h(_, n, p):
        time.sleep(0.15)
        return {"orders": O(*range(n * 1000, n * 1000 + 400)), "next": "/api/orders?p=%d" % n if n < 12 else None}
    a = Api(h)
    p = spawn(["-url", a.url, "-out", d + "/orders.jsonl"], d, {"ORDERS_TOKEN": TOKEN})
    seen, end = set(), time.time() + 20
    while time.time() < end:
        done = p.poll() is not None
        seen.add(len(read(d + "/orders.jsonl").splitlines()))
        if done:
            break
    check(p.returncode == 0 and seen <= {1, 4800} and 4800 in seen, (p.returncode, seen))


if __name__ == "__main__":
    main()
