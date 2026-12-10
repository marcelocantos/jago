# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Read the original JVM and the emitted binary over loopback, each in its own process."""
import socket
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

from probe import ENV, JAVA, JAR, RAW, WORK, save


def serve(name, command, *, args=(), env=None, paths=("/ping",), files=None):
    cwd = WORK / ("http-" + name)
    cwd.mkdir(exist_ok=True)
    for filename, content in (files or {}).items():
        (cwd / filename).write_text(content)
    with socket.socket() as lease:
        lease.bind(("127.0.0.1", 0))
        port = lease.getsockname()[1]
    argv = list(map(str, command)) + ["--server.address=127.0.0.1", f"--server.port={port}", *args]
    row = dict(command=argv, environment=env or {}, files=files or {}, http={})
    log = cwd / "process.log"
    with log.open("w") as stream:
        proc = subprocess.Popen(argv, cwd=cwd, env=dict(ENV, **(env or {})), stdout=stream, stderr=stream)
        try:
            until = time.monotonic() + 600
            while proc.poll() is None:
                try:
                    with socket.create_connection(("127.0.0.1", port), timeout=0.3):
                        break
                except OSError:
                    if time.monotonic() > until:
                        raise TimeoutError(name)
                    time.sleep(0.15)
            row["exit_before_request"] = proc.poll()
            if proc.poll() is None:
                for path in paths:
                    try:
                        resp = urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=45)
                    except urllib.error.HTTPError as err:
                        resp = err
                    with resp:
                        row["http"][path] = {"status": resp.status, "body": resp.read().decode(),
                                             "registrar": resp.headers.get("X-Stamp"),
                                             "mvc": resp.headers.get("X-Review-Mvc")}
        finally:
            if proc.poll() is None:
                proc.terminate()
            try:
                proc.wait(timeout=20)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
    row["messages"] = [line for line in log.read_text().splitlines()
                       if "refusing" in line or "PROVISIONAL" in line or "FAILED" in line]
    save(RAW / ("http-" + name + ".json"), row)
    print(name, row["http"], row["messages"], flush=True)
    return row


def java(jar):
    return [Path(JAVA) / "bin/java", "-jar", jar]


def matrix():
    for name, args, env, files in [
        ("reference", [], {}, {}),
        ("unknown", ["--review.not-a-key=1"], {}, {}),
        ("relaxed", [], {"REVIEW_GREETING": "FromEnv"}, {}),
        ("profile", ["--spring.profiles.active=extra"], {}, {}),
        ("arg", ["--review.greeting=FromArg"], {}, {}),
        ("precedence", ["--spring.profiles.active=extra", "--review.greeting=FromArg"],
         {"REVIEW_GREETING": "FromEnv"}, {"application.properties": "review.greeting=FromFile\n"}),
        ("file", [], {}, {"application.properties": "review.greeting=FromFile\n"}),
        ("outside", ["--review.greeting=nope"], {}, {}),
        ("inactive", ["--spring.profiles.active=hidden"], {}, {}),
        ("quiet", [], {"REVIEW_QUIET": "true"}, {}),
    ]:
        for runtime, cmd in [("java", java(JAR)), ("go", [WORK / "provisional/out/bin/review"])]:
            serve(name + "-" + runtime, cmd, args=args, env=env, files=files)
    for name, args, env in [("single-outside", ["--review.greeting=nope"], {}),
                            ("single-env", [], {"REVIEW_GREETING": "FromEnv"})]:
        serve(name, [WORK / "single-point/out/bin/review"], args=args, env=env)


if __name__ == "__main__":
    matrix()
