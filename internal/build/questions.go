// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/rt/wiring"
)

// conditionQuestions asks one question per condition class with no Go
// implementation that guards the converted operations' wiring. It
// returns the honoured assertions, the keys each assertion constrains
// (derived from the condition's code), and whether a keep-on-java
// answer sent operations back to Java (the caller replans).
func (st *State) conditionQuestions(a *convertArgs, ops map[string]*opWork, opNames []string, wplan *gen.WiringPlan) (map[string]bool, map[string][]string, bool) {
	ix := st.Analysis.Ix
	affects := map[string][]string{}
	for _, name := range opNames {
		for _, o := range ops[name].wiring.Opaque {
			affects[o.Class] = append(affects[o.Class], name)
		}
	}
	asserted := map[string]bool{}
	assertedKeys := map[string][]string{}
	sendBack := false
	for _, o := range wplan.Opaque {
		dotted := strings.ReplaceAll(o.Class, "/", ".")
		reads := ConditionReads(ix, o.Class, conditionAttrs(wplan, o.Class))
		observed := map[string]any{}
		for _, r := range a.refs {
			observed[r.rc.Name] = witnessOutcome(r.facts, o.Class, o.Sources)
		}
		q := decisions.Question{
			ID:          "condition:" + dotted,
			Site:        fmt.Sprintf("condition class %s, guarding %s", dotted, strings.ReplaceAll(strings.Join(o.Sources, ", "), "/", ".")),
			Fingerprint: conditionFingerprint(st, o.Class, reads),
			Affects:     dedupeSorted(affects[o.Class]),
		}
		obs := map[string]any{"witness": observed, "why": o.Why, "reads": reads}
		if reads.Derived {
			q.Permitted = []string{decisions.KindAssertion, decisions.KindKeepOnJava}
			obs["answer"] = "assertion: holds: true or false for every configuration in the region; the binary then refuses any value of the keys the condition reads (reads.keys) other than the reference configurations' values and those the answer adds under keys:. keep-on-java: the operations it guards (affects) stay on Java."
		} else {
			q.Permitted = []string{decisions.KindKeepOnJava}
			q.Offered = "no assertion is offered: the keys this condition reads cannot be derived from its code (" + reads.Why + "), so nothing could hold the assertion to the configuration; keep-on-java keeps the operations it guards (affects) on Java"
			obs["answer"] = "keep-on-java: the operations it guards (affects) stay on Java"
		}
		q.Observed = obs
		d := st.Resolver.Ask(q)
		if d == nil {
			continue
		}
		switch d.Kind {
		case decisions.KindKeepOnJava:
			qq := q
			for _, op := range q.Affects {
				a.later[op] = &LaterBlocker{Stage: "decision", What: "guarded by " + dotted + ", kept on Java by decision " + q.ID, Count: 1, question: &qq}
				sendBack = true
			}
		case decisions.KindAssertion:
			v, ok := d.Answer["holds"].(bool)
			if !ok {
				st.Resolver.Refuse(q, "an assertion about a condition must answer holds: true or false")
				continue
			}
			if why := contradicts(a.refs, o, v); why != "" {
				st.Resolver.Refuse(q, why)
				continue
			}
			keys, why := assertionKeys(a.refs, reads, d.Answer["keys"])
			if why != "" {
				st.Resolver.Refuse(q, why)
				continue
			}
			asserted[o.Class] = v
			for k, vs := range keys {
				assertedKeys[k] = union(assertedKeys[k], vs)
			}
		}
	}
	return asserted, assertedKeys, sendBack
}

// conditionAttrs are the attributes of the annotation that carries a
// condition, at each guard naming it.
func conditionAttrs(p *gen.WiringPlan, class string) []map[string]string {
	var out []map[string]string
	visit := func(gs []wiring.Guard) {
		for _, g := range gs {
			if g.Kind == wiring.Custom && g.Class == class && len(g.Attrs) > 0 {
				out = append(out, g.Attrs)
			}
		}
	}
	for _, c := range p.Included {
		visit(c.Guards)
	}
	for _, name := range sortedKeys(p.Gates) {
		visit(p.Gates[name].Guards)
	}
	return out
}

// conditionFingerprint covers the condition class and every method its
// reads were derived from, and the keys derived: a change to any of
// them voids a decision about the condition.
func conditionFingerprint(st *State, class string, reads Reads) string {
	h := sha256.New()
	fmt.Fprintf(h, "class %s\n", classFingerprint(st, class))
	for _, m := range reads.Methods {
		cls, nd, _ := strings.Cut(m, ".")
		e, ok := st.App.Classes[cls]
		if !ok {
			continue
		}
		for _, mm := range e.Class.Methods {
			if mm.Name+mm.Descriptor == nd && mm.Code != nil {
				fmt.Fprintf(h, "method %s %x\n", m, mm.Code.Digest)
			}
		}
	}
	fmt.Fprintf(h, "reads %v %v %q\n", reads.Keys, reads.Derived, reads.Why)
	return hex.EncodeToString(h.Sum(nil))
}

// contradicts says why an asserted outcome is false under a reference
// configuration, where Spring's own outcome is known, or "".
func contradicts(refs []*referenceEnv, o gen.OpaqueCondition, holds bool) string {
	cls := strings.ReplaceAll(o.Class, "/", ".")
	for _, r := range refs {
		for _, src := range o.Sources {
			key := strings.ReplaceAll(strings.ReplaceAll(src, "/", "."), "#", ".")
			res, ok := r.facts.Conditions[key]
			if !ok {
				res, ok = r.facts.Conditions[strings.ReplaceAll(src, "/", ".")]
			}
			if ok {
				for _, oc := range res.Outcomes {
					if oc.Condition == cls && oc.Match != holds {
						return fmt.Sprintf("the assertion holds: %v contradicts Spring's own outcome (%v) at %s under reference configuration %q", holds, oc.Match, strings.ReplaceAll(src, "/", "."), r.rc.Name)
					}
				}
				continue
			}
			// A registered bean means every condition on its source held.
			if reg, known := sourceRegistered(r.facts, src); known && reg && !holds {
				return fmt.Sprintf("the assertion holds: false contradicts the witness: %s was registered under reference configuration %q, so the condition held there", strings.ReplaceAll(src, "/", "."), r.rc.Name)
			}
		}
	}
	return ""
}

// assertionKeys are the values each key a condition reads may take for
// an assertion about it to stand: the values the reference
// configurations give it (where the witness observed the outcome), and
// those the answer's keys: adds. A key in keys: that the condition does
// not read is refused: the reads come from the code, not from the
// decision's author.
func assertionKeys(refs []*referenceEnv, reads Reads, given any) (map[string][]string, string) {
	out := map[string][]string{}
	read := map[string]bool{}
	for _, k := range reads.Keys {
		read[k] = true
		for _, r := range refs {
			v, ok := r.env.Get(k)
			if !ok {
				v = "(unset)"
			}
			out[k] = union(out[k], []string{v})
		}
	}
	if given == nil {
		return out, ""
	}
	m, ok := given.(map[string]any)
	if !ok {
		return nil, "keys: must map each key the condition reads to the values for which the assertion holds"
	}
	for _, k := range sortedKeys(m) {
		if !read[k] {
			return nil, fmt.Sprintf("keys: names %s, which the condition does not read (it reads %v, derived from its code)", k, reads.Keys)
		}
		var vs []string
		switch x := m[k].(type) {
		case []any:
			for _, y := range x {
				vs = append(vs, fmt.Sprint(y))
			}
		default:
			vs = append(vs, fmt.Sprint(x))
		}
		out[k] = union(out[k], vs)
	}
	return out, ""
}

// constrainQuestions asks a question for each constrain decision in the
// file (key:<key> and region:single-point), each with a fingerprint
// over the code that reads the key, and returns the honoured allowed
// sets and the single point's configuration.
func (st *State) constrainQuestions(wplan *gen.WiringPlan, assertedKeys map[string][]string) (map[string][]string, string) {
	constrained := map[string][]string{}
	single := ""
	for _, d := range st.decisionsFile.Decisions {
		switch {
		case strings.HasPrefix(d.ID, "key:"):
			key := strings.TrimPrefix(d.ID, "key:")
			readers := keyReaders(st, wplan, key)
			fp := sha256.New()
			fmt.Fprintf(fp, "key %s\n", key)
			for _, r := range readers {
				fmt.Fprintf(fp, "%s\n", r)
			}
			q := decisions.Question{
				ID:          d.ID,
				Site:        "configuration key " + key,
				Observed:    map[string]any{"read_by": readers, "answer": "allowed: the values the binary accepts; any other value is refused at startup"},
				Permitted:   []string{decisions.KindConstrain},
				Fingerprint: hex.EncodeToString(fp.Sum(nil)),
			}
			if len(readers) == 0 {
				q.Observed.(map[string]any)["note"] = "nothing the converted operations' wiring evaluates reads this key"
			}
			got := st.Resolver.Ask(q)
			if got == nil {
				continue
			}
			var allowed []string
			if vs, ok := got.Answer["allowed"].([]any); ok {
				for _, v := range vs {
					allowed = append(allowed, fmt.Sprint(v))
				}
			}
			if len(allowed) == 0 {
				st.Resolver.Refuse(q, "a constrain decision must answer allowed: with at least one value")
				continue
			}
			constrained[key] = allowed
		case d.ID == "region:single-point":
			fp := sha256.New()
			for _, c := range wplan.Included {
				fmt.Fprintf(fp, "%s %s %s\n", c.Name, c.Source, guardText(c.Guards))
			}
			for _, name := range sortedKeys(wplan.Gates) {
				fmt.Fprintf(fp, "gate %s %v %s\n", name, wplan.Gates[name].Importers, guardText(wplan.Gates[name].Guards))
			}
			q := decisions.Question{
				ID:          d.ID,
				Site:        "the supported region",
				Observed:    map[string]any{"candidates": len(wplan.Included), "keys": wplan.Keys, "answer": "config: the reference configuration the region is narrowed to"},
				Permitted:   []string{decisions.KindConstrain},
				Fingerprint: hex.EncodeToString(fp.Sum(nil)),
			}
			got := st.Resolver.Ask(q)
			if got == nil {
				continue
			}
			cfg, _ := got.Answer["config"].(string)
			if cfg == "" {
				st.Resolver.Refuse(q, "region:single-point must answer config: <reference configuration>")
				continue
			}
			single = cfg
		}
	}
	return constrained, single
}

// keyReaders lists, in words, what in the wiring reads a key: guards on
// candidates and configuration classes, @Value injections, and the
// condition classes whose derived reads include it (by fingerprint).
func keyReaders(st *State, p *gen.WiringPlan, key string) []string {
	var out []string
	ck := canonicalKey(key)
	guardReads := func(g wiring.Guard) bool {
		switch g.Kind {
		case wiring.OnProperty:
			prefix := g.Prefix
			if prefix != "" && !strings.HasSuffix(prefix, ".") {
				prefix += "."
			}
			for _, n := range g.Names {
				if canonicalKey(prefix+n) == ck {
					return true
				}
			}
		case wiring.OnProfile:
			return ck == canonicalKey("spring.profiles.active")
		case wiring.OnThreading:
			return ck == canonicalKey("spring.threads.virtual.enabled")
		case wiring.OnWebApplication, wiring.OnNotWebApplication:
			return ck == canonicalKey("spring.main.web-application-type")
		case wiring.Custom:
			return g.Class == "jago/NotExcluded" && ck == canonicalKey("spring.autoconfigure.exclude")
		}
		return false
	}
	for _, c := range p.Included {
		for _, g := range c.Guards {
			if guardReads(g) {
				out = append(out, fmt.Sprintf("guard on %s (%s): %s", c.Name, c.Source, g.Why))
			}
		}
		if impl := p.Impl[c]; impl != nil {
			for _, in := range impl.All() {
				if in.Kind == gen.InjectValue && placeholderReads(in.Placeholder, ck) {
					out = append(out, fmt.Sprintf("@Value %q injected into %s (%s)", in.Placeholder, c.Name, c.Source))
				}
			}
		}
	}
	for _, name := range sortedKeys(p.Gates) {
		for _, g := range p.Gates[name].Guards {
			if guardReads(g) {
				out = append(out, fmt.Sprintf("guard on configuration class %s: %s", name, g.Why))
			}
		}
	}
	for _, o := range p.Opaque {
		reads := ConditionReads(st.Analysis.Ix, o.Class, conditionAttrs(p, o.Class))
		for _, k := range reads.Keys {
			if canonicalKey(k) == ck {
				out = append(out, fmt.Sprintf("condition %s (code %s)", strings.ReplaceAll(o.Class, "/", "."), conditionFingerprint(st, o.Class, reads)))
			}
		}
	}
	sort.Strings(out)
	return dedupeSorted(out)
}

func placeholderReads(expr, ck string) bool {
	for _, m := range placeholderKey.FindAllStringSubmatch(expr, -1) {
		if canonicalKey(m[1]) == ck {
			return true
		}
	}
	return false
}

func canonicalKey(k string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(k))
}

func guardText(gs []wiring.Guard) string {
	var parts []string
	for _, g := range gs {
		parts = append(parts, fmt.Sprintf("%s|%s|%s|%s", g.Kind, g.Why, g.Source, g.Class))
	}
	return strings.Join(parts, ";")
}

func union(a, b []string) []string {
	set := map[string]bool{}
	var out []string
	for _, x := range append(append([]string{}, a...), b...) {
		if !set[x] {
			set[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func intersect(a, b []string) []string {
	set := map[string]bool{}
	for _, x := range b {
		set[x] = true
	}
	var out []string
	for _, x := range a {
		if set[x] {
			out = append(out, x)
		}
	}
	return out
}

func dedupeSorted(in []string) []string {
	sorted := append([]string{}, in...)
	sort.Strings(sorted)
	var out []string
	for i, s := range sorted {
		if i == 0 || s != sorted[i-1] {
			out = append(out, s)
		}
	}
	return out
}
