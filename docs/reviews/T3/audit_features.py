#!/usr/bin/env python3
"""Audit feature booleans, Boot major version, JDK, Kotlin files, and class counts of cloned services."""
import os
import re
import subprocess
import yaml

REPO_ROOT = "/Users/marcelo/work/github.com/marcelocantos/jago"
SCRATCH = subprocess.check_output(["scratch-root"], text=True).strip()
BASE = os.path.join(SCRATCH, "jago-review-t3-work")

with open(os.path.join(REPO_ROOT, "corpus/corpus.yaml")) as f:
    corpus = {s["name"]: s for s in yaml.safe_load(f)["services"]}

targets = [
    ("spring-petclinic-rest", "spring-petclinic-rest", ["src/main/java"], ["pom.xml"]),
    ("spring-petclinic", "spring-petclinic", ["src/main/java"], ["pom.xml"]),
    ("piggymetrics", "piggymetrics", ["notification-service/src/main/java"], ["pom.xml", "notification-service/pom.xml"]),
    ("xxl-job", "xxl-job", ["xxl-job-admin/src/main/java"], ["pom.xml", "xxl-job-admin/pom.xml"]),
    ("novel", "novel", ["src/main/java"], ["pom.xml"]),
    ("newbee-mall", "newbee-mall", ["src/main/java"], ["pom.xml"]),
    ("eladmin", "eladmin", [
        "eladmin/eladmin-system/src/main/java",
        "eladmin/eladmin-common/src/main/java",
        "eladmin/eladmin-logging/src/main/java",
        "eladmin/eladmin-tools/src/main/java",
        "eladmin/eladmin-generator/src/main/java",
    ], ["eladmin/pom.xml", "eladmin/eladmin-system/pom.xml"]),
    ("litemall", "litemall", [
        "litemall-all/src/main/java",
        "litemall-admin-api/src/main/java",
        "litemall-wx-api/src/main/java",
        "litemall-db/src/main/java",
        "litemall-core/src/main/java",
    ], ["pom.xml", "litemall-all/pom.xml", "litemall-admin-api/pom.xml", "litemall-wx-api/pom.xml", "litemall-db/pom.xml"]),
    ("kkfileview", "kkfileview", ["server/src/main/java"], ["pom.xml", "server/pom.xml"]),
]

PATTERNS = {
    "mvc": re.compile(r"@(RestController|Controller|RequestMapping|GetMapping|PostMapping|PutMapping|DeleteMapping)\b"),
    "jdbc": re.compile(r"\b(JdbcTemplate|NamedParameterJdbcTemplate|JdbcClient|SimpleJdbcInsert|SimpleJdbcCall)\b|org\.springframework\.data\.jdbc"),
    "jpa_writes": re.compile(r"(JpaRepository|CrudRepository|EntityManager|@Entity\b|jakarta\.persistence|javax\.persistence)"),
    "security": re.compile(r"(org\.springframework\.security|SecurityFilterChain|WebSecurityConfigurerAdapter|@EnableWebSecurity|@EnableGlobalMethodSecurity|@EnableMethodSecurity|@PreAuthorize|ResourceServerConfigurerAdapter)"),
    "messaging": re.compile(r"(org\.springframework\.amqp|org\.springframework\.kafka|org\.springframework\.jms|@RabbitListener|@KafkaListener|@JmsListener|RabbitTemplate|AmqpTemplate|KafkaTemplate|JmsTemplate|@EnableBinding|@StreamListener)"),
}

for name, dirname, src_roots, poms in targets:
    s = corpus[name]
    root = os.path.join(BASE, dirname)
    print(f"\n================ {name} (held_out={s['held_out']}) ================")
    print(f"  Declared: boot_major={s['boot_major']}, jdk={s['jdk']}, features={s['features']}")

    # Inspect POMs for spring-boot version, java version, starters
    for p in poms:
        pp = os.path.join(root, p)
        if not os.path.exists(pp):
            print(f"  POM missing: {p}")
            continue
        txt = open(pp, errors="replace").read()
        boot_matches = re.findall(r"<artifactId>spring-boot-(?:starter-parent|dependencies)</artifactId>\s*<version>([^<]+)</version>", txt)
        boot_props = re.findall(r"<spring-boot\.version>([^<]+)</spring-boot\.version>", txt)
        java_ver = re.findall(r"<(?:java\.version|maven\.compiler\.(?:source|target|release))>([^<]+)</", txt)
        starters = sorted(set(re.findall(r"<artifactId>(spring-boot-starter-[a-z0-9-]+|spring-cloud-starter-[a-z0-9-]+|spring-security-[a-z0-9-]+|spring-jdbc|spring-data-jpa|mybatis[^<]*|shiro[^<]*|sa-token[^<]*)</artifactId>", txt)))
        print(f"  POM {p}: boot={boot_matches or boot_props}, java={java_ver}, starters={starters}")

    # Walk source roots
    java_files = 0
    kt_files = 0
    hits = {k: [] for k in PATTERNS}
    for sr in src_roots:
        sr_path = os.path.join(root, sr)
        if not os.path.exists(sr_path):
            print(f"  [WARN] missing source root: {sr}")
            continue
        for dp, _, fns in os.walk(sr_path):
            for fn in fns:
                fp = os.path.join(dp, fn)
                rel = os.path.relpath(fp, root)
                if fn.endswith(".kt"):
                    kt_files += 1
                if fn.endswith(".java"):
                    java_files += 1
                    txt = open(fp, errors="replace").read()
                    for k, pat in PATTERNS.items():
                        if pat.search(txt):
                            hits[k].append(rel)
    print(f"  Source files: java={java_files}, kotlin={kt_files}")
    for k, files in hits.items():
        decl = s["features"][k]
        sample = files[:4] if not s["held_out"] else [f"<{len(files)} file(s)>"]
        flag = ""
        if (len(files) > 0) != decl:
            flag = "  <-- CHECK MISMATCH"
        print(f"  {k:<12}: decl={str(decl):<5} hits={len(files):3d} sample={sample}{flag}")
