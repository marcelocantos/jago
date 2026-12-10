#!/usr/bin/env python3
"""Audit spring-petclinic-rest pilot against selection-rule.md, pilot-operations.md, and pilot-replay.yaml."""
import os
import subprocess
import yaml

REPO_ROOT = "/Users/marcelo/work/github.com/marcelocantos/jago"
SCRATCH = subprocess.check_output(["scratch-root"], text=True).strip()
PILOT_DIR = os.path.join(SCRATCH, "jago-review-t3-work/spring-petclinic-rest")

def git(*args):
    return subprocess.check_output(["git", "-C", PILOT_DIR] + list(args), text=True)

# 1. Commit count touching main sources
cnt = git("rev-list", "--count", "HEAD", "--", "src/main/**/*.java").strip()
cnt_all_src = git("rev-list", "--count", "HEAD", "--", "src/main/java").strip()
print(f"Commits touching src/main/**/*.java: {cnt}")
print(f"Commits touching src/main/java:      {cnt_all_src}")

# 2. Check pilot-replay.yaml against git log --no-merges
with open(os.path.join(REPO_ROOT, "corpus/pilot-replay.yaml")) as f:
    replay = yaml.safe_load(f)

kept = replay["commits"]
skips = replay["skips"]
print(f"Replay kept count:  {len(kept)}")
print(f"Replay skips count: {len(skips)}")

oldest_sha = kept[0]["sha"]
newest_kept_sha = kept[-1]["sha"]
pinned_sha = replay["pinned"]
actual_head = git("rev-parse", "HEAD").strip()
print(f"Pinned matches HEAD: {pinned_sha == actual_head} ({actual_head})")

# Walk git log --no-merges from pinned down to oldest_sha (inclusive)
log_lines = git("log", "--no-merges", "--format=%H\t%ad\t%s", "--date=short", f"{oldest_sha}^..{pinned_sha}").strip().splitlines()
print(f"git log --no-merges count in range {oldest_sha[:8]}^..{pinned_sha[:8]}: {len(log_lines)}")

kept_map = {c["sha"]: c for c in kept}
skip_map = {c["sha"]: c for c in skips}

missing_from_yaml = []
extra_in_yaml = set(kept_map.keys()) | set(skip_map.keys())
both_in_yaml = set(kept_map.keys()) & set(skip_map.keys())
if both_in_yaml:
    print(f"[ERROR] Commits in BOTH kept and skips: {both_in_yaml}")

for line in log_lines:
    sha, date, subj = line.split("\t", 2)
    if sha in extra_in_yaml:
        extra_in_yaml.remove(sha)
    else:
        missing_from_yaml.append((sha, date, subj))

print(f"Commits in git log --no-merges NOT in kept or skips: {len(missing_from_yaml)}")
for sha, date, subj in missing_from_yaml[:20]:
    files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).strip().splitlines()
    main_java = [x for x in files if x.startswith("src/main/java/") and x.endswith(".java")]
    print(f"  MISSING: {sha[:10]} {date} main_java={len(main_java)} {subj}")

print(f"Commits in YAML NOT in git log --no-merges range: {len(extra_in_yaml)}")
for sha in extra_in_yaml:
    print(f"  EXTRA: {sha}")

# Also check if there are merge commits in the range
merges = git("log", "--merges", "--format=%H\t%ad\t%s", "--date=short", f"{oldest_sha}^..{pinned_sha}").strip().splitlines()
print(f"Merge commits in range (not listed in skips): {len(merges)}")
for m in merges[:10]:
    print(f"  MERGE: {m}")

# Check chronological order of kept commits
kept_shas = [c["sha"] for c in kept]
log_kept_oldest_first = [line.split("\t")[0] for line in reversed(log_lines) if line.split("\t")[0] in kept_map]
print(f"Kept commits order matches oldest-first git log order: {kept_shas == log_kept_oldest_first}")
if kept_shas != log_kept_oldest_first:
    print("  YAML order: ", [x[:8] for x in kept_shas])
    print("  Git  order: ", [x[:8] for x in log_kept_oldest_first])

# Check every kept commit actually touches src/main/java/*.java and verify metadata
print("\n=== KEPT COMMITS AUDIT ===")
for i, c in enumerate(kept, 1):
    sha = c["sha"]
    files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).strip().splitlines()
    main_java = [x for x in files if x.startswith("src/main/java/") and x.endswith(".java")]
    actual_date = git("show", "-s", "--format=%ad", "--date=short", sha).strip()
    actual_subj = git("show", "-s", "--format=%s", sha).strip()
    flags = []
    if not main_java:
        flags.append("NO_MAIN_JAVA!")
    if actual_date != c["date"]:
        flags.append(f"DATE_MISMATCH({actual_date} vs {c['date']})")
    if actual_subj != c["subject"]:
        flags.append(f"SUBJ_MISMATCH")
    print(f"  {i:2d}. {sha[:10]} {c['date']} [{c['kind']:<7}] main_java={len(main_java):2d} total_files={len(files):2d} {c['subject'][:65]} {' '.join(flags)}")

# Check EVERY skip commit to see if any 'no main Java' actually touched src/main/java!
print("\n=== SKIPPED COMMITS AUDIT (flagging any with main Java!) ===")
for c in skips:
    sha = c["sha"]
    files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).strip().splitlines()
    main_java = [x for x in files if x.startswith("src/main/java/") and x.endswith(".java")]
    if main_java or c["reason"] != "no main Java":
        print(f"  SKIP {sha[:10]} {c['date']} reason={c['reason']!r:<24} main_java={len(main_java):2d} {c['subject'][:65]}")
        if c["reason"] == "no main Java" and main_java:
            print(f"    [ERROR] Marked 'no main Java' but changed: {main_java}")
