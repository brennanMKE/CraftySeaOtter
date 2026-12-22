#!/usr/bin/env python3
"""Hidden tests for maskrun. Usage: python3 maskrun.py <path to built binary>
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

ENVFILE = "# payment\nAPI_KEY=sk-3f9a=77\n\nDB_PASSWORD='pa ss#word'\nexport TOKEN=\"abc123\"\nDEBUG=1\n"


def args_for(d, cmd, env=ENVFILE):
    return ["--secrets", write(d + "/secrets.env", env), "--"] + cmd


def mr(d, script, env=ENVFILE, outer=None, **kw):
    """script is a shell script, or a list: a command with arguments"""
    return run(args_for(d, ["/bin/sh", "-c", script] if isinstance(script, str) else script, env), d, env=outer, **kw)


def py(d, code):
    return [sys.executable, "-u", write(d + "/prog.py", code)]


@test
def variables_reach_command(d):
    r = mr(d, 'printf %s "$API_KEY|$DB_PASSWORD|$TOKEN|$DEBUG|$HERE" > got', outer={"HERE": "h", "TOKEN": "outside"})
    check(r.rc == 0 and read(d + "/got") == b"sk-3f9a=77|pa ss#word|abc123|1|h", (r, read(d + "/got")))


@test
def secrets_hidden_in_output(d):
    r = mr(d, 'echo "key $API_KEY, again $API_KEY."; echo "pw=$DB_PASSWORD" >&2; echo plain 1')
    check(r.rc == 0 and r.out == "key ***, again ***.\nplain 1\n" and r.err == "pw=***\n", r)


@test
def exit_code_passed_on(d):
    check(mr(d, "exit 7").rc == 7 and mr(d, "true").rc == 0)


@test
def ended_by_signal(d):
    check(mr(d, "kill -9 $$").rc == 137 and mr(d, "kill -TERM $$").rc == 143)


@test
def arguments_untouched_and_path_searched(d):
    a = ["two words", "$HOME", "*", "a;b", "", "it's \"q\"", "--secrets", "--"]
    r = mr(d, ["printf", "[%s]\n"] + a)
    check(r.rc == 0 and r.out == "".join("[%s]\n" % x for x in a), r)


@test
def standard_input_passed_on(d):
    r = mr(d, "cat; echo end", input="line one\nmy abc123 x\n")
    check(r.out == "line one\nmy *** x\nend\n", r)


@test
def unknown_command_is_127(d):
    r = mr(d, ["no-such-command-xyz"])
    check(r.rc == 127 and r.err.strip() and not r.out, r)


@test
def bad_secrets_file_is_125(d):
    r = run(["--secrets", d + "/none.env", "--", "/usr/bin/touch", "ran"], d)
    check(r.rc == 125 and r.err.strip(), r)
    r = mr(d, ["/usr/bin/touch", "ran"], env="A=fine\n# x\nsk-live-0123456789\n")
    check(r.rc == 125 and "3" in r.err and not os.path.exists(d + "/ran"), r)


@test
def message_about_bad_line_does_not_show_it(d):
    r = mr(d, ["/usr/bin/touch", "ran"], env="A=fine\nsk-live-0123456789\n")
    check(r.rc == 125 and r.err.strip() and "sk-live" not in r.err + r.out, r)


@test
def secret_printed_in_pieces_hidden(d):
    code = "import sys,time\nfor c in 'x sk-3f9a=77 y':\n  sys.stdout.write(c); sys.stdout.flush(); time.sleep(.03)\n"
    r = mr(d, py(d, code))
    check(r.out == "x *** y", r)
    r = mr(d, py(d, "import os,time\nos.write(1,b'one abc'); time.sleep(.4); os.write(1,b'123 two\\n')\nos.write(2,b'pa ss'); time.sleep(.4); os.write(2,b'#word')\n"))
    check(r.out == "one *** two\n" and r.err == "***", r)


@test
def secrets_hidden_anywhere_in_long_output(d):
    # Whatever block size is used for reading, some of these secrets lie across the edge of a block.
    code = "import sys\nfor i in range(40000): sys.stdout.write('%d:' % i + 'x' * (i % 13) + 'abc123' + '\\n')\n"
    r = mr(d, py(d, code), timeout=20)
    want = "".join("%d:" % i + "x" * (i % 13) + "***\n" for i in range(40000))
    check(r.rc == 0 and "abc123" not in r.out, "secret shown")
    check(r.out == want, "output differs")


@test
def longer_secret_containing_shorter(d):
    e = "SHORT=token\nLONG=token-9876\nINNER=876-z\n"
    r = mr(d, 'echo "$LONG"; echo "$SHORT"; echo "a${SHORT}b"', env=e)
    check(r.out == "***\n***\na***b\n", r)
    r = mr(d, py(d, "import os,time\nos.write(1,b'token'); time.sleep(.4); os.write(1,b'-9876\\n')\n"), env=e)
    check("9876" not in r.out and r.out.startswith("***"), r)


@test
def almost_a_secret_comes_through(d):
    r = mr(d, "printf 'abc12 abcabc123 ababc12'; printf 'pa ss' >&2")
    check(r.out == "abc12 abc*** ababc12" and r.err == "pa ss", r)


@test
def empty_and_short_values_not_hidden(d):
    r = mr(d, "echo 'on 1 off'", env="EMPTY=\nQUOTED=\"\"\nONE=1\nFLAG=on\n")
    check(r.rc == 0 and r.out == "on 1 off\n", r)


@test
def binary_output_unchanged(d):
    data = bytes(range(256)) * 500 + b"\xff\xfeabc123\x00\xc3" + b"\r\n\xe2\x82"
    write(d + "/data", data)
    r = mr(d, "cat data; cat data >&2")
    want = data.replace(b"abc123", b"***")
    check(r.outb == want and r.errb == want, (len(r.outb), len(want)))


@test
def secret_with_accents_hidden(d):
    r = mr(d, 'echo "<$PW>"', env="PW=pässwörd€🔑\n")
    check(r.out == "<***>\n", r)


@test
def much_output_on_both_streams(d):
    code = ("import sys,threading\n"
            "def w(s,c):\n  for _ in range(100): s.write(c*50000)\n  s.flush()\n"
            "w(sys.stderr,'e'); w(sys.stdout,'o'); w(sys.stderr,'E')\n")
    r = mr(d, py(d, code), timeout=20)
    check(r.rc == 0 and r.out == "o" * 5000000 and r.err == "e" * 5000000 + "E" * 5000000, (r.rc, len(r.out), len(r.err)))


@test
def output_appears_at_once(d):
    p = spawn(args_for(d, ["/bin/sh", "-c", "printf 'first\\nContinue? '; sleep 6; echo late"]), d)
    t, got = time.time(), b""
    os.set_blocking(p.stdout.fileno(), False)
    while time.time() - t < 3.5 and got != b"first\nContinue? ":
        got += p.stdout.read() or b""
        time.sleep(0.05)
    killpg(p)
    check(got == b"first\nContinue? ", got)


@test
def question_and_answer(d):
    p = spawn(args_for(d, ["/bin/sh", "-c", "printf 'Name? '; read n; echo \"hi $n\""]), d, stdin=subprocess.PIPE)
    got = b""
    os.set_blocking(p.stdout.fileno(), False)
    t = time.time()
    while time.time() - t < 5 and b"Name? " not in got:
        got += p.stdout.read() or b""
        time.sleep(0.05)
    check(got == b"Name? ", got)
    os.set_blocking(p.stdout.fileno(), True)
    out, _ = p.communicate(b"Ann\n", timeout=5)
    check(out == b"hi Ann\n" and p.returncode == 0, out)


@test
def signals_passed_on(d):
    for sig, name in ((signal.SIGTERM, "TERM"), (signal.SIGINT, "INT")):
        code = ("import os,signal,sys,time\n"
                "def h(*a):\n  print('cleaning up'); open('done%d','w').close(); sys.exit(5)\n"
                "signal.signal(%d,h); print('ready')\nwhile True: time.sleep(.05)\n") % (sig, sig)
        p = spawn(args_for(d, py(d, code)), d)
        check(p.stdout.readline() == b"ready\n")
        p.send_signal(sig)  # to maskrun only
        out, _ = p.communicate(timeout=6)
        check(out == b"cleaning up\n" and p.returncode == 5 and os.path.exists(d + "/done%d" % sig), (name, out, p.returncode))


if __name__ == "__main__":
    main()
