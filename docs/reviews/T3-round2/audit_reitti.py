#!/usr/bin/env python3
"""Audit reitti at its pinned revision: JDBC-write candidate checks, pilot operations, and pilot-replay.yaml."""
import os
import re
import subprocess
import yaml

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../.."))
SCRATCH = subprocess.check_output(["scratch-root"], text=True).strip()
REPO = os.path.join(SCRATCH, "jago-review-t3r2-reitti/repo")

def git(*args):
    return subprocess.check_output(["git", "-C", REPO, *args], text=True)

def main():
    pin = git("rev-parse", "HEAD").strip()
    print(f"Pinned HEAD: {pin}")

    # Count Java and Kotlin files
    java_files, kt_files = [], []
    for root, _, files in os.walk(os.path.join(REPO, "src/main")):
        for fn in files:
            p = os.path.join(root, fn)
            if fn.endswith(".java"):
                java_files.append(p)
            elif fn.endswith(".kt"):
                kt_files.append(p)
    print(f"Main Java files: {len(java_files)}, Kotlin files: {len(kt_files)}")
    print(f"Commits touching src/main/java: {git('rev-list', '--count', 'HEAD', '--', 'src/main/java').strip()}")

    # Check pom.xml
    with open(os.path.join(REPO, "pom.xml")) as f:
        pom = f.read()
    print("\n--- pom.xml highlights ---")
    for pat in [r"<parent>.*?</parent>", r"<java\.version>.*?</java\.version>", r"<finalName>.*?</finalName>"]:
        m = re.search(pat, pom, re.S)
        if m:
            print(m.group(0).strip())
    for dep in ["spring-boot-starter-webmvc", "spring-boot-starter-web", "spring-boot-starter-jdbc",
                "spring-boot-starter-data-jpa", "spring-boot-starter-security", "postgresql",
                "spring-kafka", "spring-boot-starter-amqp", "spring-boot-starter-artemis", "thymeleaf",
                "spring-boot-starter-data-redis"]:
        if dep in pom:
            print(f"  dep present: {dep}")

    # Scan main Java for feature patterns
    patterns = {
        "RestController": r"@RestController\b",
        "Controller": r"@Controller\b",
        "JdbcTemplate/Named/Client": r"\b(JdbcTemplate|NamedParameterJdbcTemplate|JdbcClient)\b",
        "Transactional": r"@Transactional\b|TransactionTemplate\b",
        "SecurityFilterChain": r"\bSecurityFilterChain\b",
        "JPA_Entity": r"@Entity\b|JpaRepository\b|EntityManager\b",
        "Messaging": r"\b(KafkaTemplate|KafkaListener|AmqpTemplate|RabbitTemplate|RabbitListener|JmsTemplate|JmsListener|StreamBridge)\b",
    }
    print("\n--- Source pattern counts in src/main/java ---")
    rest_controllers = []
    for label, pat in patterns.items():
        hits = []
        for jf in java_files:
            txt = open(jf, errors="replace").read()
            if re.search(pat, txt):
                hits.append(os.path.relpath(jf, REPO))
        print(f"  {label}: {len(hits)} files")
        if label == "RestController":
            rest_controllers = sorted(hits)
        if label in ("JPA_Entity", "Messaging") and hits:
            print("    hits:", hits[:10])

    print(f"\n--- @RestController files ({len(rest_controllers)}) ---")
    for rc in rest_controllers:
        txt = open(os.path.join(REPO, rc), errors="replace").read()
        has_tx = bool(re.search(r"@Transactional\b", txt))
        has_post = bool(re.search(r"@(PostMapping|PutMapping|PatchMapping|DeleteMapping)\b", txt))
        if has_post or has_tx:
            print(f"  {rc} (write_mapping={has_post}, @Transactional={has_tx})")

    # Audit pilot-replay.yaml
    print("\n--- pilot-replay.yaml audit ---")
    with open(os.path.join(ROOT, "corpus/pilot-replay.yaml")) as f:
        replay = yaml.safe_load(f)
    kept = replay["commits"]
    kept_shas = [c["sha"] for c in kept]
    print(f"Listed commits: {len(kept)}")
    print(f"Oldest: {kept[0]['sha']} ({kept[0]['date']}) {kept[0]['subject']}")
    print(f"Newest: {kept[-1]['sha']} ({kept[-1]['date']}) {kept[-1]['subject']}")

    # Check if walk is first-parent or all-parents!
    oldest = kept[0]["sha"]
    fp_all = git("rev-list", "--first-parent", f"{oldest}^..{pin}").splitlines()
    fp_nomerge = git("rev-list", "--first-parent", "--no-merges", f"{oldest}^..{pin}").splitlines()
    all_all = git("rev-list", f"{oldest}^..{pin}").splitlines()
    all_nomerge = git("rev-list", "--no-merges", f"{oldest}^..{pin}").splitlines()

    print(f"first-parent total ({oldest}^..{pin}): {len(fp_all)}, non-merges: {len(fp_nomerge)}, merges: {len(fp_all) - len(fp_nomerge)}")
    print(f"all-parents  total ({oldest}^..{pin}): {len(all_all)}, non-merges: {len(all_nomerge)}, merges: {len(all_all) - len(all_nomerge)}")

    in_fp = [s for s in kept_shas if s in fp_nomerge]
    not_in_fp = [s for s in kept_shas if s not in fp_nomerge]
    in_all = [s for s in kept_shas if s in all_nomerge]
    print(f"kept in first-parent non-merges: {len(in_fp)}/{len(kept_shas)}; NOT in first-parent: {len(not_in_fp)}")
    print(f"kept in all-parents  non-merges: {len(in_all)}/{len(kept_shas)}")

    # Check chronological / ancestry order
    # Check duplicate subjects too!
    for i, c in enumerate(kept, 1):
        sha = c["sha"]
        files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).splitlines()
        main_java = [x for x in files if x.startswith("src/main/java/") and x.endswith(".java")]
        is_fp = sha in fp_nomerge
        subj = git("show", "-s", "--format=%s", sha).strip()
        date = git("show", "-s", "--format=%cs", sha).strip()
        parents = git("show", "-s", "--format=%P", sha).strip().split()
        print(f"  #{i:2d} {sha[:10]} {date} fp={str(is_fp):5s} parents={len(parents)} main_java={len(main_java):2d} kind={c['kind']:7s} | {subj}")

    # Inspect skipped non-merge commits in all_nomerge (and fp_nomerge)
    print("\n--- Skipped non-merge commits in first-parent range ---")
    fp_skipped = [s for s in fp_nomerge if s not in set(kept_shas)]
    print(f"Count in first-parent non-merges skipped: {len(fp_skipped)}")
    for sha in fp_skipped:
        files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).splitlines()
        main_java = [x for x in files if x.startswith("src/main/java/") and x.endswith(".java")]
        subj = git("show", "-s", "--format=%s", sha).strip()
        date = git("show", "-s", "--format=%cs", sha).strip()
        print(f"  SKIP(fp)  {sha[:10]} {date} main_java={len(main_java):2d} total_files={len(files):2d} | {subj}")

    print("\n--- Skipped non-merge commits in ALL-parents range that touch src/main/java ---")
    all_skipped = [s for s in all_nomerge if s not in set(kept_shas)]
    print(f"Total skipped in all-parents non-merges: {len(all_skipped)}")
    all_skipped_java = []
    for sha in all_skipped:
        files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).splitlines()
        main_java = [x for x in files if x.startswith("src/main/java/") and x.endswith(".java")]
        if main_java:
            all_skipped_java.append((sha, len(main_java), len(files)))
    print(f"  of which touch src/main/java: {len(all_skipped_java)}")
    for sha, mj, tf in all_skipped_java[:25]:
        subj = git("show", "-s", "--format=%s", sha).strip()
        date = git("show", "-s", "--format=%cs", sha).strip()
        print(f"  SKIP(all) {sha[:10]} {date} main_java={mj:2d} total_files={tf:2d} | {subj}")

if __name__ == "__main__":
    main()
