# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Boot the census jars on dedicated loopback ports. Compare fresh and frozen bean names."""
import contextlib
import hashlib
import os
import subprocess
import time
from pathlib import Path

from probe import BIN, ENV, RAW, ROOT, WORK, read, run, save

CENSUS = Path(os.environ["JAGO_INPUTS"])


@contextlib.contextmanager
def service(image, port, env=()):
    args = ["docker", "run", "-d", "--rm", "--label", "jago-review-gen2", "-p", f"127.0.0.1::{port}"]
    for e in env:
        args.extend(["-e", e])
    cid = run([*args, image]).stdout.strip()
    try:
        published = run(["docker", "port", cid, f"{port}/tcp"]).stdout.splitlines()[0].rsplit(":", 1)[1]
        yield cid, published
    finally:
        run(["docker", "rm", "-f", cid])


def wait_sql(cid, database, user):
    until = time.monotonic() + 180
    while time.monotonic() < until:
        status = run(["docker", "exec", cid, "pg_isready", "-h", "127.0.0.1", "-U", user, "-d", database],
                     check=False)
        if status.returncode == 0:
            return
        time.sleep(0.5)
    raise TimeoutError(database)


def measure(pilot, config, jar, args, env, committed):
    root = WORK / (pilot + "-live")
    root.mkdir(exist_ok=True)
    facts = root / "facts.json"
    run([BIN, "witness", "-work", root / "work", "-timeout", "45m", "-config", config, "-o", facts,
         jar, *args, "--server.port=0"], env=env, tag=pilot+"-live")
    f, old = read(facts), read(committed)
    report = run([BIN, "candidates", jar, facts], tag=pilot+"-live-candidates")
    (RAW / (pilot + "-live-candidates.json")).write_text(report.stdout)
    names, recorded = set(f["beans"]), set(old["beans"])
    save(RAW / (pilot + "-provenance.json"), {"jar": str(jar), "jar_sha256": hashlib.file_digest(jar.open("rb"), "sha256").hexdigest(),
         "new_jar_sha256": f["jar_sha256"], "committed_jar_sha256": old["jar_sha256"], "witness": len(names),
         "committed": len(recorded), "only_fresh": sorted(names-recorded), "only_committed": sorted(recorded-names),
         "active_profiles": f["active_profiles"], "reference_profiles": old["active_profiles"],
         "conditions": len(f["conditions"]), "recorded_conditions": len(old["conditions"])})
    bootlog = (root / "work/boot.log").read_text()
    (RAW / (pilot + "-ready.txt")).write_text("\n".join(line for line in bootlog.splitlines()
        if "Starting " in line or "Started " in line or "active:" in line)[-3000:] + "\n")


def petclinic(extra_variants=False):
    with service("postgres:18.3", 5432, ["POSTGRES_DB=petclinic", "POSTGRES_USER=petclinic",
                                        "POSTGRES_PASSWORD=petclinic"]) as (cid, port):
        wait_sql(cid, "petclinic", "petclinic")
        for file in ("schema.sql", "data.sql"):
            with (ROOT / "corpus/suites/spring-petclinic-rest" / file).open("rb") as f:
                subprocess.run(["docker", "exec", "-i", cid, "psql", "-v", "ON_ERROR_STOP=1", "-q", "-U", "petclinic",
                                "-d", "petclinic"], stdin=f, check=True, capture_output=True)
        if extra_variants:
            env = dict(ENV, POSTGRES_URL=f"jdbc:postgresql://127.0.0.1:{port}/petclinic", POSTGRES_USER="petclinic", POSTGRES_PASS="petclinic")
            jar = CENSUS / "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
            paths = []
            for name, arg in [("open-in-view-false", "--spring.jpa.open-in-view=false"), ("cache-simple", "--spring.cache.type=simple")]:
                facts = WORK / (name + ".json")
                run([BIN, "witness", "-work", WORK / (name+"-boot"), "-timeout", "45m", "-config", name, "-o", facts, jar,
                     "--spring.profiles.active=postgres,jdbc", "--spring.docker.compose.enabled=false",
                     "--spring.sql.init.mode=never", "--petclinic.security.enable=true", "--server.port=0", arg], env=env, tag=name)
                paths.append(facts)
            run([BIN, "wiringcheck", "-bin", WORK / "pet/bin/petclinic", "-o", RAW / "pet-extra-wiring.json",
                 ROOT / "pilots/petclinic-rest/jago.yaml", *paths], env=env, check=False, tag="extra-pet-wiring")
            return
        measure("petclinic", "reference", CENSUS / "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar",
                ["--spring.profiles.active=postgres,jdbc", "--spring.docker.compose.enabled=false",
                 "--spring.sql.init.mode=never", "--petclinic.security.enable=true"],
                dict(ENV, POSTGRES_URL=f"jdbc:postgresql://127.0.0.1:{port}/petclinic", POSTGRES_USER="petclinic",
                     POSTGRES_PASS="petclinic"), ROOT / "pilots/petclinic-rest/facts/reference.json")


def reitti():
    with service("imresamu/postgis:17-3.5-alpine", 5432, ["POSTGRES_DB=reittidb", "POSTGRES_USER=reitti",
                                                          "POSTGRES_PASSWORD=reitti"]) as (cid, pg), \
         service("redis:7-alpine", 6379) as (_, redis):
        wait_sql(cid, "reittidb", "reitti")
        jdk = os.environ["JAGO_JDK25"]
        measure("reitti", "default", CENSUS / "reitti/src/target/reitti-app.jar",
                [f"--spring.datasource.url=jdbc:postgresql://127.0.0.1:{pg}/reittidb", "--spring.datasource.username=reitti",
                 "--spring.datasource.password=reitti", "--spring.data.redis.host=127.0.0.1",
                 f"--spring.data.redis.port={redis}"], dict(ENV, JAVA_HOME=jdk, JAGO_JAVA_HOME=jdk),
                ROOT / "pilots/reitti/facts/default.json")

if __name__ == "__main__":
    import sys
    if sys.argv[2:] == ["extra"]:
        petclinic(extra_variants=True)
    else:
        petclinic()
        reitti()
