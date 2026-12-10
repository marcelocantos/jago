#!/usr/bin/env python3
"""Audit feature booleans of reitti, metersphere, shenyu, wvp-gb28181-pro, alf.io (and check novel/piggymetrics via gh or clone) against DECISIONS.md definitions."""
import os
import re
import subprocess

SCRATCH = subprocess.check_output(["scratch-root"], text=True).strip()

PATTERNS = {
    "mvc": r"@(RestController|Controller|RequestMapping|GetMapping|PostMapping|PutMapping|DeleteMapping|PatchMapping)\b",
    "jdbc": r"\b(JdbcTemplate|NamedParameterJdbcTemplate|JdbcClient)\b|org\.springframework\.data\.jdbc\.",
    "jpa_writes": r"@Entity\b|JpaRepository\b|EntityManager\b|javax\.persistence\.|jakarta\.persistence\.",
    "security": r"\b(SecurityFilterChain|WebSecurityConfigurerAdapter|EnableMethodSecurity|EnableGlobalMethodSecurity|PreAuthorize)\b",
    "shiro": r"org\.apache\.shiro\.",
    "messaging": r"\b(KafkaTemplate|KafkaListener|AmqpTemplate|RabbitTemplate|RabbitListener|JmsTemplate|JmsListener|StreamBridge)\b",
    "transactional": r"@Transactional\b|\bTransactionTemplate\b",
}

def scan_roots(repo_dir, roots):
    java_files, kt_files = [], []
    for rel in roots:
        base = os.path.join(repo_dir, rel)
        if not os.path.isdir(base):
            print(f"  WARN: missing root {rel}")
            continue
        for r, _, files in os.walk(base):
            for fn in files:
                p = os.path.join(r, fn)
                if fn.endswith(".java"):
                    java_files.append(p)
                elif fn.endswith(".kt"):
                    kt_files.append(p)
    counts = {k: [] for k in PATTERNS}
    for jf in java_files:
        txt = open(jf, errors="replace").read()
        for k, pat in PATTERNS.items():
            if re.search(pat, txt):
                counts[k].append(os.path.relpath(jf, repo_dir))
    return len(java_files), len(kt_files), counts

def audit_service(label, repo_dir, roots, extra_check=None):
    print(f"\n=== {label} (roots={roots}) ===")
    nj, nk, counts = scan_roots(repo_dir, roots)
    print(f"  Java files: {nj}, Kotlin files: {nk}")
    for k, hits in counts.items():
        sample = hits[:4] if len(hits) <= 4 else hits[:3] + [f"... (+{len(hits)-3} more)"]
        print(f"  {k:14s}: {len(hits):4d} files {sample if hits else ''}")
    if extra_check:
        extra_check(repo_dir)

def check_pom_boot(path):
    if os.path.exists(path):
        txt = open(path, errors="replace").read()
        for m in re.findall(r"<(?:spring-boot\.version|spring\.boot\.version|version)>[^<]+</[^>]+>", txt)[:8]:
            print("    build version tag:", m)

def main():
    # 1. reitti
    audit_service("reitti", os.path.join(SCRATCH, "jago-review-t3r2-reitti/repo"), ["src/main/java"])

    # 2. metersphere (check BOTH declared source_roots AND all backend/services modules!)
    ms_repo = os.path.join(SCRATCH, "jago-review-t3r2-metersphere/repo")
    ms_all_roots = ["backend/app/src/main/java"]
    for sub in ["backend/framework", "backend/services"]:
        d = os.path.join(ms_repo, sub)
        if os.path.isdir(d):
            for entry in sorted(os.listdir(d)):
                p = os.path.join(sub, entry, "src/main/java")
                if os.path.isdir(os.path.join(ms_repo, p)):
                    ms_all_roots.append(p)
    audit_service("metersphere (all backend modules)", ms_repo, ms_all_roots)
    check_pom_boot(os.path.join(ms_repo, "backend/pom.xml"))

    # 3. shenyu (shenyu-admin only, as booted)
    sh_repo = os.path.join(SCRATCH, "jago-review-t3r2-shenyu/repo")
    audit_service("shenyu (shenyu-admin)", sh_repo, ["shenyu-admin/src/main/java"])
    check_pom_boot(os.path.join(sh_repo, "pom.xml"))

    # 4. wvp-gb28181-pro
    wvp_repo = os.path.join(SCRATCH, "jago-review-t3r2-wvp/repo")
    audit_service("wvp-gb28181-pro", wvp_repo, ["src/main/java"])
    check_pom_boot(os.path.join(wvp_repo, "pom.xml"))

    # 5. alf.io (held out — print counts only, NEVER leak code details into report!)
    alf_repo = os.path.join(SCRATCH, "jago-review-t3r2-alfio/repo")
    nj, nk, counts = scan_roots(alf_repo, ["src/main/java"])
    print(f"\n=== alf.io (HELD OUT — counts only) ===")
    print(f"  Java files: {nj}, Kotlin files: {nk}")
    for k, hits in counts.items():
        print(f"  {k:14s}: {len(hits):4d} files")
    with open(os.path.join(alf_repo, "build.gradle.kts")) as f:
        bg = f.read()
    for line in bg.splitlines():
        if "JavaLanguageVersion" in line or "postgresql" in line:
            print("    build.gradle.kts:", line.strip())
    with open(os.path.join(alf_repo, "gradle/libs.versions.toml")) as f:
        for line in f:
            if line.strip().startswith("spring-boot ="):
                print("    libs.versions.toml:", line.strip())

if __name__ == "__main__":
    main()
