#!/usr/bin/env python3
"""Mechanically verify corpus/corpus.yaml, SHA-256 family ordering, strata, and leakage."""
import hashlib
import json
import os
import subprocess
import sys
import yaml

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "../../.."))
CORPUS_YAML = os.path.join(ROOT, "corpus/corpus.yaml")
SEALED_DIR = os.path.join(ROOT, "corpus/sealed")

def sha256_family(name: str) -> str:
    return hashlib.sha256(name.lower().encode("utf-8")).hexdigest()

def main():
    with open(CORPUS_YAML) as f:
        data = yaml.safe_load(f)

    services = data["services"]
    excluded = data.get("excluded", [])
    print(f"Total listed services: {len(services)} (rule: 14-18)")
    print(f"Total excluded entries: {len(excluded)}")

    # Schema checks
    req_fields = ["name", "family", "repo", "rev", "boot_major", "features", "build_tool", "jdk", "held_out"]
    req_features = ["mvc", "jdbc", "jpa_writes", "security", "messaging"]
    schema_errors = []
    for s in services:
        for rf in req_fields:
            if rf not in s:
                schema_errors.append(f"{s.get('name')}: missing {rf}")
        if len(str(s.get("rev", ""))) != 40:
            schema_errors.append(f"{s['name']}: rev length != 40 ({s.get('rev')})")
        if s.get("boot_major") not in (2, 3, 4):
            schema_errors.append(f"{s['name']}: invalid boot_major {s.get('boot_major')}")
        feats = s.get("features", {})
        for rfe in req_features:
            if rfe not in feats or not isinstance(feats[rfe], bool):
                schema_errors.append(f"{s['name']}: missing/non-bool feature {rfe}")
        if s["held_out"] and "recipe" in s:
            schema_errors.append(f"{s['name']}: held_out=true but recipe published in corpus.yaml")
        if not s["held_out"] and "recipe" not in s:
            schema_errors.append(f"{s['name']}: held_out=false but missing recipe in corpus.yaml")

    for ex in excluded:
        if not ex.get("rev") or len(str(ex["rev"])) != 40:
            schema_errors.append(f"excluded {ex.get('name')}: rev invalid ({ex.get('rev')!r})")
        if not ex.get("reason"):
            schema_errors.append(f"excluded {ex.get('name')}: missing reason")

    print(f"Schema errors: {len(schema_errors)}")
    for e in schema_errors:
        print("  ERROR:", e)

    # Boot strata
    boot_counts = {2: [], 3: [], 4: []}
    for s in services:
        boot_counts[s["boot_major"]].append(s["name"])
    print("\nBoot major strata:")
    for b in (2, 3, 4):
        print(f"  Boot {b}: {len(boot_counts[b])} -> {boot_counts[b]}")

    # Feature strata
    print("\nFeature strata (declared):")
    for feat in req_features:
        matched = [s["name"] for s in services if s["features"][feat]]
        non_held = [s["name"] for s in services if s["features"][feat] and not s["held_out"]]
        print(f"  {feat}: {len(matched)} total ({len(non_held)} non-held-out) -> {matched}")

    # Family caps & held_out consistency
    families = {}
    for s in services:
        families.setdefault(s["family"], []).append(s)
    print(f"\nFamilies: {len(families)}")
    for fam, svcs in sorted(families.items(), key=lambda kv: sha256_family(kv[0])):
        held_vals = {x["held_out"] for x in svcs}
        split_err = " SPLIT-FAMILY-ERROR!" if len(held_vals) > 1 else ""
        cap_err = " CAP-ERROR!" if len(svcs) > 2 else ""
        print(f"  {sha256_family(fam)[:16]}  {fam:18s} count={len(svcs)} held_out={svcs[0]['held_out']} services={[x['name'] for x in svcs]}{split_err}{cap_err}")

    # JDBC-write families
    jdbc_write_fams = ["reitti", "petclinic", "alf.io"]
    print("\nJDBC-write families ordered by SHA-256:")
    ordered_jw = sorted(jdbc_write_fams, key=sha256_family)
    for i, fam in enumerate(ordered_jw, 1):
        print(f"  {i}. {sha256_family(fam)[:16]}  {fam}")

    print("\nWhat if onboarding-service and blog-api were also included:")
    extended_jw = sorted(jdbc_write_fams + ["onboarding-service", "blog-api"], key=sha256_family)
    for i, fam in enumerate(extended_jw, 1):
        print(f"  {i}. {sha256_family(fam)[:16]}  {fam}")

    # Compare the two interpretations of "Every other family"
    all_fams_sorted = sorted(families.keys(), key=sha256_family)

    print("\n--- Interpretation B (Clerk's DECISIONS.md): all non-petclinic families in one list ---")
    clerk_list = [f for f in all_fams_sorted if f != "petclinic"]
    for idx, fam in enumerate(clerk_list, 1):
        mult3 = (idx % 3 == 0)
        actual = families[fam][0]["held_out"]
        note = ""
        if fam == "reitti":
            note = " (pilot; occupies slot 9, not held out)"
        elif fam == "alf.io":
            note = " (T1 holdout; not every-third slot)"
        print(f"  {idx:2d}. {sha256_family(fam)[:16]}  {fam:18s} mult3={str(mult3):5s} actual_held_out={str(actual):5s}{note}")

    print("\n--- Interpretation A (Literal rule: 'Every other family' excludes pilot=reitti and T1=alf.io, and skips petclinic) ---")
    literal_list = [f for f in all_fams_sorted if f not in ("petclinic", "reitti", "alf.io")]
    for idx, fam in enumerate(literal_list, 1):
        mult3 = (idx % 3 == 0)
        actual = families[fam][0]["held_out"]
        diff = " <-- DIFFERS FROM CORPUS.YAML" if (mult3 != actual) else ""
        print(f"  {idx:2d}. {sha256_family(fam)[:16]}  {fam:18s} mult3={str(mult3):5s} actual_held_out={str(actual):5s}{diff}")

    # Sealed directory check
    print("\nSealed directory contents:")
    sealed_files = sorted(os.listdir(SEALED_DIR))
    print(" ", sealed_files)
    held_out_names = {s["name"] for s in services if s["held_out"]}
    print("  Held-out services in corpus.yaml:", sorted(held_out_names))
    for fn in sealed_files:
        if fn.endswith(".yaml"):
            with open(os.path.join(SEALED_DIR, fn)) as f:
                sd = yaml.safe_load(f)
            print(f"  sealed/{fn}: name={sd.get('name')} has_t1={'t1' in sd}")

if __name__ == "__main__":
    main()
