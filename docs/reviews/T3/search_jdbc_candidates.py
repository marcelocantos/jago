#!/usr/bin/env python3
"""Bounded GitHub search and screening for JDBC-write candidates per corpus/selection-rule.md."""
import json
import subprocess
import sys
import time

def gh(args):
    r = subprocess.run(["gh"] + args, capture_output=True, text=True)
    return r.returncode, r.stdout, r.stderr

# 1. Collect candidate repos from targeted code searches + repo searches
queries = [
    ["search", "code", "NamedParameterJdbcTemplate", "@Transactional", "org.springframework.jdbc", "--language", "java", "--limit", "50", "--json", "repository"],
    ["search", "code", "JdbcTemplate", "org.springframework.transaction.annotation.Transactional", "org.springframework.security", "--language", "java", "--limit", "50", "--json", "repository"],
    ["search", "code", "JdbcTemplate", "SimpleJdbcInsert", "org.springframework.jdbc", "--language", "java", "--limit", "50", "--json", "repository"],
    ["search", "code", "JdbcClient", "org.springframework.jdbc.core.simple", "--language", "java", "--limit", "50", "--json", "repository"],
    ["search", "code", "spring-boot-starter-jdbc", "spring-boot-starter-security", "postgresql", "--filename", "pom.xml", "--limit", "50", "--json", "repository"],
    ["search", "code", "spring-boot-starter-jdbc", "spring-boot-starter-security", "postgresql", "--filename", "build.gradle", "--limit", "50", "--json", "repository"],
]

repos = set([
    # From earlier search output that looked promising
    "alfio-event/alf.io",
    "DataBiosphere/jade-data-repo",
    "epam/cloud-pipeline",
    "epam/NGB",
    "OHDSI/WebAPI",
    "kadai-io/kadai",
    "erupts/erupt",
    "maeil-mail/maeil-mail-be",
    "AleksK1NG/Java-Spring-CRQS-Eventsourcing-Microservice",
    "Longwater1234/WedemyServer",
    "hmcts/rd-caseworker-ref-api",
    "hmcts/rd-commondata-api",
    "hmcts/rd-judicial-api",
    "hmcts/rd-location-ref-api",
    "cabinetoffice/gap-find-open-data-api",
    "ministryofjustice/hmpps-staff-lookup-service",
    "noi-techpark/opendatahub-timeseries-api",
    "making/survey-api",
    "categolj/blog-api",
    "TulevaEE/onboarding-service",
    "kumoricon/registration",
    "mrin9/northwind_spring",
    "sivaprasadreddy/modern-spring-boot",
])

for q in queries:
    rc, out, err = gh(q)
    if rc == 0:
        try:
            items = json.loads(out)
            for it in items:
                repos.add(it["repository"]["nameWithOwner"])
        except Exception as e:
            print(f"Parse err for {q}: {e}", file=sys.stderr)
    else:
        print(f"Query err for {q}: {err[:120]}", file=sys.stderr)
    time.sleep(1.5)

print(f"Total unique repos to screen for stars/org/language: {len(repos)}", file=sys.stderr)

# Screen repos by metadata: stars >= 15 (or org), language == Java, not archived/fork (optional, check)
qualified_meta = []
for r in sorted(repos):
    rc, out, err = gh(["api", f"repos/{r}", "--jq", "[.stargazers_count, .language, .archived, .fork, .owner.type, .default_branch, (.description // \"\")] | @tsv"])
    if rc != 0:
        continue
    parts = out.strip().split("\t")
    if len(parts) < 6:
        continue
    stars = int(parts[0])
    lang = parts[1]
    archived = parts[2] == "true"
    fork = parts[3] == "true"
    owner_type = parts[4]
    default_branch = parts[5]
    desc = parts[6] if len(parts) > 6 else ""
    if lang == "Java" and not fork and (stars >= 15 or owner_type == "Organization"):
        qualified_meta.append((stars, owner_type, archived, r, default_branch, desc[:80]))

qualified_meta.sort(key=lambda x: (-x[0], x[3]))
print(f"{'Stars':>7} {'Owner':<12} {'Arch':<5} {'Repo':<48} {'Branch':<10} Description")
for stars, owner_type, archived, r, br, desc in qualified_meta[:60]:
    print(f"{stars:>7} {owner_type:<12} {str(archived):<5} {r:<48} {br:<10} {desc}")
