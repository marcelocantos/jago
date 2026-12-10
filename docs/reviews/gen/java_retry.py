#!/usr/bin/env python3
"""Retry the Java boots the startup matrix timed out, with a longer wait.

The matrix killed Java after 45s while the machine was busy. These three
boots are the ones whose bodies the comparison still needs.
"""

import json
import os
import signal
import socket
import subprocess
import time
import urllib.request
from pathlib import Path

JAVA = subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()
ROOT = Path(subprocess.check_output(["scratch-root"], text=True).strip())
JAR = ROOT / "jago-review-gen-t9/build/libs/reviewapp-1.0.jar"
PORT = 19119
OUT = Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/gen/java-retry.json")


def port_open():
    s = socket.socket()
    s.settimeout(0.3)
    try:
        s.connect(("127.0.0.1", PORT))
        return True
    except OSError:
        return False
    finally:
        s.close()


def run(name, extra, env_extra):
    log = ROOT / "jago-review-gen-t9/startup" / f"retry-{name}.log"
    env = os.environ.copy()
    env["JAVA_HOME"] = JAVA
    env.update(env_extra)
    cmd = ["java", "-jar", str(JAR), f"--server.port={PORT}", *extra]
    log.parent.mkdir(parents=True, exist_ok=True)
    logf = open(log, "w")
    proc = subprocess.Popen(cmd, cwd=log.parent, env=env, stdout=logf, stderr=subprocess.STDOUT, start_new_session=True)
    deadline = time.time() + 90
    up = False
    while time.time() < deadline:
        if proc.poll() is not None:
            break
        if port_open():
            up = True
            break
        time.sleep(0.25)
    row = {"up": up, "exit": proc.poll()}
    if up:
        with urllib.request.urlopen(f"http://127.0.0.1:{PORT}/ping", timeout=5) as resp:
            row["status"] = resp.status
            row["body"] = resp.read().decode()
            row["x_stamp"] = resp.headers.get("X-Stamp")
    try:
        os.killpg(proc.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        proc.wait(timeout=8)
    except subprocess.TimeoutExpired:
        os.killpg(proc.pid, signal.SIGKILL)
        proc.wait(timeout=5)
    logf.close()
    for _ in range(40):
        if not port_open():
            break
        time.sleep(0.25)
    text = log.read_text(errors="replace")
    row["started"] = "Started ReviewApplication" in text
    row["log_tail"] = "\n".join(text.splitlines()[-8:])
    print(name, row["up"], row.get("body"), row.get("x_stamp"), flush=True)
    return row


def main():
    cases = {
        "baseline": run("baseline", [], {}),
        "greeting-nope": run("greeting-nope", ["--review.greeting=nope"], {}),
        "quiet-true": run("quiet-true", [], {"REVIEW_QUIET": "true"}),
    }
    OUT.write_text(json.dumps(cases, indent=2) + "\n")
    print("WROTE", OUT)


if __name__ == "__main__":
    main()
