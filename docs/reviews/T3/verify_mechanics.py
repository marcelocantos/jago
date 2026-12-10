#!/usr/bin/env python3
"""Mechanically re-derive corpus/selection-rule.md against corpus/corpus.yaml and corpus/sealed/."""
import hashlib
import os
import sys
import yaml

REPO_ROOT = "/Users/marcelo/work/github.com/marcelocantos/jago"
CORPUS_YAML = os.path.join(REPO_ROOT, "corpus/corpus.yaml")
SEALED_DIR = os.path.join(REPO_ROOT, "corpus/sealed")

with open(CORPUS_YAML) as f:
    data = yaml.safe_load(f)

services = data.get("services", [])
excluded = data.get("excluded", [])

print(f"Total listed services: {len(services)} (rule: 14..18)")
print(f"Total excluded services: {len(excluded)}")

# 1. Schema check (Criterion 1 + selection-rule.md "What the clerk publishes")
required_top = ["name", "family", "repo", "rev", "boot_major", "features", "build_tool", "jdk", "held_out"]
required_features = ["mvc", "jdbc", "jpa_writes", "security", "messaging"]

print("\n=== SCHEMA CHECK ===")
for s in services:
    name = s.get("name", "<missing>")
    missing = [k for k in required_top if k not in s]
    if missing:
        print(f"  [ERROR] {name}: missing fields {missing}")
    feats = s.get("features", {})
    missing_f = [k for k in required_features if k not in feats]
    if missing_f:
        print(f"  [ERROR] {name}: missing features {missing_f}")
    non_bool_f = [k for k in required_features if k in feats and not isinstance(feats[k], bool)]
    if non_bool_f:
        print(f"  [ERROR] {name}: non-bool features {non_bool_f}")
    if s.get("boot_major") not in (2, 3, 4):
        print(f"  [ERROR] {name}: invalid boot_major={s.get('boot_major')}")
    if not (isinstance(s.get("rev"), str) and len(s["rev"]) == 40):
        print(f"  [WARN] {name}: rev not 40-char SHA: {s.get('rev')}")
    if s.get("held_out"):
        if "recipe" in s:
            print(f"  [ERROR] {name}: held_out service publishes recipe in corpus.yaml!")
        sealed_path = os.path.join(SEALED_DIR, f"{name}.yaml")
        if not os.path.exists(sealed_path):
            print(f"  [ERROR] {name}: held_out service missing {sealed_path}")
        else:
            with open(sealed_path) as sf:
                sd = yaml.safe_load(sf)
            if not sd.get("recipe"):
                print(f"  [ERROR] {name}: sealed file missing recipe")
    else:
        if "recipe" not in s:
            print(f"  [ERROR] {name}: non-held-out service missing recipe")
        else:
            r = s["recipe"]
            for rk in ["subdir", "build", "jar", "source_roots", "dependencies", "boot", "ready", "reference_configs"]:
                if rk not in r:
                    print(f"  [WARN] {name}: recipe missing {rk}")

# Check excluded
print("\n=== EXCLUDED CHECK ===")
for e in excluded:
    print(f"  {e.get('name')}: rev={e.get('rev')!r} repo={e.get('repo')} reason_len={len(e.get('reason',''))}")

# 2. Strata counts
print("\n=== STRATA COUNTS ===")
boot_counts = {2: [], 3: [], 4: []}
feat_counts = {k: [] for k in required_features}
for s in services:
    boot_counts[s["boot_major"]].append(s["name"])
    for k in required_features:
        if s["features"][k]:
            feat_counts[k].append(s["name"])

for b, names in sorted(boot_counts.items()):
    req = 4 if b in (2, 3) else 3
    status = "OK" if len(names) >= req else "MISS"
    print(f"  Boot {b}: {len(names)} (need >={req}) [{status}]: {names}")

for k, names in feat_counts.items():
    status = "OK" if len(names) >= 3 else "MISS"
    print(f"  Feature {k}: {len(names)} (need >=3) [{status}]: {names}")

# Check spring-projects/spring-petclinic present
has_classic_petclinic = any(s["repo"].rstrip("/") == "https://github.com/spring-projects/spring-petclinic" for s in services)
print(f"  Contains spring-projects/spring-petclinic: {has_classic_petclinic}")

# 3. Family caps and whole-family held_out consistency
print("\n=== FAMILIES & CAPS ===")
families = {}
for s in services:
    fam = s["family"]
    families.setdefault(fam, []).append(s)

multi_3 = 0
for fam, members in sorted(families.items()):
    held_vals = {m["held_out"] for m in members}
    if len(held_vals) > 1:
        print(f"  [ERROR] Family {fam} split across held_out={held_vals}!")
    repos = {m["repo"] for m in members}
    cap_ok = len(members) <= 2 or (len(members) == 3 and len(repos) == 1)
    if len(members) == 3:
        multi_3 += 1
    print(f"  {fam}: {len(members)} service(s) {[m['name'] for m in members]}, held_out={list(held_vals)[0]}, cap_ok={cap_ok}")
if multi_3 > 1:
    print(f"  [ERROR] {multi_3} families have 3 services (max 1 allowed)")

# 4. SHA-256 hash order and every-third held-out selection
print("\n=== SHA-256 FAMILY ORDER ===")
def h(fam_name: str) -> str:
    return hashlib.sha256(fam_name.lower().encode("utf-8")).hexdigest()

all_fams = sorted(families.keys(), key=h)
for fam in all_fams:
    ho = families[fam][0]["held_out"]
    pilot = any(m.get("pilot") for m in families[fam])
    print(f"  {h(fam)[:12]}  {fam:<16} held_out={str(ho):<5} pilot={pilot}")

print("\n=== HELD-OUT EVERY-THIRD RE-DERIVATION (skipping petclinic) ===")
# Rule:
# "Order those [JDBC-write] families by the SHA-256 of the family name (lower-case, UTF-8), ascending:
#  - the first is the pilot family and is not held out;
#  - the second is held out and supplies the service for T1;
#  - the rest follow the general rule below.
# Every other family is ordered by the same hash; every third family in that order (the 3rd, 6th, ...) is held out.
# Whole families are held out, never single services. PetClinic's family is never held out (makers have already seen it); skip it when counting."
non_pilot_non_petclinic = [f for f in all_fams if f != "petclinic"]
expected_held_out = set()
for idx, fam in enumerate(non_pilot_non_petclinic, start=1):
    is_3rd = (idx % 3 == 0)
    if is_3rd:
        expected_held_out.add(fam)
    actual = families[fam][0]["held_out"]
    match = "MATCH" if actual == is_3rd else "MISMATCH"
    print(f"  pos {idx:2d}: {h(fam)[:12]} {fam:<16} rule_held_out={str(is_3rd):<5} actual={str(actual):<5} [{match}]")

# Also check hashes mentioned in DECISIONS.md
print("\n=== CANDIDATE HASHES MENTIONED IN DECISIONS.md ===")
for name in ["cas", "jeesite", "fineract", "gravitee", "nacos", "thingsboard", "petclinic", "shenyu", "mall", "ruoyi", "xxl-job"]:
    print(f"  {h(name)[:12]}  {name}")

# Check YAML order of services
print("\n=== YAML ORDER VS HASH ORDER ===")
yaml_fams = [s["family"] for s in services]
print(f"  corpus.yaml family sequence: {yaml_fams}")
print(f"  hash-sorted non-petclinic:   {non_pilot_non_petclinic}")
