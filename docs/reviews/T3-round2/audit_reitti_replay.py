#!/usr/bin/env python3
"""Deep-dive audit of reitti's pilot-replay.yaml commits and pilot-operations.md source code."""
import os
import subprocess
import yaml

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../.."))
SCRATCH = subprocess.check_output(["scratch-root"], text=True).strip()
REPO = os.path.join(SCRATCH, "jago-review-t3r2-reitti/repo")

def git(*args):
    return subprocess.check_output(["git", "-C", REPO, *args], text=True)

def main():
    with open(os.path.join(ROOT, "corpus/pilot-replay.yaml")) as f:
        replay = yaml.safe_load(f)
    kept = replay["commits"]
    kept_set = {c["sha"] for c in kept}
    pin = replay["pinned"]
    oldest = kept[0]["sha"]

    # Walk git log in default order from pin until oldest is reached
    walk = git("log", "--format=%H", pin).splitlines()
    idx_oldest = walk.index(oldest)
    segment = walk[:idx_oldest + 1]
    merges, non_merges = [], []
    for sha in segment:
        parents = git("show", "-s", "--format=%P", sha).strip().split()
        if len(parents) > 1:
            merges.append(sha)
        else:
            non_merges.append(sha)
    print(f"Default git log from {pin[:10]} down to {oldest[:10]}: total={len(segment)}, merges={len(merges)}, non_merges={len(non_merges)}")
    skipped_nm = [s for s in non_merges if s not in kept_set]
    print(f"Kept={len(kept)}, skipped non-merges={len(skipped_nm)}")

    # Check whether kept order matches reverse of default git log, and check pairwise ancestry
    walk_kept_oldest_first = [s for s in reversed(segment) if s in kept_set]
    yaml_shas = [c["sha"] for c in kept]
    print("Order matches reversed default git log:", walk_kept_oldest_first == yaml_shas)
    if walk_kept_oldest_first != yaml_shas:
        for i, (a, b) in enumerate(zip(walk_kept_oldest_first, yaml_shas), 1):
            if a != b:
                print(f"  pos {i}: git_log={a[:10]} vs yaml={b[:10]}")

    # Check ancestry between consecutive kept commits
    non_anc = []
    for i in range(len(yaml_shas) - 1):
        rc = subprocess.run(["git", "-C", REPO, "merge-base", "--is-ancestor", yaml_shas[i], yaml_shas[i+1]]).returncode
        if rc != 0:
            non_anc.append((i+1, yaml_shas[i][:10], i+2, yaml_shas[i+1][:10]))
    print(f"Consecutive pairs where #i is NOT an ancestor of #(i+1): {len(non_anc)}")
    for pair in non_anc:
        print(" ", pair)

    # Check duplicate-subject commits (#4 vs #5, #16 vs #17) and sample 6 kept commits in detail
    sample_kept = [
        (1, kept[0]["sha"]),
        (4, kept[3]["sha"]),
        (5, kept[4]["sha"]),
        (8, kept[7]["sha"]),
        (16, kept[15]["sha"]),
        (17, kept[16]["sha"]),
        (20, kept[19]["sha"]),
    ]
    print("\n=== SAMPLED KEPT COMMITS ===")
    for num, sha in sample_kept:
        print(f"\n--- Kept #{num}: {sha} ---")
        print(git("show", "--stat", "--format=%H %cs %s%nParents: %P", sha))

    # Show ALL skipped non-merges (there are ~26) so we can classify & sample 5+
    print("\n=== ALL SKIPPED NON-MERGE COMMITS IN WALK ===")
    for i, sha in enumerate(skipped_nm, 1):
        files = git("diff-tree", "--no-commit-id", "--name-only", "-r", sha).splitlines()
        subj = git("show", "-s", "--format=%s", sha).strip()
        date = git("show", "-s", "--format=%cs", sha).strip()
        print(f"  {i:2d}. {sha[:10]} {date} files={files[:4]}{'...' if len(files)>4 else ''} | {subj}")

    # Sample 5 skipped commits with --stat
    print("\n=== SAMPLED SKIPPED COMMITS (5) ===")
    for sha in skipped_nm[:5]:
        print(f"\n--- Skipped: {sha} ---")
        print(git("show", "--stat", "--format=%H %cs %s", sha))

    # Also check Boot parent version at oldest commit bf099665 and bump commit 99a836c78f
    print("\n=== Boot parent at oldest commit vs bump commit ===")
    pom_old = git("show", f"{oldest}:pom.xml")
    for line in pom_old.splitlines():
        if "<version>" in line or "<java.version>" in line or "<finalName>" in line:
            print("  oldest pom:", line.strip())
            if "<finalName>" in line:
                break
    print(git("show", "--stat", "--format=%H %cs %s", "99a836c78f"))

if __name__ == "__main__":
    main()
