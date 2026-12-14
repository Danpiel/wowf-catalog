"""Keeps the catalog running on the newest commit of its GitHub branch, with no CI and no credentials.

Every WOWF_POLL seconds it asks GitHub for the branch's commit (the public smart-HTTP ref list, which has no API rate
limit). A new commit is downloaded as a tarball, its offline tests run (python3 -m wowf.selftest), and the new server
starts beside the running one on the same port (SO_REUSEPORT). Once the new server says it is ready, the old one gets
SIGTERM. A commit whose tests fail or whose server does not come up is left alone, and the old server keeps running.

Stock python:3.13-alpine, standard library only. Kubernetes mounts this file from a ConfigMap (deploy/apply.sh)."""

import io
import os
import re
import shutil
import signal
import subprocess
import sys
import tarfile
import time
import urllib.request

REPO = os.environ.get("WOWF_REPO", "Danpiel/wowf-catalog")
BRANCH = os.environ.get("WOWF_BRANCH", "main")
WORK = os.environ.get("WOWF_WORK", "/work")
PORT = os.environ.get("WOWF_PORT", "8080")
POLL = int(os.environ.get("WOWF_POLL", "120"))
READY_TIMEOUT = int(os.environ.get("WOWF_READY_TIMEOUT", "180"))
TEST_TIMEOUT = 300
UA = "wowf-launcher (+https://github.com/%s)" % REPO

RELEASES = os.path.join(WORK, "releases")
CACHE = os.path.join(WORK, "cache")


def log(msg):
    print("launcher: " + msg, flush=True)


def get(url, timeout=30):
    req = urllib.request.Request(url, headers={"User-Agent": UA})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()


def branch_commit(refs, branch):
    """The branch's commit in a smart-HTTP ref list: pkt-lines, each "<4 hex digits: length><sha> <ref>[\\0caps]\\n",
    with "0000" between sections."""
    want, i = ("refs/heads/" + branch).encode(), 0
    while i + 4 <= len(refs):
        try:
            n = int(refs[i:i + 4], 16)
        except ValueError:
            return None
        if n < 4:
            i += 4
            continue
        line = refs[i + 4:i + n].rstrip(b"\n").split(b"\x00")[0]
        i += n
        sha, _, ref = line.partition(b" ")
        if ref == want and re.fullmatch(rb"[0-9a-f]{40}|[0-9a-f]{64}", sha):
            return sha.decode()
    return None


def head_commit():
    """The branch's commit, from the ref list git itself reads (https://github.com/<repo>.git/info/refs)."""
    commit = branch_commit(get("https://github.com/%s.git/info/refs?service=git-upload-pack" % REPO), BRANCH)
    if not commit:
        raise RuntimeError("branch %s not found in %s" % (BRANCH, REPO))
    return commit


def fetch(commit):
    """Downloads and unpacks the commit into WORK/releases/<commit>; returns that folder."""
    dest = os.path.join(RELEASES, commit)
    if os.path.isdir(dest):
        return dest
    data = get("https://codeload.github.com/%s/tar.gz/%s" % (REPO, commit), timeout=120)
    tmp = dest + ".tmp"
    shutil.rmtree(tmp, ignore_errors=True)
    os.makedirs(tmp)
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
        tar.extractall(tmp, filter="data")
    tops = os.listdir(tmp)
    if len(tops) != 1:
        raise RuntimeError("unexpected tarball layout: %s" % tops)
    os.rename(os.path.join(tmp, tops[0]), dest)
    shutil.rmtree(tmp, ignore_errors=True)
    return dest


def env_for(commit, ready=None):
    env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1", PYTHONUNBUFFERED="1", WOWF_COMMIT=commit,
               WOWF_CACHE=CACHE, WOWF_PORT=PORT)
    env.pop("WOWF_READY_FILE", None)
    if ready:
        env["WOWF_READY_FILE"] = ready
    return env


def selftest(folder, commit):
    try:
        r = subprocess.run([sys.executable, "-m", "wowf.selftest"], cwd=folder, env=env_for(commit),
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=TEST_TIMEOUT)
    except subprocess.TimeoutExpired:
        log("tests of %s ran over %ds" % (commit[:12], TEST_TIMEOUT))
        return False
    if r.returncode != 0:
        log("tests of %s failed:\n%s" % (commit[:12], r.stdout.decode("utf-8", "replace")[-4000:]))
        return False
    return True


def stop(proc, grace=20):
    if proc is None or proc.poll() is not None:
        return
    proc.terminate()
    try:
        proc.wait(grace)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()


def start(folder, commit):
    """Starts the server from folder and waits until it is ready; returns the process, or None."""
    ready = os.path.join(WORK, "ready-%s-%d" % (commit[:12], time.time()))
    proc = subprocess.Popen([sys.executable, "-m", "wowf.server"], cwd=folder, env=env_for(commit, ready))
    deadline = time.time() + READY_TIMEOUT
    while time.time() < deadline:
        if os.path.exists(ready):
            os.remove(ready)
            return proc
        if proc.poll() is not None:
            log("server of %s exited with %s before it was ready" % (commit[:12], proc.returncode))
            return None
        time.sleep(0.5)
    log("server of %s was not ready in %ds" % (commit[:12], READY_TIMEOUT))
    stop(proc)
    return None


def prune(keep):
    for name in os.listdir(RELEASES):
        if name not in keep:
            shutil.rmtree(os.path.join(RELEASES, name), ignore_errors=True)


class Launcher:
    def __init__(self):
        self.proc = None
        self.commit = None
        self.folder = None
        self.bad = set()
        self.tries = {}
        self.stopping = False

    def deploy(self, commit):
        log("deploying %s" % commit[:12])
        try:
            folder = fetch(commit)
        except Exception as e:
            log("download of %s failed: %r" % (commit[:12], e))
            return
        if not selftest(folder, commit):
            self.bad.add(commit)
            shutil.rmtree(folder, ignore_errors=True)
            return
        proc = start(folder, commit)
        if proc is None:
            # (A fresh pod's first start also waits on GitHub, so a commit gets three tries before it is given up.)
            self.tries[commit] = self.tries.get(commit, 0) + 1
            if self.tries[commit] >= 3:
                self.bad.add(commit)
            return
        old = self.proc
        self.proc, self.commit, self.folder = proc, commit, folder
        stop(old)
        prune({commit})
        log("now running %s" % commit[:12])

    def check(self):
        if self.proc is not None and self.proc.poll() is not None:
            log("server of %s exited with %s; starting it again" % (self.commit[:12], self.proc.returncode))
            self.proc = start(self.folder, self.commit)
        try:
            commit = head_commit()
        except Exception as e:
            log("could not read %s@%s: %r" % (REPO, BRANCH, e))
            return
        if commit != self.commit and commit not in self.bad:
            self.deploy(commit)

    def run(self):
        os.makedirs(RELEASES, exist_ok=True)
        os.makedirs(CACHE, exist_ok=True)
        signal.signal(signal.SIGTERM, self.on_term)
        log("watching %s@%s every %ds" % (REPO, BRANCH, POLL))
        while not self.stopping:
            self.check()
            # Quick retries until a server runs, then the normal pace.
            wait = POLL if self.proc is not None else 15
            for _ in range(wait):
                if self.stopping:
                    break
                time.sleep(1)
        stop(self.proc)
        log("stopped")

    def on_term(self, *_):
        self.stopping = True


if __name__ == "__main__":
    Launcher().run()
