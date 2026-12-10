#!/usr/bin/env python3
"""Verify top GitHub candidates against corpus/selection-rule.md JDBC-write candidate definition."""
import base64
import json
import re
import subprocess
import sys
import time

CANDIDATES = [
    "dedicatedcode/reitti",
    "alfio-event/alf.io",
    "maeil-mail/maeil-mail-be",
    "epam/NGB",
    "epam/cloud-pipeline",
    "OHDSI/WebAPI",
    "AleksK1NG/Java-Spring-CRQS-Eventsourcing-Microservice",
    "Longwater1234/WedemyServer",
    "TulevaEE/onboarding-service",
    "categolj/blog-api",
    "DataBiosphere/jade-data-repo",
    "hmcts/rd-caseworker-ref-api",
    "hmcts/rd-commondata-api",
    "hmcts/rd-judicial-api",
    "erupts/erupt",
    "jsbzg/show",
    "ifyun/Cloud-OJ",
    "BjoernKW/Schematic",
]

def gh_json(args):
    r = subprocess.run(["gh"] + args, capture_output=True, text=True)
    if r.returncode != 0:
        return None, r.stderr.strip()
    try:
        return json.loads(r.stdout), None
    except Exception as e:
        return None, str(e)

def code_hits(repo, query):
    r = subprocess.run(
        ["gh", "search", "code", query, "--repo", repo, "--language", "java", "--limit", "5", "--json", "path"],
        capture_output=True, text=True
    )
    time.sleep(0.8)
    if r.returncode != 0:
        return -1, []
    items = json.loads(r.stdout)
    return len(items), [x["path"] for x in items[:3]]

def get_file(repo, path):
    r = subprocess.run(["gh", "api", f"repos/{repo}/contents/{path}", "--jq", ".content"], capture_output=True, text=True)
    if r.returncode != 0:
        return None
    try:
        return base64.b64decode(r.stdout).decode("utf-8", errors="replace")
    except Exception:
        return None

for repo in CANDIDATES:
    meta, err = gh_json(["api", f"repos/{repo}"])
    if not meta:
        print(f"=== {repo}: ERR {err} ===")
        continue
    stars = meta["stargazers_count"]
    lang = meta["language"]
    branch = meta["default_branch"]
    # Check build files
    pom = get_file(repo, "pom.xml")
    gradle = get_file(repo, "build.gradle") or get_file(repo, "build.gradle.kts")
    build_txt = pom or gradle or ""
    build_tool = "maven" if pom else ("gradle" if gradle else "other")

    boot_ver = re.findall(r"(?:spring-boot-(?:starter-parent|dependencies)['\":<\s]+(?:version>)?|org\.springframework\.boot['\"]\s+version\s+['\"])([0-9]+\.[0-9]+\.[0-9]+[^\s'\"<]*)", build_txt)
    if not boot_ver:
        boot_ver = re.findall(r"spring[-.]boot\.version>([^<]+)<", build_txt)
    has_pg = bool(re.search(r"postgresql|postgres", build_txt, re.I))
    has_sec_dep = bool(re.search(r"spring-boot-starter-security|spring-security", build_txt, re.I))
    has_jdbc_dep = bool(re.search(r"spring-boot-starter-jdbc|spring-jdbc|spring-boot-starter-data-jdbc", build_txt, re.I))
    has_webflux = bool(re.search(r"spring-boot-starter-webflux", build_txt, re.I))
    has_webmvc = bool(re.search(r"spring-boot-starter-web\b|spring-boot-starter-webmvc", build_txt, re.I))
    has_msg = bool(re.search(r"spring-boot-starter-amqp|spring-kafka|spring-boot-starter-artemis|spring-boot-starter-activemq|rabbitmq|kafka", build_txt, re.I))

    # Quick commit count check via Link header on commits?per_page=1
    r_cnt = subprocess.run(["gh", "api", "-i", f"repos/{repo}/commits?per_page=1"], capture_output=True, text=True)
    m = re.search(r'page=(\d+)>; rel="last"', r_cnt.stdout)
    total_commits = int(m.group(1)) if m else -1

    print(f"\n=== {repo} (stars={stars}, lang={lang}, build={build_tool}, commits~={total_commits}) ===")
    print(f"  boot={boot_ver[:3]} webmvc={has_webmvc} webflux={has_webflux} jdbc_dep={has_jdbc_dep} sec_dep={has_sec_dep} pg={has_pg} msg={has_msg}")

    # Only run code searches on repos that look like Spring Boot + Postgres or Security + JDBC
    if build_tool in ("maven", "gradle") and (has_pg or has_jdbc_dep or has_sec_dep or repo in ("alfio-event/alf.io", "dedicatedcode/reitti")):
        c_mvc, p_mvc = code_hits(repo, "@RestController")
        c_jdbc, p_jdbc = code_hits(repo, "JdbcTemplate OR NamedParameterJdbcTemplate OR JdbcClient")
        c_tx, p_tx = code_hits(repo, "@Transactional OR TransactionTemplate")
        c_sec, p_sec = code_hits(repo, "SecurityFilterChain OR WebSecurityConfigurerAdapter OR @PreAuthorize")
        print(f"  code @RestController: {c_mvc} {p_mvc}")
        print(f"  code Spring JDBC:     {c_jdbc} {p_jdbc}")
        print(f"  code Tx:              {c_tx} {p_tx}")
        print(f"  code Security:        {c_sec} {p_sec}")
