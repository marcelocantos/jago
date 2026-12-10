"""Run from the review directory. Pass a PostgreSQL host:port, JDK classpath and Go test executable."""
import concurrent.futures
import os
import subprocess
import sys

host, cp, go_probe = sys.argv[1:]
# name, observable, milliseconds before observation, extra command-line properties
cases = [
    ("minimum-idle", "count", 2500, ["spring.datasource.hikari.minimum-idle=2"]),
    ("idle-timeout", "token", 45000, ["spring.datasource.hikari.minimum-idle=0", "spring.datasource.hikari.idle-timeout=10000"]),
    ("max-lifetime", "token", 34000, ["spring.datasource.hikari.max-lifetime=30000"]),
    ("keepalive-time", "token", 34000, ["spring.datasource.hikari.keepalive-time=30000"]),
    ("control-idle", "token", 45000, ["spring.datasource.hikari.minimum-idle=0"]),
    ("control-lifetime", "token", 34000, []),
    ("control-count", "count", 2500, ["spring.datasource.hikari.minimum-idle=0"]),
    ("baseline", "scalar", 0, []),
    ("control-pool-name", "pool-name", 0, ["spring.datasource.hikari.connection-timeout=350"]),
    ("datasource-name-timeout", "pool-name", 0, ["spring.datasource.hikari.connection-timeout=350", "spring.datasource.name=daily"]),
    ("relaxed", "count", 2500, ["spring.datasource.hikari.minimumIdle=2"]),
    ("environment", "count", 2500, []),
    ("env-driver", "name", 0, []),
]
for key, value in [
    ("spring.datasource.name", "daily"),
    ("spring.datasource.generate-unique-name", "false"),
    ("spring.datasource.hikari.leak-detection-threshold", "3000"),
    ("spring.datasource.hikari.login-timeout", "7"),
    ("spring.sql.init.schema-locations", "optional:file:absent-review.sql"),
    ("spring.sql.init.data-locations", "optional:file:absent-review-data.sql"),
    ("spring.sql.init.encoding", "UTF-16"),
    ("spring.sql.init.continue-on-error", "true"),
    ("spring.sql.init.separator", ";;"),
    ("spring.datasource.tomcat.max-active", "11"),
    ("spring.datasource.dbcp2.max-total", "11"),
    ("spring.jpa.show-sql", "true"),
]:
    cases.append((key, "scalar", 0, [key + "=" + value]))

def run(case):
    name, mode, delay, props = case
    values = []
    for side in ("java", "go"):
        # Separate session namespaces allow different trials to overlap.
        label = "audit." + side + "." + name
        url = "jdbc:postgresql://" + host + "/postgres"
        if name != "env-driver":
            url += "?ApplicationName=" + label
        args = ["--spring.datasource.url=" + url,
                "--spring.datasource.username=postgres", "--spring.datasource.password=fixture",
                "--spring.datasource.hikari.maximum-pool-size=" + ("3" if mode == "count" else "1")]
        args.extend("--" + prop for prop in props)
        env = dict(os.environ, R3_MODE=mode, R3_WAIT=str(delay))
        if name == "environment":
            env["SPRING_DATASOURCE_HIKARI_MINIMUMIDLE"] = "2"
        if name == "env-driver":
            env["SPRING_DATASOURCE_HIKARI_DATASOURCEPROPERTIES_APPLICATIONNAME"] = "review-direct"
        command = ["java", "-cp", cp, "audit.ConfigProbe"] if side == "java" else [
            go_probe, "-test.run=^TestConfigProbe$", "-test.v", "--"]
        p = subprocess.run(command + args, env=env, text=True, stdout=subprocess.PIPE,
                           stderr=subprocess.STDOUT, timeout=125)
        lines = [line.removeprefix("@@result ") for line in p.stdout.splitlines() if line.startswith("@@result ")]
        values.append(lines[0] if p.returncode == 0 and len(lines) == 1 else "ERROR " + p.stdout[-1700:])
    return (name, *values)

with concurrent.futures.ThreadPoolExecutor(max_workers=5) as executor:
    futures = [executor.submit(run, case) for case in cases if not os.environ.get("R3_ONLY") or os.environ["R3_ONLY"] == case[0]]
    for f in concurrent.futures.as_completed(futures):
        print(*f.result(), sep="\t", flush=True)
