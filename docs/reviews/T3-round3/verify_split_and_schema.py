#!/usr/bin/env python3
"""Independent verification of T3 Round 3 corpus split, schema, sealed isolation, and leakage."""

import hashlib
import os
import re
import subprocess
import sys
import yaml

REPO = "/Users/marcelo/work/github.com/marcelocantos/jago"
CORPUS_YAML = os.path.join(REPO, "corpus", "corpus.yaml")
DECISIONS_MD = os.path.join(REPO, "corpus", "DECISIONS.md")
SEALED_DIR = os.path.join(REPO, "corpus", "sealed")


def sha256_hex(name: str) -> str:
    return hashlib.sha256(name.lower().encode("utf-8")).hexdigest()


def main():
    with open(CORPUS_YAML) as f:
        data = yaml.safe_load(f)

    services = data["services"]
    excluded = data.get("excluded", [])

    print(f"Total listed services: {len(services)} (rule: 14..18)")
    print(f"Total excluded services: {len(excluded)}")

    # 1. Schema check
    required_fields = [
        "name", "family", "repo", "rev", "boot_major",
        "features", "build_tool", "jdk", "held_out",
    ]
    required_features = ["mvc", "jdbc", "jpa_writes", "security", "messaging"]
    schema_errors = []
    for s in services:
        for k in required_fields:
            if k not in s:
                schema_errors.append(f"{s.get('name')}: missing {k}")
        if not re.fullmatch(r"[0-9a-f]{40}", str(s.get("rev", ""))):
            schema_errors.append(f"{s['name']}: bad rev {s.get('rev')}")
        if s.get("boot_major") not in (2, 3, 4):
            schema_errors.append(f"{s['name']}: bad boot_major {s.get('boot_major')}")
        feats = s.get("features", {})
        for fk in required_features:
            if fk not in feats or not isinstance(feats[fk], bool):
                schema_errors.append(f"{s['name']}: bad feature {fk}={feats.get(fk)}")
        if s["held_out"]:
            if "recipe" in s:
                schema_errors.append(f"{s['name']}: held_out=true MUST NOT publish recipe in corpus.yaml")
        else:
            if "recipe" not in s or not isinstance(s["recipe"], dict):
                schema_errors.append(f"{s['name']}: held_out=false MUST publish recipe in corpus.yaml")

    for e in excluded:
        for k in ("name", "repo", "rev", "reason"):
            if not e.get(k):
                schema_errors.append(f"excluded {e.get('name')}: missing/empty {k}")
        if not re.fullmatch(r"[0-9a-f]{40}", str(e.get("rev", ""))):
            schema_errors.append(f"excluded {e.get('name')}: bad rev {e.get('rev')}")

    print(f"Schema errors: {len(schema_errors)}")
    for err in schema_errors:
        print("  ERROR:", err)

    # 2. Strata and family caps
    boot_counts = {2: [], 3: [], 4: []}
    feat_counts = {fk: [] for fk in required_features}
    families = {}
    for s in services:
        boot_counts[s["boot_major"]].append(s["name"])
        for fk in required_features:
            if s["features"][fk]:
                feat_counts[fk].append(s["name"])
        families.setdefault(s["family"], []).append(s)

    print("\nBoot strata:")
    for b in (2, 3, 4):
        print(f"  Boot {b}: {len(boot_counts[b])} {boot_counts[b]}")

    print("\nFeature strata (all / non-held-out):")
    for fk in required_features:
        nho = [s["name"] for s in services if s["features"][fk] and not s["held_out"]]
        print(f"  {fk}: {len(feat_counts[fk])} all ({len(nho)} non-held-out) -> {feat_counts[fk]}")

    print("\nFamilies:", len(families))
    for fam, svcs in sorted(families.items()):
        held_vals = {s["held_out"] for s in svcs}
        if len(held_vals) != 1:
            print(f"  ERROR: family {fam} split across held_out!")
        if len(svcs) > 2:
            print(f"  NOTE: family {fam} has {len(svcs)} services (check multi-service cap)")

    # 3. Independent recomputation of the literal rule split
    # Rule:
    # - JDBC-write candidates: single deployable MVC service with explicit SQL through Spring JDBC,
    #   >=1 @Transactional write, >=1 Spring Security access rule, REST/JSON, PostgreSQL (or config-only),
    #   >=40 commits touching main sources.
    #   From corpus.yaml features (mvc & jdbc & security), the candidates are:
    #   spring-petclinic-rest (petclinic), nacos (nacos - rejected as JDBC-write candidate because
    #   SecurityFilterChain permits /** and boot was MySQL), reitti (reitti), alf.io (alf.io).
    #   So JDBC-write candidate families = {"reitti", "petclinic", "alf.io"}.
    jdbc_write_families = sorted(["reitti", "petclinic", "alf.io"], key=sha256_hex)
    print("\nJDBC-write families in SHA-256 ascending order:")
    for i, fam in enumerate(jdbc_write_families, 1):
        print(f"  {i}. {sha256_hex(fam)[:16]}  {fam}")

    # Literal rule:
    # - first is pilot family and is not held out
    # - second is held out and supplies service for T1 (PetClinic is never held out; skip it when counting)
    # - the rest follow the general rule below
    pilot_fam = jdbc_write_families[0]
    t1_fam = None
    for fam in jdbc_write_families[1:]:
        if fam == "petclinic":
            continue
        t1_fam = fam
        break
    print(f"Recomputed pilot family: {pilot_fam}")
    print(f"Recomputed T1 held-out family: {t1_fam}")

    # General rule:
    # "Every other family is ordered by the same hash; every third family in that order
    #  (the 3rd, 6th, ...) is held out. Whole families are held out, never single services.
    #  PetClinic's family is never held out (makers have already seen it); skip it when counting."
    all_fams_sorted = sorted(families.keys(), key=sha256_hex)
    general_pos = 0
    recomputed = {}
    print("\nRecomputed full family table (literal rule):")
    print(f"{'Hash#':<6} {'Family':<18} {'SHA256[:16]':<18} {'Role/Pos':<20} {'Recomp HO':<10} {'Actual HO':<10} {'Match'}")
    mismatches = 0
    for idx, fam in enumerate(all_fams_sorted, 1):
        h = sha256_hex(fam)[:16]
        if fam == pilot_fam:
            role = "pilot (excl)"
            ho = False
        elif fam == t1_fam:
            role = "T1 (excl)"
            ho = True
        elif fam == "petclinic":
            role = "petclinic (skip)"
            ho = False
        else:
            general_pos += 1
            role = str(general_pos)
            ho = (general_pos % 3 == 0)
        actual_ho = families[fam][0]["held_out"]
        match = (ho == actual_ho)
        if not match:
            mismatches += 1
        recomputed[fam] = (idx, h, role, ho)
        print(f"{idx:<6} {fam:<18} {h:<18} {role:<20} {str(ho):<10} {str(actual_ho):<10} {'OK' if match else 'DIFF!'}")

    print(f"\nRecomputed vs corpus.yaml mismatches: {mismatches}")

    # 4. Parse DECISIONS.md table and compare
    with open(DECISIONS_MD) as f:
        dec_text = f.read()
    table_rows = re.findall(
        r"^\|\s*(\d+)\s*\|\s*([^\|]+?)\s*\|\s*`([0-9a-f]+)`\s*\|\s*([^\|]+?)\s*\|\s*(yes|no)\s*\|$",
        dec_text,
        re.MULTILINE,
    )
    print(f"\nParsed {len(table_rows)} rows from DECISIONS.md table:")
    dec_mismatches = 0
    for row in table_rows:
        r_idx, r_fam, r_hash, r_pos, r_ho_str = int(row[0]), row[1], row[2], row[3], row[4]
        r_ho = (r_ho_str == "yes")
        exp_idx, exp_hash, exp_role, exp_ho = recomputed[r_fam]
        ok = (r_idx == exp_idx and r_hash == exp_hash and r_ho == exp_ho)
        # Check position number when numeric
        if exp_role.isdigit():
            ok = ok and (r_pos == exp_role)
        if not ok:
            dec_mismatches += 1
            print(f"  DECISIONS MISMATCH on {r_fam}: got ({r_idx}, {r_hash}, {r_pos}, {r_ho}) vs exp ({exp_idx}, {exp_hash}, {exp_role}, {exp_ho})")
    if len(table_rows) != len(all_fams_sorted):
        print(f"  ERROR: table row count {len(table_rows)} != {len(all_fams_sorted)}")
        dec_mismatches += 1
    print(f"DECISIONS.md table mismatches: {dec_mismatches}")

    # 5. Check corpus/sealed/ files match held-out services exactly
    sealed_files = sorted(f for f in os.listdir(SEALED_DIR) if f.endswith(".yaml"))
    sealed_names = {}
    for sf in sealed_files:
        with open(os.path.join(SEALED_DIR, sf)) as f:
            sd = yaml.safe_load(f)
        sealed_names[sd["name"]] = sf
        if "recipe" not in sd:
            print(f"  ERROR: sealed/{sf} missing recipe")
    held_out_services = {s["name"] for s in services if s["held_out"]}
    published_services = {s["name"] for s in services if not s["held_out"]}
    print(f"\nHeld-out services ({len(held_out_services)}): {sorted(held_out_services)}")
    print(f"Sealed yaml services ({len(sealed_names)}): {sorted(sealed_names.keys())}")
    if set(sealed_names.keys()) != held_out_services:
        print("  ERROR: sealed services != held_out services!")
    else:
        print("  OK: sealed/*.yaml matches held_out services 1-to-1")

    # Verify pilot flag in corpus.yaml
    pilots = [s["name"] for s in services if s.get("pilot")]
    print(f"Marked pilot in corpus.yaml: {pilots}")

    # 6. Check code leakage in converter directories
    ho_pattern = r"piggymetrics|xxl-job|xxl_job|jeecg|201206030/novel|alf\.io|alfio|corpus/sealed"
    p = subprocess.run(
        ["git", "grep", "-n", "-iE", ho_pattern, "--", "cmd/", "internal/", "packs/", "rt/", "oracle/"],
        cwd=REPO,
        capture_output=True,
        text=True,
    )
    print(f"\nLeakage grep in cmd/ internal/ packs/ rt/ oracle/ (exit {p.returncode}):")
    if p.stdout.strip():
        print(p.stdout)
    else:
        print("  0 matches")

    # Also check broader word "novel" just in case
    p2 = subprocess.run(
        ["git", "grep", "-n", "-i", "novel", "--", "cmd/", "internal/", "packs/", "rt/", "oracle/"],
        cwd=REPO,
        capture_output=True,
        text=True,
    )
    print(f"Broad 'novel' grep in converter dirs (exit {p2.returncode}):")
    if p2.stdout.strip():
        print(p2.stdout[:1000])
    else:
        print("  0 matches")


if __name__ == "__main__":
    main()
