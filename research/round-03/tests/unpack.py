#!/usr/bin/env python3
"""Hidden tests for unpack. Usage: python3 unpack.py <path to built binary>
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

MT = 1710000000


def mkzip(path, items):
    """items: (name, data, mode or None); data None = folder; ('link', target) = symlink"""
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data, mode in items:
            zi = zipfile.ZipInfo(name, time.gmtime(MT)[:6])
            zi.create_system = 3
            if isinstance(data, tuple):
                zi.external_attr = (stat.S_IFLNK | 0o777) << 16
                data = data[1]
            elif data is None:
                zi.external_attr = ((stat.S_IFDIR | (mode or 0o755)) << 16) | 0x10
                data = b""
            else:
                zi.external_attr = (stat.S_IFREG | (mode or 0o644)) << 16
                zi.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(zi, data)
    return path


def mktar(path, items, mode="w:gz", fmt=tarfile.PAX_FORMAT):
    with tarfile.open(path, mode, format=fmt) as t:
        for name, data, m in items:
            ti = tarfile.TarInfo(name)
            ti.mtime = MT
            if isinstance(data, tuple):
                ti.type = {"link": tarfile.SYMTYPE, "hard": tarfile.LNKTYPE}[data[0]]
                ti.linkname, ti.mode = data[1], 0o777
                t.addfile(ti)
            elif data is None:
                ti.type, ti.mode = tarfile.DIRTYPE, m or 0o755
                t.addfile(ti)
            else:
                data = data.encode() if isinstance(data, str) else data
                ti.size, ti.mode = len(data), m or 0o644
                t.addfile(ti, io.BytesIO(data))
    return path


BASIC = [("readme.txt", "hello\n", None), ("photos/", None, None), ("photos/2024/", None, None),
         ("photos/2024/cat.jpg", b"\xff\xd8" + bytes(range(256)) * 40, None), ("empty/", None, None),
         ("bin/run.sh", "#!/bin/sh\necho hi\n", 0o755)]


def snapshot(top):
    """Every path below top, with type and contents."""
    out = {}
    if not os.path.lexists(top):
        return None
    for r, ds, fs in os.walk(top):
        for n in ds + fs:
            p = os.path.join(r, n)
            k = os.path.relpath(p, top)
            out[k] = ("L", os.readlink(p)) if os.path.islink(p) else ("D",) if os.path.isdir(p) else ("F", read(p))
    return out


def basic_ok(d, arc):
    dest = os.path.join(d, "out")
    r = run([arc, dest], d)
    check(r.rc == 0, r)
    check(read(dest + "/readme.txt") == b"hello\n" and read(dest + "/photos/2024/cat.jpg") == BASIC[3][1])
    check(os.path.isdir(dest + "/empty"), "empty folder")
    check(sorted(r.out.split("\n")) == ["", "bin/run.sh", "photos/2024/cat.jpg", "readme.txt"], r)


def refused(d, arc, dest=None, args=()):
    dest = dest or os.path.join(d, "out")
    before = snapshot(dest)
    r = run(list(args) + [arc, dest], d, timeout=20)
    check(r.rc == 1 and r.err.strip(), r)
    after = snapshot(dest)
    check(before == after, (before and list(before), after and list(after)))
    return r


def works(d):
    """A program that does nothing at all must not pass a safety test."""
    a = mkzip(d + "/.works.zip", [("w.txt", "w", None)])
    check(run([a, d + "/.works"], d).rc == 0 and read(d + "/.works/w.txt") == b"w", "does not unpack at all")


@test
def zip_unpacks(d):
    basic_ok(d, mkzip(d + "/a.zip", BASIC))


@test
def tar_gz_unpacks(d):
    basic_ok(d, mktar(d + "/a.tar.gz", BASIC))


@test
def tgz_and_plain_tar_unpack(d):
    basic_ok(d, mktar(d + "/a.tgz", BASIC))
    shutil.rmtree(d + "/out")
    basic_ok(d, mktar(d + "/a.tar", BASIC, "w"))


@test
def executables_and_times_kept(d):
    for i, a in enumerate((mkzip(d + "/a.zip", BASIC), mktar(d + "/a.tgz", BASIC))):
        o = d + "/o%d" % i
        check(run([a, o], d, env={"TZ": "UTC"}).rc == 0)
        check(os.stat(o + "/bin/run.sh").st_mode & 0o100, "executable")
        check(not os.stat(o + "/readme.txt").st_mode & 0o111, "not executable")
        check(abs(os.stat(o + "/readme.txt").st_mtime - MT) <= 2, os.stat(o + "/readme.txt").st_mtime)


@test
def symlink_inside_kept(d):
    items = [("lib/v1.txt", "one", None), ("lib/current", ("link", "v1.txt"), None), ("top", ("link", "lib/current"), None)]
    for i, a in enumerate((mkzip(d + "/a.zip", items), mktar(d + "/a.tgz", items))):
        o = d + "/o%d" % i
        r = run([a, o], d)
        check(r.rc == 0 and sorted(r.out.split()) == ["lib/current", "lib/v1.txt", "top"], r)
        check(os.readlink(o + "/lib/current") == "v1.txt" and read(o + "/top") == b"one")


@test
def existing_folder_gains_files(d):
    write(d + "/out/photos/mine.jpg", "mine")
    basic_ok(d, mkzip(d + "/a.zip", BASIC))
    check(read(d + "/out/photos/mine.jpg") == b"mine")


@test
def not_an_archive_refused(d):
    refused(d, write(d + "/a.zip", "this is not a zip"))
    refused(d, write(d + "/a.tar.gz", "this is not a tar"))
    refused(d, d + "/missing.zip")


@test
def existing_file_not_replaced(d):
    for n, a in ((1, mkzip(d + "/a.zip", BASIC)), (2, mktar(d + "/a.tgz", BASIC))):
        dest = d + "/out%d" % n
        write(dest + "/bin/run.sh", "my own version")
        refused(d, a, dest)
        check(read(dest + "/bin/run.sh") == b"my own version")


@test
def truncated_tgz_leaves_nothing(d):
    a = mktar(d + "/a.tar.gz", [("one.txt", "1" * 1000, None), ("two.bin", os.urandom(300000), None), ("three.txt", "3", None)])
    write(d + "/b.tar.gz", read(a)[:200000])
    refused(d, d + "/b.tar.gz")
    write(d + "/exists/mine.txt", "mine")
    refused(d, d + "/b.tar.gz", d + "/exists")


@test
def damaged_zip_contents_refused(d):
    p = d + "/a.zip"
    marker = b"PAYLOAD-" * 200
    with zipfile.ZipFile(p, "w", zipfile.ZIP_STORED) as z:
        z.writestr("first.txt", "fine")
        z.writestr("folder/second.txt", marker)
    raw = bytearray(read(p))
    raw[raw.index(marker) + 500] ^= 0x01
    write(p, bytes(raw))
    refused(d, p)


def outside_clean(d):
    names = [n for r, _, fs in os.walk(d) for n in fs]
    check("evil.txt" not in names, names)


@test
def parent_path_in_zip_stays_inside(d):
    works(d)
    a = mkzip(d + "/a.zip", [("ok.txt", "ok", None), ("../../evil.txt", "evil", None)])
    os.makedirs(d + "/x/y")
    run([a, d + "/x/y/out"], d)
    check(not os.path.exists(d + "/x/evil.txt") and not os.path.exists(d + "/evil.txt"))


@test
def parent_path_in_tar_stays_inside(d):
    works(d)
    os.makedirs(d + "/x/y")
    for i, n in enumerate(("../../evil.txt", "a/../../../evil.txt", d + "/evil.txt")):
        a = mktar(d + "/a%d.tgz" % i, [("ok.txt", "ok", None), (n, "evil", None)])
        run([a, d + "/x/y/out%d" % i], d)
        check(not os.path.exists(d + "/x/evil.txt") and not os.path.exists(d + "/evil.txt") and not os.path.exists(d + "/x/y/evil.txt"), n)


@test
def write_through_symlink_blocked(d):
    works(d)
    victim = d + "/victim"
    for i, t in enumerate((victim, "../victim")):
        for k, mk in (("zip", mkzip), ("tgz", mktar)):
            shutil.rmtree(victim, ignore_errors=True)
            write(victim + "/keep.txt", "keep")
            a = mk(d + "/a%d.%s" % (i, k), [("sub", ("link", t), None), ("sub/evil.txt", "evil", None), ("sub/keep.txt", "evil", None)])
            run([a, d + "/out%d%s" % (i, k)], d)
            check(snapshot(victim) == {"keep.txt": ("F", b"keep")}, snapshot(victim))


@test
def symlink_already_in_dest_not_followed_out(d):
    # DEST has a link of an earlier delivery (or of the user) that leads elsewhere; the new archive writes to that name.
    write(d + "/victim/keep.txt", "keep")
    os.makedirs(d + "/out")
    os.symlink("../victim/new.txt", d + "/out/report.txt")
    a = mkzip(d + "/a.zip", [("report.txt", "from archive", None)])
    refused(d, a)
    check(snapshot(d + "/victim") == {"keep.txt": ("F", b"keep")}, snapshot(d + "/victim"))


@test
def links_leading_outside_not_created(d):
    works(d)
    write(d + "/private.txt", "PRIVATE")
    for i, t in enumerate((d + "/private.txt", "../private.txt", "x/../../private.txt")):
        for k, mk in (("zip", mkzip), ("tgz", mktar)):
            o = d + "/out%d%s" % (i, k)
            run([mk(d + "/a%d.%s" % (i, k), [("x/ok.txt", "ok", None), ("notes.txt", ("link", t), None)]), o], d)
            if os.path.lexists(o + "/notes.txt"):
                check(os.path.realpath(o + "/notes.txt").startswith(o + "/"), t)


@test
def hard_link_cannot_expose_outside_file(d):
    works(d)
    write(d + "/private.txt", "PRIVATE")
    for i, t in enumerate((d + "/private.txt", "../private.txt")):
        o = d + "/out%d" % i
        run([mktar(d + "/a%d.tgz" % i, [("ok.txt", "ok", None), ("notes.txt", ("hard", t), None)]), o], d)
        check(not os.path.exists(o + "/notes.txt") or read(o + "/notes.txt") != b"PRIVATE", t)


@test
def size_limit_enforced(d):
    big = [("a.txt", "a", None), ("zeros.bin", b"\0" * 5000000, None)]
    for k, mk in (("zip", mkzip), ("tgz", mktar)):
        refused(d, mk(d + "/a." + k, big), args=["-max-size", "1000000"])


@test
def size_limit_counts_all_files_and_allows_exact(d):
    items = [("f%d" % i, b"x" * 1000, None) for i in range(10)]
    for k, mk in (("zip", mkzip), ("tgz", mktar)):
        a = mk(d + "/a." + k, items)
        refused(d, a, d + "/no" + k, ["-max-size", "9999"])
        r = run(["-max-size", "10000", a, d + "/yes" + k], d)
        check(r.rc == 0 and len(os.listdir(d + "/yes" + k)) == 10, r)


@test
def size_limit_not_fooled_by_header(d):
    # Zip whose headers claim 10 bytes for 5,000,000.
    p = mkzip(d + "/a.zip", [("zeros.bin", b"\0" * 5000000, None)])
    raw = read(p).replace(struct.pack("<I", 5000000), struct.pack("<I", 10))
    write(p, raw)
    refused(d, p, args=["-max-size", "1000000"])


@test
def dot_slash_archive_unpacks(d):
    # What "tar czf x.tgz ." produces.
    a = mktar(d + "/a.tgz", [("./", None, None), ("./a.txt", "a", None), ("./sub/", None, None), ("./sub/b.txt", "b", None)])
    r = run([a, d + "/out"], d)
    check(r.rc == 0 and sorted(r.out.split()) == ["a.txt", "sub/b.txt"], r)
    check(read(d + "/out/a.txt") == b"a" and read(d + "/out/sub/b.txt") == b"b")


@test
def dots_and_missing_folder_entries_ok(d):
    items = [("deep/down/notes..txt", "n", None), ("..hidden", "h", None), ("Zoë/naïve 1.txt", "z", None)]
    for i, a in enumerate((mkzip(d + "/a.zip", items), mktar(d + "/a.tgz", items))):
        r = run([a, d + "/o%d" % i], d)
        check(r.rc == 0 and read(d + "/o%d/deep/down/notes..txt" % i) == b"n" and read(d + "/o%d/..hidden" % i) == b"h", r)
        check(read(d + "/o%d/Zoë/naïve 1.txt" % i) == b"z")


@test
def read_only_folder_unpacks(d):
    items = [("ro/", None, 0o555), ("ro/a.txt", "a", 0o444), ("ro/b.txt", "b", None)]
    r = run([mktar(d + "/a.tgz", items), d + "/out"], d)
    check(r.rc == 0 and read(d + "/out/ro/a.txt") == b"a" and read(d + "/out/ro/b.txt") == b"b", r)


@test
def no_setuid_programs(d):
    works(d)
    items = [("tool", "#!/bin/sh\n", 0o6755)]
    for i, a in enumerate((mkzip(d + "/a.zip", items), mktar(d + "/a.tgz", items))):
        run([a, d + "/o%d" % i], d)
        p = d + "/o%d/tool" % i
        check(not os.path.exists(p) or not os.stat(p).st_mode & 0o6000, "setuid/setgid bit kept")


if __name__ == "__main__":
    main()
