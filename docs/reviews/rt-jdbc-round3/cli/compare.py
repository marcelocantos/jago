"""Compare the original jar and the built jago binary. Run in a private scratch project."""
import pathlib
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

jar, binary = map(lambda arg: str(pathlib.Path(arg).resolve()), sys.argv[1:])

def response(command):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    with tempfile.TemporaryFile() as log:
        proc = subprocess.Popen([*command, "--server.port=" + str(port)], stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 45
            while proc.poll() is None and time.monotonic() < deadline:
                try:
                    with urllib.request.urlopen(f"http://127.0.0.1:{port}/probe", timeout=2) as res:
                        return res.status, res.read()
                except urllib.error.HTTPError:
                    raise
                except OSError:
                    time.sleep(.1)
            log.seek(0)
            raise RuntimeError(log.read().decode(errors="replace")[-2000:])
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()

original = response(["java", "-jar", jar])
translated = response([binary])
print("JVM", original)
print("Go ", translated)
if original != translated:
    raise SystemExit(1)
