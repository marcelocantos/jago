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
	// A condition affects the operations whose own wiring reaches a bean
	// it governs (second review, finding 7). One that governs only
	// inactive beans affects every converted operation: the binary must
	// evaluate it to refuse a configuration that would register them,
	// and their code was left out of every operation's closure.
	affects := map[string][]string{}
	for _, name := range opNames {
		for _, o := range ops[name].reach.Opaque {
			affects[o.Class] = append(affects[o.Class], name)
		}
	}
	for _, o := range wplan.Opaque {
		if len(affects[o.Class]) == 0 {
			affects[o.Class] = append([]string{}, opNames...)
		}
	}
	asserted := map[string]bool{}
	assertedKeys := map[string][]string{}
	sendBack := false
	// Stage 2 asks about a condition its evaluation reaches under a
	// reference configuration (docs/design/generator.md). One that no
	// reference configuration reaches (earlier guards on the same
	// candidate or configuration class decide first) is not asked: the
	// binary refuses, naming it, any configuration that reaches it, and
	// the region says which values of which keys do (DECISIONS.md G27).
	reached := reachedConditions(a.refs, wplan)
	st.unreached = map[string]bool{}
	for _, o := range wplan.Opaque {
		if !reached[o.Class] {
			st.unreached[o.Class] = true
		}
	}
	for _, o := range wplan.Opaque {
		if st.unreached[o.Class] {
			continue
		}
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
// sets and the single point's configuration. A key's fingerprint covers
// what reads it (guards, @Value sites, conditions) and the closure of
// every converted operation whose own wiring reads it, since the value
// is used wherever that code carries it (second review, finding 4).
// Any change to such a closure voids the decision, a use of the value
// or not.
func (st *State) constrainQuestions(wplan *gen.WiringPlan, ops map[string]*opWork, opNames []string, assertedKeys map[string][]string) (map[string][]string, string) {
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
			var users []string
			for _, name := range opNames {
				if len(keyReaders(st, ops[name].reach, key)) > 0 {
					fmt.Fprintf(fp, "operation %s closure %s\n", name, ops[name].res.Fingerprint)
					users = append(users, name)
				}
			}
			q := decisions.Question{
				ID:          d.ID,
				Site:        "configuration key " + key,
				Observed:    map[string]any{"read_by": readers, "used_by_operations": users, "answer": "allowed: the values the binary accepts; any other value is refused at startup"},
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

// activeParticipant is a definition-phase participant active under at
// least one reference configuration.
type activeParticipant struct {
	Participant
	activeIn []string
}

// participantQuestions asks one question per definition-phase
// participant that is active under a reference configuration and that
// packs/participants.yaml does not model (docs/design/generator.md,
// "Definition-phase participants are decision points";
// internal/gen/DECISIONS.md G25). Such code can register any bean or
// filter, so a decision about it can affect every converted operation.
// keep-on-java sends them all back to Java; an assertion (risky, with
// evidence covering every converted operation) states that it changes
// nothing they do, and then the beans the witness saw registered with
// no static candidate, under every reference configuration, are added
// to the wiring as presence-only candidates so that guards over beans
// see them as Spring did. With no operation converted nothing is
// asked: the binary only proxies.
func (st *State) participantQuestions(a *convertArgs, ops map[string]*opWork, opNames []string) ([]*wiring.Candidate, bool) {
	if len(opNames) == 0 {
		return nil, false
	}
	// The first advised method of a converted operation's wiring: a
	// processor modelled only without one is asked about with it.
	advised := ""
	for _, name := range opNames {
		if w := ops[name]; w != nil && len(w.advised) > 0 {
			advised = name + " goes through the proxy of " + strings.ReplaceAll(w.advised[0].Key, "/", ".")
			break
		}
	}
	sendBack, asserted := false, false
	for _, shared := range a.participants {
		ap := *shared // a later round may have no advised method
		if ap.Modelled && ap.unlessAdvised && advised != "" {
			ap.Modelled, ap.Why = false, "modelled, but "+advised+"; "+ap.Why
		}
		if ap.Modelled {
			continue
		}
		id := "participant:" + strings.ReplaceAll(ap.Class, "/", ".")
		site := fmt.Sprintf("%s %s, imported by %s", ap.Kind, strings.ReplaceAll(ap.Class, "/", "."), strings.ReplaceAll(ap.Source, "/", "."))
		if ap.Kind == "processor" {
			id = "participant:" + strings.ReplaceAll(ap.Source, "/", ".")
			if !strings.Contains(ap.Source, "#") {
				// Registered by a registrar or the class itself: the
				// bean's name tells it from the registrar's question.
				id += "#" + ap.Bean
			}
			site = fmt.Sprintf("bean %s of type %s, declared by %s", ap.Bean, strings.ReplaceAll(ap.Class, "/", "."), strings.ReplaceAll(ap.Source, "/", "."))
		}
		fp := sha256.New()
		fmt.Fprintf(fp, "%s %s %s %s\n", ap.Kind, ap.Class, ap.Source, ap.Bean)
		cls, _, _ := strings.Cut(ap.Source, "#")
		for _, c := range []string{ap.Class, cls} {
			fmt.Fprintf(fp, "%s %s\n", c, classFingerprint(st, c))
		}
		q := decisions.Question{
			ID:   id,
			Site: site,
			Observed: map[string]any{
				"can":       ap.Can,
				"active_in": ap.activeIn,
				"why":       ap.Why,
				"witness_beans_without_a_static_candidate": witnessOnly(a),
				"answer": "keep-on-java: every converted operation stays on Java while it is active. assertion with holds: true: it changes nothing the converted operations do (risky: an oracle report of this build with a passed case for every converted operation, and a measurement: the oracle's replay against the real JVM with the participant left out, every case the same); the beans the witness saw with no static candidate are then added to the wiring as presence-only beans",
			},
			Permitted:   []string{decisions.KindKeepOnJava, decisions.KindAssertion},
			Fingerprint: hex.EncodeToString(fp.Sum(nil)),
			Affects:     append([]string{}, opNames...),
		}
		d := st.Resolver.Ask(q)
		if d == nil {
			continue
		}
		switch d.Kind {
		case decisions.KindKeepOnJava:
			qq := q
			for _, op := range opNames {
				a.later[op] = &LaterBlocker{Stage: "decision", What: "definition-phase participant " + strings.TrimPrefix(id, "participant:") + " is active, kept on Java by decision " + id, Count: 1, question: &qq}
			}
			sendBack = true
		case decisions.KindAssertion:
			if v, ok := d.Answer["holds"].(bool); !ok || !v {
				st.Resolver.Refuse(q, "an assertion about a participant answers holds: true (it changes nothing the converted operations do); otherwise keep them on Java")
				continue
			}
			// Never on reasoning alone, -provisional or not: the
			// real JVM, run without the participant, has to answer
			// the suite the same (🎯T29.1).
			// The beans the participant contributes, from the build: the
			// bean a processor is registered as; for a selector or
			// registrar, which names none of its own, every bean the
			// witness saw that no static candidate accounts for.
			beans := witnessOnly(a)
			if ap.Kind == "processor" {
				beans = []string{ap.Bean}
			}
			if why := st.Resolver.MeasurementProblem(d, q.Affects, beans); why != "" {
				st.Resolver.Refuse(q, why)
				continue
			}
			asserted = true
		}
	}
	if !asserted || sendBack {
		return nil, sendBack
	}
	var presence []*wiring.Candidate
	for _, name := range witnessOnly(a) {
		b := a.refs[0].facts.Beans[name]
		typ := strings.ReplaceAll(stripCGLIB(b.Type), ".", "/")
		presence = append(presence, &wiring.Candidate{Name: name, Type: typ, Types: append([]string{typ}, st.Analysis.Ix.Supers(typ)...), Source: "jago/witness#" + name, Presence: true})
	}
	return presence, false
}

// witnessOnly lists the beans Spring registered under every reference
// configuration that no static candidate accounts for.
func witnessOnly(a *convertArgs) []string {
	known := map[string]bool{}
	for _, c := range a.universe.Candidates {
		known[c.Name] = true
	}
	var out []string
	for name := range a.refs[0].facts.Beans {
		if known[name] {
			continue
		}
		all := true
		for _, r := range a.refs[1:] {
			if _, ok := r.facts.Beans[name]; !ok {
				all = false
			}
		}
		if all {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// reachedConditions lists the condition classes the wiring's evaluation
// calls under some reference configuration, Spring's outcome answering
// each.
func reachedConditions(refs []*referenceEnv, wplan *gen.WiringPlan) map[string]bool {
	out := map[string]bool{}
	for _, r := range refs {
		answer := witnessAnswer(r.facts, nil)
		conds := wildcard(wplan.Universe, func(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
			out[g.Class] = true
			return answer(ctx, g)
		})
		ctx := &wiring.Context{Env: r.env, WebApplication: wplan.Universe.WebApplication, Conditions: conds, Gates: wplan.Gates}
		ctx.Evaluate(wplan.Included)
	}
	return out
}

// opaqueRefusal answers a condition with no Go implementation as the
// binary does: it cannot, and the configuration is refused.
func opaqueRefusal(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
	return false, &wiring.OpaqueError{Candidate: g.Source, Guard: *g}
}
