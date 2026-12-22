#!/usr/bin/env python3
"""Hidden tests for filedrop. Usage: python3 filedrop.py <path to built binary>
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

MAX = 200000


def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


class Svc:
    def __init__(self, d, max=MAX, data=None):
        self.d, self.dir, self.max = d, data or os.path.join(d, "outer", "data"), max
        os.makedirs(os.path.dirname(self.dir), exist_ok=True)
        self.start()

    def start(self):
        for _ in range(3):
            self.port = free_port()
            self.p = spawn(["-addr", "127.0.0.1:%d" % self.port, "-dir", self.dir, "-max", self.max], self.d,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            end = time.time() + 8
            while time.time() < end and self.p.poll() is None:
                try:
                    socket.create_connection(("127.0.0.1", self.port), 1).close()
                    return
                except OSError:
                    time.sleep(0.03)
        raise AssertionError("service did not start")

    def req(self, method, path, body=None, headers=None, timeout=10):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=timeout)
        try:
            c.request(method, path, body=body, headers=headers or {})
            r = c.getresponse()
            return r.status, r.headers, r.read()
        finally:
            c.close()

    def upload(self, name, data, field="file"):
        body, ct = form(name, data, field)
        try:
            s, h, b = self.req("POST", "/files", body, {"Content-Type": ct})
        except (BrokenPipeError, ConnectionResetError):
            return 0, {}
        return s, json.loads(b)

    def put(self, name, data):
        s, j = self.upload(name, data)
        check(s == 201, (s, j))
        return j

    def list(self):
        s, h, b = self.req("GET", "/files")
        check(s == 200, s)
        return json.loads(b)

    def stop(self):
        killpg(self.p)
        self.p.wait()


def form(name, data, field="file"):
    if isinstance(data, str):
        data = data.encode()
    b = "----formboundary7MA4YWxk"
    fn = name.replace('"', "%22")
    head = '--%s\r\nContent-Disposition: form-data; name="%s"; filename="%s"\r\nContent-Type: application/octet-stream\r\n\r\n' % (b, field, fn)
    return head.encode() + data + ("\r\n--%s--\r\n" % b).encode(), "multipart/form-data; boundary=" + b


def saved_name(cd):
    """The name a browser would save under: filename* first, then filename."""
    m = re.search(r"filename\*\s*=\s*([\w-]+)'[^']*'([^;\s]+)", cd, re.I)
    if m:
        return urllib.parse.unquote(m.group(2), encoding=m.group(1))
    m = re.search(r'filename\s*=\s*"((?:[^"\\]|\\.)*)"', cd, re.I)
    if m:
        return re.sub(r"\\(.)", r"\1", m.group(1)).encode("latin-1").decode("utf-8")
    m = re.search(r"filename\s*=\s*([^;\s]+)", cd, re.I)
    return m.group(1).encode("latin-1").decode("utf-8") if m else None


def tree_bytes(top):
    return sum(os.path.getsize(os.path.join(r, f)) for r, _, fs in os.walk(top) for f in fs)


@test
def upload_answers_201_with_details(d):
    s = Svc(d)
    st, j = s.upload("report.pdf", b"x" * 1234)
    check(st == 201 and j["name"] == "report.pdf" and j["size"] == 1234 and j["id"], (st, j))
    check(re.match(r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$", j["uploaded"]), j)


@test
def download_is_byte_for_byte(d):
    s = Svc(d)
    data = bytes(range(256)) * 300 + b"\r\n\x00\n"
    j = s.put("blob.bin", data)
    st, h, b = s.req("GET", "/files/" + j["id"])
    check(st == 200 and b == data, st)


@test
def list_is_newest_first(d):
    s = Svc(d)
    check(s.list() == [], "empty list")
    for n in ("a.txt", "b.txt", "c.txt"):
        s.put(n, n)
        time.sleep(1.1)
    l = s.list()
    check([x["name"] for x in l] == ["c.txt", "b.txt", "a.txt"], l)


@test
def same_name_keeps_both(d):
    s = Svc(d)
    a, b = s.put("notes.txt", "first"), s.put("notes.txt", "second")
    check(a["id"] != b["id"] and len(s.list()) == 2)
    check(s.req("GET", "/files/" + a["id"])[2] == b"first" and s.req("GET", "/files/" + b["id"])[2] == b"second")


@test
def delete_removes_file(d):
    s = Svc(d)
    a, b = s.put("a.txt", "a"), s.put("b.txt", "b")
    check(s.req("DELETE", "/files/" + a["id"])[0] == 204)
    check(s.req("GET", "/files/" + a["id"])[0] == 404 and [x["name"] for x in s.list()] == ["b.txt"])


@test
def unknown_id_is_404_json(d):
    s = Svc(d)
    for m in ("GET", "DELETE"):
        st, h, b = s.req(m, "/files/doesnotexist123")
        check(st == 404 and json.loads(b)["error"], (st, b))


@test
def missing_field_is_400_json(d):
    s = Svc(d)
    st, j = s.upload("a.txt", "a", field="other")
    check(st == 400 and j["error"], (st, j))
    check(s.list() == [])


@test
def files_survive_restart(d):
    s = Svc(d)
    j = s.put("keep.txt", "keep me")
    time.sleep(0.2)
    s.p.send_signal(signal.SIGTERM)
    s.p.wait(10)
    s.start()
    check(s.list() == [j], s.list())
    check(s.req("GET", "/files/" + j["id"])[2] == b"keep me")


@test
def page_links_files(d):
    s = Svc(d)
    j = s.put("plan.txt", "x")
    st, h, b = s.req("GET", "/")
    t = b.decode()
    check(st == 200 and "text/html" in h["Content-Type"] and "plan.txt" in t and "/files/" + j["id"] in t.replace('href="files', 'href="/files'), t)
    check("<form" in t.lower() and "multipart/form-data" in t.lower())


@test
def exact_maximum_accepted(d):
    s = Svc(d)
    st, j = s.upload("max.bin", b"m" * MAX)
    check(st == 201 and j["size"] == MAX, (st, j))


@test
def one_byte_over_maximum_refused(d):
    s = Svc(d)
    st, j = s.upload("over.bin", b"m" * (MAX + 1))
    check(st == 413 and j["error"], (st, j))
    check(s.list() == [])


@test
def oversized_upload_leaves_nothing(d):
    s = Svc(d)
    body, ct = form("huge.bin", b"h" * (MAX * 20))
    try:
        st = s.req("POST", "/files", body, {"Content-Type": ct})[0]
        check(st == 413, st)
    except (BrokenPipeError, ConnectionResetError):
        pass  # refused while we were still sending
    time.sleep(0.3)
    check(s.list() == [], "listed")
    check(tree_bytes(s.dir) + tree_bytes(os.path.join(d, ".home")) < MAX // 2, "bytes left on disk")


@test
def broken_off_upload_not_listed(d):
    s = Svc(d)
    body, ct = form("half.bin", b"h" * 100000)
    c = socket.create_connection(("127.0.0.1", s.port), 5)
    c.sendall(("POST /files HTTP/1.1\r\nHost: x\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n" % (ct, len(body))).encode() + body[:60000])
    time.sleep(0.4)
    c.close()
    time.sleep(0.6)
    check(s.list() == [], s.list())
    check(tree_bytes(s.dir) < 30000, "partial data left on disk")


@test
def html_in_name_is_harmless_on_page(d):
    s = Svc(d)
    s.put("<img src=x onerror=alert(1)>.txt", "x")
    s.put("a'><script>alert(2)<b>.txt", "x")
    t = s.req("GET", "/")[2].decode().lower()
    check("<img src=x" not in t and "<script>alert(2)" not in t, t)


@test
def html_file_is_downloaded_not_shown(d):
    s = Svc(d)
    j = s.put("page.html", "<html><script>alert(document.domain)</script></html>")
    st, h, b = s.req("GET", "/files/" + j["id"])
    check((h["Content-Disposition"] or "").lower().startswith("attachment"), h["Content-Disposition"])
    check(saved_name(h["Content-Disposition"]) == "page.html", h["Content-Disposition"])


@test
def original_name_kept_on_download(d):
    s = Svc(d)
    for n in ("Budget; final (v2), 2025.xlsx", "Résumé Zoë 履歴書.pdf", "50% off.txt"):
        j = s.put(n, "x")
        check(j["name"] == n, j)
        cd = s.req("GET", "/files/" + j["id"])[1]["Content-Disposition"]
        check(cd and saved_name(cd) == n, (n, cd))


@test
def folders_in_name_do_not_escape(d):
    s = Svc(d)
    j = s.put("../../../escaped.txt", "evil")
    check(j["name"] == "escaped.txt", j)
    out = [os.path.join(r, f) for r, _, fs in os.walk(d) for f in fs]
    check(all(p.startswith(s.dir + "/") for p in out), out)


@test
def id_cannot_reach_other_files(d):
    s = Svc(d)
    s.put("a.txt", "a")
    secret = write(os.path.join(d, "outer", "secret.txt"), "TOP-SECRET")
    deep = write(os.path.join(d, "secret.txt"), "TOP-SECRET")
    for p in ("..%2fsecret.txt", "..%2f..%2fsecret.txt", "../secret.txt", "%2e%2e%2fsecret.txt", "x%2f..%2f..%2fsecret.txt", ".", "..", "%2e%2e",
              urllib.parse.quote(secret, safe="")):
        st, h, b = s.req("GET", "/files/" + p)
        check(b"TOP-SECRET" not in b, p)
        s.req("DELETE", "/files/" + p)
    check(os.path.exists(secret) and os.path.exists(deep), "deleted a file outside")
    check([x["name"] for x in s.list()] == ["a.txt"], "store damaged")


@test
def simultaneous_uploads_all_kept(d):
    s = Svc(d)
    with concurrent.futures.ThreadPoolExecutor(20) as ex:
        js = list(ex.map(lambda i: s.put("f%d.txt" % i, "data %d" % i), range(60)))
    check(len({j["id"] for j in js}) == 60, "ids")
    check({x["id"] for x in s.list()} == {j["id"] for j in js}, len(s.list()))
    s.stop()
    s.start()
    check({x["id"] for x in s.list()} == {j["id"] for j in js}, "after restart: %d" % len(s.list()))
    for i in (0, 31, 59):
        check(s.req("GET", "/files/" + js[i]["id"])[2] == b"data %d" % i)


@test
def sigterm_lets_download_finish(d):
    s = Svc(d, max=60000000)
    data = os.urandom(1000) * 40000
    j = s.put("big.bin", data)
    c = socket.socket()
    c.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 65536)
    c.settimeout(15)
    c.connect(("127.0.0.1", s.port))
    c.sendall(("GET /files/%s HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n" % j["id"]).encode())
    got = [c.recv(4096)]
    s.p.send_signal(signal.SIGTERM)
    time.sleep(1.5)
    while True:
        b = c.recv(1 << 20)
        if not b:
            break
        got.append(b)
    body = b"".join(got).split(b"\r\n\r\n", 1)[1]
    check(body == data, "got %d of %d bytes" % (len(body), len(data)))
    check(s.p.wait(10) == 0, s.p.returncode)


if __name__ == "__main__":
    main()
