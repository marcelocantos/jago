#!/bin/bash
# Isolated rerun of the existing rt/security path-pattern and encoder
# differentials, then a startup-only Boot 4.2 adv-method chain witness.
# No request replay, no credentials, no sessions. Does not write into
# the product tree.
set -u

TASK=/Volumes/Storage/worktrees/jago-security-resume-run
WT=/Volumes/Storage/worktrees/jago-security-resume
OUT=$TASK/out
mkdir -p "$OUT" "$TASK/tmp" "$TASK/gocache" "$TASK/gradle"

export PATH="$TASK/bin:$PATH"
export GOWORK=off
export GOCACHE=$TASK/gocache
export GOTMPDIR=$TASK/tmp
export TMPDIR=$TASK/tmp
export GRADLE_USER_HOME=$TASK/gradle
export GRADLE_RO_DEP_CACHE=$HOME/.gradle/caches
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export JAGO_JAVA_HOME="$JAVA_HOME"
export GOMAXPROCS=2

stop_pid() {
    pid=$1
    if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
        return
    fi
    kill "$pid" 2>/dev/null || true
    i=0
    while kill -0 "$pid" 2>/dev/null && [ "$i" -lt 10 ]; do
        sleep 1
        i=$((i + 1))
    done
    if kill -0 "$pid" 2>/dev/null; then
        kill -9 "$pid" 2>/dev/null || true
    fi
}
cleanup() {
    if [ -f "$OUT/adv-method.pid" ]; then
        stop_pid "$(cat "$OUT/adv-method.pid")"
    fi
    if [ -n "${GRADLE_USER_HOME:-}" ]; then
        gradle --stop >"$OUT/gradle-stop.txt" 2>&1 || true
    fi
}
trap cleanup EXIT

{
    echo "date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "tree=$(git -C "$WT" rev-parse HEAD)"
    echo "go=$(go version)"
    echo "java_home=$JAVA_HOME"
    "$JAVA_HOME/bin/java" -version
    echo "scratch-root=$(scratch-root)"
    echo "gomaxprocs=$GOMAXPROCS"
} >"$OUT/versions.txt" 2>&1
echo "versions written"
cat "$OUT/versions.txt"

cd "$WT"
echo "BEGIN compile $(date -u +%H:%M:%S)"
set +e
go test -c -o "$OUT/security.test" ./rt/security >"$OUT/compile.log" 2>&1
compile_ec=$?
set -e
echo "$compile_ec" >"$OUT/compile.exit"
echo "END compile exit=$compile_ec"
if [ "$compile_ec" -ne 0 ]; then
    tail -40 "$OUT/compile.log"
fi

overall=0
run_test() {
    name=$1
    shift
    echo "BEGIN $name $(date -u +%H:%M:%S)"
    if [ "$compile_ec" -ne 0 ]; then
        echo "skipped: compile failed" | tee "$OUT/$name.log"
        echo 2 >"$OUT/$name.exit"
        overall=1
        return
    fi
    set +e
    (cd "$WT/rt/security" && "$@") >"$OUT/$name.log" 2>&1
    ec=$?
    set -e
    echo "$ec" >"$OUT/$name.exit"
    # The summary lines are the test's own tally, not every pair.
    grep -E '^(--- |    --- |FAIL|PASS|ok  )|Boot |security.test' "$OUT/$name.log" >"$OUT/$name.summary" || true
    echo "END $name exit=$ec"
    cat "$OUT/$name.summary"
    if [ "$ec" -ne 0 ]; then
        overall=1
    fi
}

run_test path-424242 \
    env JAGO_SECURITY_DIFF_SEED=424242 "$OUT/security.test" \
    -test.count=1 -test.timeout 45m -test.v -test.run '^TestPathPatternDifferential$'

run_test path-20261211 \
    env JAGO_SECURITY_DIFF_SEED=20261211 "$OUT/security.test" \
    -test.count=1 -test.timeout 45m -test.v -test.run '^TestPathPatternDifferential$'

run_test encoder-20261211 \
    env JAGO_SECURITY_DIFF_SEED=20261211 "$OUT/security.test" \
    -test.count=1 -test.timeout 90m -test.v -test.run '^TestPasswordEncoderDifferential$'

echo "BEGIN witness $(date -u +%H:%M:%S)"
python3 - <<'PY'
import glob, os, pathlib, re, socket, subprocess, time, hashlib

task = pathlib.Path("/Volumes/Storage/worktrees/jago-security-resume-run")
wt = pathlib.Path("/Volumes/Storage/worktrees/jago-security-resume")
out = task / "out"
java_home = os.environ["JAVA_HOME"]
scratch = subprocess.check_output(["scratch-root"], text=True).strip()
build = pathlib.Path(scratch) / "jago-security-rec" / "boot-4.2"
lib = build / "install" / "recorder" / "lib"
recorder = wt / "rt/security/testdata/recorder"
if not lib.is_dir():
    cmd = [
        "gradle", "-q", "--console=plain", "installDist",
        "-PbootVersion=4.2.0", f"-PrecorderBuildDir={build}",
        "--project-cache-dir", str(pathlib.Path(scratch) / "jago-security-rec" / "gradle-cache-4.2"),
    ]
    log = out / "witness-gradle.log"
    with log.open("w") as fh:
        p = subprocess.run(cmd, cwd=recorder, stdout=fh, stderr=subprocess.STDOUT)
    (out / "witness-gradle.exit").write_text(str(p.returncode) + "\n")
    if p.returncode != 0:
        raise SystemExit(f"gradle installDist failed: {p.returncode}")

jars = sorted(p.name for p in lib.glob("*.jar"))
(out / "boot-4.2-jars.txt").write_text("\n".join(jars) + "\n")

s = socket.socket()
s.bind(("127.0.0.1", 0))
port = s.getsockname()[1]
s.close()
(out / "adv-method.port").write_text(str(port) + "\n")

log_path = out / "adv-method-boot.log"
logf = log_path.open("w")
cmd = [
    str(pathlib.Path(java_home) / "bin" / "java"),
    "-Duser.timezone=UTC", "-Dfile.encoding=UTF-8",
    "-cp", str(lib) + "/*", "adv.AdvApp",
    "--spring.profiles.active=adv-method",
    f"--server.port={port}", "--server.address=127.0.0.1",
    "--logging.level.org.springframework.security.web.DefaultSecurityFilterChain=DEBUG",
]
proc = subprocess.Popen(cmd, stdout=logf, stderr=subprocess.STDOUT)
(out / "adv-method.pid").write_text(str(proc.pid) + "\n")
print(f"java pid={proc.pid} port={port}", flush=True)
state = "timeout"
deadline = time.time() + 180
while time.time() < deadline:
    if proc.poll() is not None:
        state = f"exited:{proc.returncode}"
        break
    text = log_path.read_text(errors="replace")
    if "Will secure " in text and ("Started AdvApp" in text or "Tomcat started" in text):
        state = "ready"
        break
    if "APPLICATION FAILED TO START" in text:
        state = "failed-to-start"
        break
    time.sleep(1)
(out / "adv-method.state").write_text(state + "\n")
print(f"state={state}", flush=True)
if proc.poll() is None:
    proc.terminate()
    try:
        proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait(timeout=10)
logf.close()

text = log_path.read_text(errors="replace")
chains = []
matchers = []
for line in text.splitlines():
    if " with filters: " not in line or "Will secure " not in line:
        continue
    before, filters = line.split(" with filters: ", 1)
    _, matcher = before.split("Will secure ", 1)
    # Drop a logging prefix before the matcher if the line is
    # "DEBUG ... Will secure AnyRequestMatcher with filters: ..."
    matcher = matcher.strip()
    chains.append(" ".join(filters.strip().split(", ")))
    matchers.append(matcher)
(out / "adv-method.chains.txt").write_text(("\n".join(chains) + ("\n" if chains else "")))
(out / "adv-method.matchers.txt").write_text(("\n".join(matchers) + ("\n" if matchers else "")))
print(f"chains={len(chains)}", flush=True)

pack = (wt / "rt/security/testdata/fixtures/boot-4.2/adv-method.chains.txt").read_bytes()
fresh = (out / "adv-method.chains.txt").read_bytes()
(out / "adv-method-vs-pack.txt").write_text(
    "pack_bytes=%d fresh_bytes=%d identical=%s\n" % (len(pack), len(fresh), pack == fresh)
)
if pack != fresh:
    import difflib
    diff = "".join(difflib.unified_diff(
        pack.decode().splitlines(True), fresh.decode().splitlines(True),
        fromfile="pack/boot-4.2/adv-method.chains.txt",
        tofile="fresh/adv-method.chains.txt",
    ))
    (out / "adv-method-vs-pack.diff").write_text(diff)

def sha(b):
    return hashlib.sha256(b).hexdigest()
(out / "adv-method.sha256").write_text(
    f"fresh {sha(fresh)}  adv-method.chains.txt\npack {sha(pack)}  pack boot-4.2\n"
)

# Frozen review recording, read only.
import tarfile
tar_path = wt / "docs/reviews/rt-security-round2/recordings.tar.gz"
with tarfile.open(tar_path) as tf:
    frozen = tf.extractfile("spring/boot-4.2/adv-method.chains.txt").read()
    matrix = tf.extractfile("spring/boot-4.2/review-matrix.chains.txt").read().decode()
(out / "frozen-adv-method-4.2.bytes").write_text(str(len(frozen)) + "\n")
lines = [ln for ln in matrix.splitlines() if ln]
nonce = sum(1 for ln in lines if "ContentSecurityPolicyNonceGeneratingFilter" in ln)
uniq = sorted(set(lines))
(out / "frozen-review-matrix-4.2.txt").write_text(
    f"lines={len(lines)} nonce_lines={nonce} distinct={len(uniq)}\n" + "\n".join(uniq) + "\n"
)

# What the fixture source configures. Not a boot.
src = (wt / "docs/reviews/rt-security-round2/ReviewChains.java").read_text()
csp_methods = re.findall(r"SecurityFilterChain (\w+)\(HttpSecurity.*?header, \"csp\"\)", src, re.S)
# The switch is the configuration. Quote it by line.
src_lines = src.splitlines()
quoted = []
for i, ln in enumerate(src_lines, 1):
    if "contentSecurityPolicy" in ln or "policyDirectives" in ln or "Nonce" in ln or '"csp"' in ln:
        quoted.append(f"{i}:{ln}")
(out / "review-matrix-csp-source.txt").write_text("\n".join(quoted) + "\n")

# Library reading: where Spring Security 7.2 mentions the nonce filter.
config_jars = list(lib.glob("spring-security-config-*.jar"))
web_jars = list(lib.glob("spring-security-web-*.jar"))
(out / "security-jars.txt").write_text(
    "\n".join(str(p.name) for p in config_jars + web_jars) + "\n"
)
if config_jars:
    javap = subprocess.run(
        [str(pathlib.Path(java_home) / "bin" / "javap"), "-classpath", str(config_jars[0]),
         "-p", "-c", "org.springframework.security.config.annotation.web.configurers.HeadersConfigurer"],
        capture_output=True, text=True,
    )
    (out / "headers-javap.exit").write_text(str(javap.returncode) + "\n")
    body = javap.stdout if javap.returncode == 0 else javap.stderr
    rows = body.splitlines()
    keep = []
    for i, ln in enumerate(rows):
        if "Nonce" in ln or "nonce" in ln:
            keep.extend(rows[max(0, i - 8):i + 12])
            keep.append("---")
    # Deduplicate overlapping windows by writing in order and dropping exact repeats of the join.
    (out / "headers-nonce-javap.txt").write_text("\n".join(keep) + "\n")
    print(f"javap_nonce_windows={body.count('Nonce')}", flush=True)
PY
witness_ec=$?
echo "$witness_ec" >"$OUT/witness.exit"
echo "END witness exit=$witness_ec"
if [ "$witness_ec" -ne 0 ]; then
    overall=1
    tail -30 "$OUT/adv-method-boot.log" 2>/dev/null || true
fi

echo "$overall" >"$OUT/overall.exit"
echo "OVERALL $overall"
exit "$overall"
