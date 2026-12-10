#!/usr/bin/env python3
"""Inspect cloned GitHub candidates against selection-rule.md JDBC-write candidate definition."""
import hashlib
import os
import re
import subprocess

SCRATCH = subprocess.check_output(["scratch-root"], text=True).strip()
CDIR = os.path.join(SCRATCH, "jago-review-t3-candidates")

REPOS = [
    ("reitti", "dedicatedcode/reitti", 2739),
    ("alf.io", "alfio-event/alf.io", 1635),
    ("WebAPI", "OHDSI/WebAPI", 154),
    ("onboarding-service", "TulevaEE/onboarding-service", 33),
    ("blog-api", "categolj/blog-api", 19),
    ("jade-data-repo", "DataBiosphere/jade-data-repo", 13),
    ("rd-caseworker-ref-api", "hmcts/rd-caseworker-ref-api", 1),
]

for dirname, slug, stars in REPOS:
    root = os.path.join(CDIR, dirname)
    if not os.path.isdir(root):
        continue
    rev = subprocess.check_output(["git", "-C", root, "rev-parse", "HEAD"], text=True).strip()
    # Count commits touching main java in shallow clone
    cnt_out = subprocess.check_output(
        ["git", "-C", root, "rev-list", "--count", "HEAD", "--", "*src/main/java*", "src/main/java"],
        text=True
    ).strip()

    # Check build files
    build_info = []
    for bf in ["pom.xml", "build.gradle", "build.gradle.kts", "gradle/libs.versions.toml"]:
        p = os.path.join(root, bf)
        if os.path.exists(p):
            txt = open(p, errors="replace").read()
            bm = re.findall(r"(?:spring-boot[^\n]{0,80}|org\.springframework\.boot[^\n]{0,80})([234]\.[0-9]+\.[0-9]+[^\s<'\"`]*)", txt)
            if not bm:
                bm = re.findall(r"<version>([234]\.[0-9]+\.[0-9]+[^<]*)</version>", txt)[:3]
            pg = bool(re.search(r"postgresql|postgres", txt, re.I))
            msg = sorted(set(re.findall(r"(spring-boot-starter-amqp|spring-kafka|spring-boot-starter-artemis|spring-boot-starter-activemq|rabbitmq|kafka)", txt, re.I)))
            build_info.append(f"{bf}(boot={bm[:2]}, pg={pg}, msg={msg[:3]})")

    java_main = []
    kt_main = []
    rest_ctrls = []
    jdbc_writes = []
    tx_files = []
    sec_files = []
    msg_files = []

    for dp, dns, fns in os.walk(root):
        if "/.git" in dp or "/src/test/" in dp or dp.endswith("/src/test"):
            continue
        for fn in fns:
            fp = os.path.join(dp, fn)
            rel = os.path.relpath(fp, root)
            if "/src/main/" not in ("/" + rel):
                continue
            if fn.endswith(".kt"):
                kt_main.append(rel)
            elif fn.endswith(".java"):
                java_main.append(rel)
                txt = open(fp, errors="replace").read()
                if re.search(r"@RestController\b", txt):
                    rest_ctrls.append(rel)
                if re.search(r"\b(JdbcTemplate|NamedParameterJdbcTemplate|JdbcClient|SimpleJdbcInsert)\b", txt):
                    if re.search(r"\.(update|batchUpdate|executeAndReturnKey|execute)\s*\(|\b(INSERT\s+INTO|UPDATE\s+\w+\s+SET|DELETE\s+FROM)\b", txt, re.I):
                        jdbc_writes.append(rel)
                if re.search(r"@Transactional\b|\bTransactionTemplate\b", txt):
                    tx_files.append(rel)
                if re.search(r"\b(SecurityFilterChain|WebSecurityConfigurerAdapter|@EnableWebSecurity|@PreAuthorize|authorizeHttpRequests|authorizeRequests)\b", txt):
                    sec_files.append(rel)
                if re.search(r"@(RabbitListener|KafkaListener|JmsListener)\b|\b(RabbitTemplate|KafkaTemplate|AmqpTemplate|JmsTemplate)\b", txt):
                    msg_files.append(rel)

    fam = dirname.lower()
    h = hashlib.sha256(fam.encode()).hexdigest()[:12]
    print(f"\n================ {slug} (stars={stars}, rev={rev[:10]}, fam_hash={h}) ================")
    print(f"  Build: {'; '.join(build_info)}")
    print(f"  Main sources: java={len(java_main)}, kotlin={len(kt_main)}, shallow_main_java_commits={cnt_out} (out of <=80)")
    print(f"  @RestController ({len(rest_ctrls)}): {rest_ctrls[:4]}")
    print(f"  JDBC writes ({len(jdbc_writes)}): {jdbc_writes[:5]}")
    print(f"  @Transactional/TxTemplate ({len(tx_files)}): {tx_files[:4]}")
    print(f"  Spring Security ({len(sec_files)}): {sec_files[:4]}")
    print(f"  Messaging ({len(msg_files)}): {msg_files[:4]}")
