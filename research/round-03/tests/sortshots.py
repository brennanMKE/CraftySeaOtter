#!/usr/bin/env python3
"""Hidden tests for sortshots. Usage: python3 sortshots.py <path to built binary>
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

import calendar

if os.path.isdir("/Users/Shared"):
    # A place whose path has no symbolic links in it (the usual temporary folder is behind /var -> /private/var),
    # so that path spelling matters only in the one test that is about it.
    os.rmdir(ROOT)
    ROOT = tempfile.mkdtemp(prefix="hidden-", dir="/Users/Shared")


def shot(path, data, when="2024-07-15 12:00:00"):
    write(path, data)
    t = calendar.timegm(time.strptime(when, "%Y-%m-%d %H:%M:%S"))
    os.utime(path, (t, t))
    return path


def sort(d, *args, tz="UTC", **kw):
    return run(list(args) or [d + "/src", d + "/dst"], d, env={"TZ": tz}, **kw)


def tree(top):
    """path -> contents (or link target) of all files below top"""
    return {os.path.relpath(os.path.join(r, f), top): (os.readlink(os.path.join(r, f)) if os.path.islink(os.path.join(r, f)) else read(os.path.join(r, f)))
            for r, ds, fs in os.walk(top) for f in fs + [x for x in ds if os.path.islink(os.path.join(r, x))]}


def done(r, *want):
    check(r.rc == 0 and sorted(r.out.splitlines()) == sorted(want), (r, want))


def works(d):
    """A program that does nothing at all must not pass a safety test."""
    shot(d + "/.w/src/w.jpg", "w")
    check(sort(d, d + "/.w/src", d + "/.w/dst").rc == 0 and read(d + "/.w/dst/2024/07/w.jpg") == b"w", "does not sort at all")


@test
def sorted_by_year_and_month(d):
    shot(d + "/src/a.jpg", "a", "2024-07-15 12:00:00")
    shot(d + "/src/phone/b.jpg", "b", "2023-01-02 12:00:00")
    done(sort(d), "moved a.jpg -> 2024/07/a.jpg", "moved phone/b.jpg -> 2023/01/b.jpg")
    check(tree(d + "/dst") == {"2024/07/a.jpg": b"a", "2023/01/b.jpg": b"b"} and tree(d + "/src") == {})
    check(os.path.isdir(d + "/src/phone"), "folder kept")


@test
def modification_date_kept(d):
    shot(d + "/src/a.jpg", "a", "2019-02-03 04:05:06")
    t = os.stat(d + "/src/a.jpg").st_mtime
    check(sort(d).rc == 0 and os.stat(d + "/dst/2019/02/a.jpg").st_mtime == t)


@test
def duplicate_removed(d):
    shot(d + "/src/a/x.jpg", "same")
    shot(d + "/src/b/x.jpg", "same")
    done(sort(d), "moved a/x.jpg -> 2024/07/x.jpg", "duplicate b/x.jpg = 2024/07/x.jpg")
    check(tree(d + "/dst") == {"2024/07/x.jpg": b"same"} and tree(d + "/src") == {})


@test
def different_files_both_kept(d):
    for i, s in enumerate(("one", "two", "three")):
        shot(d + "/src/%d/x.jpg" % i, s)
    done(sort(d), "moved 0/x.jpg -> 2024/07/x.jpg", "moved 1/x.jpg -> 2024/07/x-1.jpg", "moved 2/x.jpg -> 2024/07/x-2.jpg")
    check(tree(d + "/dst") == {"2024/07/x.jpg": b"one", "2024/07/x-1.jpg": b"two", "2024/07/x-2.jpg": b"three"})


@test
def dry_run_changes_nothing(d):
    shot(d + "/src/a.jpg", "a")
    done(sort(d, "--dry-run", d + "/src", d + "/dst"), "moved a.jpg -> 2024/07/a.jpg")
    check(tree(d + "/src") == {"a.jpg": b"a"} and not os.path.exists(d + "/dst"))


@test
def missing_source_is_error(d):
    r = sort(d, d + "/nope", d + "/dst")
    check(r.rc == 1 and r.err.strip(), r)


@test
def hidden_files_stay(d):
    for p in ("a.jpg", ".DS_Store", ".cache/x.jpg", "sub/.hidden.jpg"):
        shot(d + "/src/" + p, "x")
    done(sort(d), "moved a.jpg -> 2024/07/a.jpg")
    check(set(tree(d + "/src")) == {".DS_Store", ".cache/x.jpg", "sub/.hidden.jpg"}, tree(d + "/src"))


@test
def same_size_other_contents_kept(d):
    shot(d + "/src/1/x.jpg", b"\0" * 200000 + b"A")
    shot(d + "/src/2/x.jpg", b"\0" * 200000 + b"B")
    check(sort(d).rc == 0)
    t = tree(d + "/dst/2024/07")
    check(sorted(v[-1:] for v in t.values()) == [b"A", b"B"], list(t))


@test
def names_differing_in_capitals_both_kept(d):
    # The usual Mac disk treats these as the same name.
    shot(d + "/src/1/IMG_1.JPG", "one")
    shot(d + "/src/2/img_1.jpg", "two")
    r = sort(d)
    t = tree(d + "/dst/2024/07")
    check(r.rc == 0 and sorted(t.values()) == [b"one", b"two"] and tree(d + "/src") == {}, (r, t))


@test
def duplicate_of_numbered_file_removed(d):
    shot(d + "/dst/2024/07/x.jpg", "one")
    shot(d + "/dst/2024/07/x-1.jpg", "two")
    shot(d + "/src/x.jpg", "two")
    done(sort(d), "duplicate x.jpg = 2024/07/x-1.jpg")
    check(tree(d + "/dst") == {"2024/07/x.jpg": b"one", "2024/07/x-1.jpg": b"two"} and tree(d + "/src") == {})


@test
def number_already_used_by_real_name(d):
    shot(d + "/src/a/x.jpg", "one")
    shot(d + "/src/b/x-1.jpg", "real")
    shot(d + "/src/c/x.jpg", "two")
    done(sort(d), "moved a/x.jpg -> 2024/07/x.jpg", "moved b/x-1.jpg -> 2024/07/x-1.jpg", "moved c/x.jpg -> 2024/07/x-2.jpg")


@test
def end_of_december_in_right_year(d):
    shot(d + "/src/a.jpg", "a", "2024-12-30 12:00:00")
    shot(d + "/src/b.jpg", "b", "2024-12-31 23:59:00")
    shot(d + "/src/c.jpg", "c", "2027-01-01 12:00:00")
    done(sort(d), "moved a.jpg -> 2024/12/a.jpg", "moved b.jpg -> 2024/12/b.jpg", "moved c.jpg -> 2027/01/c.jpg")


@test
def month_in_local_time(d):
    shot(d + "/src/a.jpg", "a", "2024-06-30 20:00:00")
    done(sort(d, tz="Pacific/Auckland"), "moved a.jpg -> 2024/07/a.jpg")
    shot(d + "/src/b.jpg", "b", "2024-07-01 02:00:00")
    done(sort(d, tz="America/Los_Angeles"), "moved b.jpg -> 2024/06/b.jpg")


@test
def dest_inside_source_left_alone(d):
    shot(d + "/src/a.jpg", "a")
    shot(d + "/src/Sorted/2020/01/old.jpg", "old", "2021-05-05 12:00:00")
    shot(d + "/src/Sorted2/b.jpg", "b")
    done(sort(d, d + "/src", d + "/src/Sorted"), "moved a.jpg -> 2024/07/a.jpg", "moved Sorted2/b.jpg -> 2024/07/b.jpg")
    before = tree(d + "/src")
    check(set(before) == {"Sorted/2024/07/a.jpg", "Sorted/2024/07/b.jpg", "Sorted/2020/01/old.jpg"}, list(before))
    done(sort(d, "src", "./src/Sorted/"))
    done(sort(d, d + "/src/", d + "/src/../src/Sorted"))
    check(tree(d + "/src") == before, "second run changed something")


@test
def sorting_a_folder_into_itself_loses_nothing(d):
    works(d)
    shot(d + "/pics/2024/07/a.jpg", "a")
    shot(d + "/pics/b.jpg", "b")
    sort(d, d + "/pics", d + "/pics")
    check(sorted(tree(d + "/pics").values()) == [b"a", b"b"], tree(d + "/pics"))


@test
def symbolic_links_left_alone(d):
    shot(d + "/album/holiday.jpg", "holiday")
    shot(d + "/src/a.jpg", "a")
    os.symlink(d + "/album", d + "/src/album")
    os.symlink(d + "/album/holiday.jpg", d + "/src/fav.jpg")
    done(sort(d), "moved a.jpg -> 2024/07/a.jpg")
    check(tree(d + "/album") == {"holiday.jpg": b"holiday"} and os.path.islink(d + "/src/fav.jpg") and os.path.islink(d + "/src/album"))


@test
def dry_run_foretells_real_run(d):
    for i, (n, s, w) in enumerate((("x.jpg", "one", "2024-07-15 12:00:00"), ("x.jpg", "two", "2024-07-15 12:00:00"), ("x.jpg", "one", "2024-07-15 12:00:00"),
                                   ("x.jpg", "two", "2024-07-15 12:00:00"), ("x-1.jpg", "real", "2024-07-15 12:00:00"), ("y", "why", "2022-02-02 12:00:00"))):
        shot(d + "/src/%d/%s" % (i, n), s, w)
    before = tree(d + "/src")
    dry = sort(d, "--dry-run", d + "/src", d + "/dst")
    check(tree(d + "/src") == before and not os.path.exists(d + "/dst"), "dry run changed something")
    real = sort(d)
    check(dry.rc == real.rc == 0 and dry.out == real.out and len(dry.out.splitlines()) == 6, (dry, real))


@test
def files_without_extension(d):
    shot(d + "/src/1/scan", "one")
    shot(d + "/src/2/scan", "two")
    done(sort(d), "moved 1/scan -> 2024/07/scan", "moved 2/scan -> 2024/07/scan-1")


@test
def one_problem_does_not_stop_the_rest(d):
    shot(d + "/src/a.jpg", "a", "2023-05-05 12:00:00")
    shot(d + "/src/b.jpg", "b", "2024-07-15 12:00:00")
    write(d + "/dst/2023", "a file where the year folder should go")
    r = sort(d)
    check(r.rc == 1 and r.err.strip() and r.out.splitlines() == ["moved b.jpg -> 2024/07/b.jpg"], r)
    check(tree(d + "/src") == {"a.jpg": b"a"} and tree(d + "/dst") == {"2023": b"a file where the year folder should go", "2024/07/b.jpg": b"b"})


@test
def unreadable_file_not_taken_for_duplicate(d):
    works(d)
    shot(d + "/src/x.jpg", "new picture")
    shot(d + "/dst/2024/07/x.jpg", "old picture")
    os.chmod(d + "/dst/2024/07/x.jpg", 0)
    r = sort(d)
    os.chmod(d + "/dst/2024/07/x.jpg", 0o644)
    vals = list(tree(d + "/src").values()) + list(tree(d + "/dst").values())
    check(sorted(vals) == [b"new picture", b"old picture"], (r, vals))


@test
def accents_and_spaces_in_names(d):
    n = "Été à la mer (1) 日本.jpg"
    shot(d + "/src/Mein Ordner/" + n, "x")
    done(sort(d), "moved Mein Ordner/%s -> 2024/07/%s" % (n, n))


@test
def folders_reached_through_a_link(d):
    # Like /tmp/pics on a Mac, where /tmp is itself a link.
    shot(d + "/real/pics/trip/a.jpg", "a")
    shot(d + "/real/pics/Sorted/2020/01/old.jpg", "old", "2021-05-05 12:00:00")
    os.symlink(d + "/real", d + "/alias")
    done(sort(d, d + "/alias/pics", d + "/alias/pics/Sorted"), "moved trip/a.jpg -> 2024/07/a.jpg")
    done(sort(d, d + "/alias/pics", d + "/real/pics/Sorted"))
    check(tree(d + "/real/pics") == {"Sorted/2024/07/a.jpg": b"a", "Sorted/2020/01/old.jpg": b"old"})


if __name__ == "__main__":
    main()
