// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/wiring"
)

// Key states (docs/design/principles.md section 3).
const (
	KeyFree        = "free"        // every alternative is convertible: a run-time switch
	KeyConstrained = "constrained" // some alternatives are unsupported: checked at startup
	KeyFixed       = "fixed"       // one allowed value
)

// KeyStatus is one decision point of the supported region: a
// configuration key that the wiring's guards consult.
type KeyStatus struct {
	Key   string `json:"key"`
	State string `json:"state"`
	// Allowed and Refused partition the alternatives the guards can
	// tell apart. "(unset)" stands for the key being absent and
	// "(any other value)" for a value no guard names.
	Allowed []string `json:"allowed"`
	Refused []string `json:"refused,omitempty"`
	// Why gives, for each refused alternative, the first reason.
	Why map[string]string `json:"why,omitempty"`
	// Reference is the key's value in each reference configuration.
	Reference map[string]string `json:"reference"`
	// ByDecision is set when the decisions file constrains the key.
	ByDecision bool `json:"by_decision,omitempty"`
}

const (
	altUnset = "(unset)"
	altOther = "(any other value)"
	// otherValue is the stand-in for a value no guard names.
	otherValue = "jago-some-other-value"
)

// override is an environment with one key replaced.
type override struct {
	base  wiring.Env
	key   string
	value string
	unset bool
}

func canonicalKey(k string) string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(k))
}

func (o override) Get(key string) (string, bool) {
	if canonicalKey(key) == canonicalKey(o.key) {
		if o.unset {
			return "", false
		}
		return o.value, true
	}
	return o.base.Get(key)
}

func (o override) AcceptsProfiles(expr string) bool {
	if o.key != "spring.profiles.active" {
		return o.base.AcceptsProfiles(expr)
	}
	// A profile expression against the overridden set. Only single
	// names and negations appear in guards the generator emits.
	active := map[string]bool{}
	if !o.unset {
		for _, p := range strings.Split(o.value, ",") {
			active[strings.TrimSpace(p)] = true
		}
	}
	if len(active) == 0 {
		active["default"] = true
	}
	return evalProfile(expr, active)
}

// evalProfile evaluates a profile expression with !, & and |.
func evalProfile(expr string, active map[string]bool) bool {
	expr = strings.TrimSpace(expr)
	if i := strings.IndexByte(expr, '|'); i >= 0 && !strings.Contains(expr, "(") {
		return evalProfile(expr[:i], active) || evalProfile(expr[i+1:], active)
	}
	if i := strings.IndexByte(expr, '&'); i >= 0 && !strings.Contains(expr, "(") {
		return evalProfile(expr[:i], active) && evalProfile(expr[i+1:], active)
	}
	if strings.HasPrefix(expr, "!") {
		return !evalProfile(expr[1:], active)
	}
	return active[strings.Trim(expr, "() ")]
}

// CheckConfig says whether one configuration lies inside the
// supported region: every bean the converted operations need, as that
// configuration selects it, is one Go implements. It runs the same
// guard evaluation and dependency resolution the generated binary
// runs at startup, with constructors that only resolve.
func (p *WiringPlan) CheckConfig(env wiring.Env, conditions map[string]wiring.CustomCondition) error {
	conds := wiring.Builtin()
	for k, v := range conditions {
		conds[k] = v
	}
	ctx := &wiring.Context{Env: env, WebApplication: p.Universe.WebApplication, Conditions: conds, Gates: p.Gates}
	traces, err := ctx.Evaluate(p.Included)
	if err != nil {
		return err
	}
	for _, t := range traces {
		if t.Registered && p.Inactive[t.Candidate.Source] {
			return &InactiveError{Candidate: t.Candidate}
		}
	}
	factories := map[string]wiring.Factory{}
	// A configuration class's @Autowired methods run once the bean is
	// registered (internal/gen/DECISIONS.md G8): their injections are
	// resolved after the factory returns.
	pending := map[string][]Injection{}
	resolve := func(k *wiring.Container, ins []Injection) error {
		for _, in := range ins {
			switch in.Kind {
			case InjectDerived:
				if _, err := k.Get(in.Type, "", "", false); err != nil {
					return err
				}
			case InjectBean, InjectOptional:
				if _, err := k.Get(in.Type, in.Name, in.Qualifier, in.Kind == InjectOptional); err != nil {
					return err
				}
			case InjectAll:
				if _, err := k.All(in.Type); err != nil {
					return err
				}
			}
		}
		return nil
	}
	finish := func(k *wiring.Container, source string) error {
		ins, ok := pending[source]
		if !ok {
			return nil
		}
		delete(pending, source)
		return resolve(k, ins)
	}
	for _, c := range p.Included {
		impl := p.Impl[c]
		if impl == nil {
			continue
		}
		factories[c.Source] = func(k *wiring.Container) (any, error) {
			if impl.Deferred() {
				var later []Injection
				for _, m := range impl.Methods {
					later = append(later, m.Injections...)
				}
				pending[c.Source] = later
			}
			if impl.Config != nil {
				if _, err := k.Build(impl.Config, "configuration class "+impl.Config.Name); err != nil {
					return nil, err
				}
			}
			for _, in := range impl.Immediate() {
				switch in.Kind {
				case InjectDerived:
					if _, err := k.Get(in.Type, "", "", false); err != nil {
						return nil, err
					}
				case InjectBean, InjectOptional:
					if _, err := k.Get(in.Type, in.Name, in.Qualifier, in.Kind == InjectOptional); err != nil {
						return nil, err
					}
				case InjectAll:
					if _, err := k.All(in.Type); err != nil {
						return nil, err
					}
				}
			}
			return struct{}{}, nil
		}
	}
	k := wiring.NewContainer(ctx, factories)
	for _, t := range traces {
		impl := p.Impl[t.Candidate]
		if !t.Registered || impl == nil || impl.Kind == ImplPack {
			continue
		}
		// Application singletons are created eagerly, as Spring does.
		if _, err := k.Build(t.Candidate, "bean "+t.Candidate.Name); err != nil {
			return err
		}
		if err := finish(k, t.Candidate.Source); err != nil {
			return err
		}
	}
	// What the proxies and the web layer ask for: the transaction
	// manager, the security filter chains, beans a security expression
	// names.
	for _, t := range p.NeedTypes {
		var err error
		if t == TypeSecurityFilterChain {
			_, err = k.All(t)
		} else {
			_, err = k.Get(t, "", "", false)
		}
		if err != nil {
			return err
		}
	}
	for _, n := range p.NeedNames {
		if _, err := k.ByName(n); err != nil {
			return err
		}
	}
	return nil
}

// InactiveError reports a configuration that registers a bean no
// reference configuration registers: its code was left out of every
// operation, so the binary refuses it.
type InactiveError struct {
	Candidate *wiring.Candidate
}

func (e *InactiveError) Error() string {
	return fmt.Sprintf("bean %s (%s) would be registered; no reference configuration registers it, so its code is not part of the converted operations", e.Candidate.Name, e.Candidate.Source)
}

// alternatives lists the values of a key that the included guards can
// tell apart.
func (p *WiringPlan) alternatives(key string) []string {
	set := map[string]bool{altUnset: true, altOther: true}
	visit := func(gs []wiring.Guard) {
		for _, g := range gs {
			switch g.Kind {
			case wiring.OnProperty:
				prefix := g.Prefix
				if prefix != "" && !strings.HasSuffix(prefix, ".") {
					prefix += "."
				}
				for _, n := range g.Names {
					if canonicalKey(prefix+n) != canonicalKey(key) {
						continue
					}
					if g.HavingValue == "" {
						set["false"] = true
					} else {
						set[g.HavingValue] = true
					}
				}
			case wiring.OnThreading:
				if key == "spring.threads.virtual.enabled" {
					set["true"], set["false"] = true, true
				}
			case wiring.OnWebApplication, wiring.OnNotWebApplication:
				if key == "spring.main.web-application-type" {
					set["servlet"], set["reactive"], set["none"] = true, true, true
				}
			case wiring.OnProfile:
				if key == "spring.profiles.active" {
					for _, expr := range g.Profiles {
						for _, name := range strings.FieldsFunc(expr, func(r rune) bool { return strings.ContainsRune("!&|() ", r) }) {
							set[name] = true
						}
					}
				}
			case wiring.Custom:
				if g.Class == "jago/NotExcluded" && key == "spring.autoconfigure.exclude" {
					set[g.Attrs["class"]] = true
				}
			}
		}
	}
	for _, c := range p.Included {
		visit(c.Guards)
	}
	for _, g := range p.Gates {
		visit(g.Guards)
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Region classifies every key the wiring consults, by varying it
// alone from each reference configuration. constrained maps keys the
// decisions file constrains to their allowed values. The first error
// returned is a reference configuration that is itself outside the
// region, which fails the build.
func (p *WiringPlan) Region(reference map[string]wiring.Env, conditions map[string]wiring.CustomCondition, constrained map[string][]string) ([]KeyStatus, error) {
	names := make([]string, 0, len(reference))
	for n := range reference {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := p.CheckConfig(reference[n], conditions); err != nil {
			return nil, fmt.Errorf("reference configuration %q is outside the supported region: %w", n, err)
		}
	}
	var out []KeyStatus
	for _, key := range p.Keys {
		ks := KeyStatus{Key: key, Reference: map[string]string{}, Why: map[string]string{}}
		for _, n := range names {
			if v, ok := reference[n].Get(key); ok {
				ks.Reference[n] = v
			} else {
				ks.Reference[n] = altUnset
			}
		}
		byDecision, decided := constrained[key]
		for _, alt := range p.alternatives(key) {
			ok := true
			why := ""
			if decided {
				ok = false
				for _, a := range byDecision {
					ok = ok || a == alt
				}
				why = "not in the set the decisions file allows"
			}
			for _, n := range names {
				if !ok {
					break
				}
				env := override{base: reference[n], key: key, value: alt, unset: alt == altUnset}
				if alt == altOther {
					env.value = otherValue
				}
				if err := p.CheckConfig(env, conditions); err != nil {
					ok = false
					why = fmt.Sprintf("from reference configuration %q: %v", n, err)
					var opaque *wiring.OpaqueError
					if errors.As(err, &opaque) {
						why = fmt.Sprintf("from reference configuration %q: reaches %s, which has no implementation", n, opaque.Guard.Class)
					}
				}
			}
			if ok {
				ks.Allowed = append(ks.Allowed, alt)
			} else {
				ks.Refused = append(ks.Refused, alt)
				ks.Why[alt] = why
			}
		}
		ks.ByDecision = decided
		switch {
		case len(ks.Refused) == 0:
			ks.State = KeyFree
		case len(ks.Allowed) == 1:
			ks.State = KeyFixed
		default:
			ks.State = KeyConstrained
		}
		if len(ks.Why) == 0 {
			ks.Why = nil
		}
		out = append(out, ks)
	}
	return out, nil
}

// GuardKeys lists the configuration keys a candidate's guards consult,
// its configuration classes' gates included, with the condition as
// written for each, sorted by key.
func (p *WiringPlan) GuardKeys(c *wiring.Candidate) map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	var walk func(gs []wiring.Guard)
	walk = func(gs []wiring.Guard) {
		for _, g := range gs {
			switch g.Kind {
			case wiring.OnGate:
				if seen[g.Gate] {
					continue
				}
				seen[g.Gate] = true
				if gate := p.Gates[g.Gate]; gate != nil {
					walk(gate.Guards)
					for _, imp := range gate.Importers {
						walk([]wiring.Guard{{Kind: wiring.OnGate, Gate: imp}})
					}
				}
			case wiring.OnProperty:
				prefix := g.Prefix
				if prefix != "" && !strings.HasSuffix(prefix, ".") {
					prefix += "."
				}
				for _, n := range g.Names {
					out[prefix+n] = append(out[prefix+n], g.Why)
				}
			case wiring.OnProfile:
				out["spring.profiles.active"] = append(out["spring.profiles.active"], g.Why)
			case wiring.OnThreading:
				out["spring.threads.virtual.enabled"] = append(out["spring.threads.virtual.enabled"], g.Why)
			case wiring.OnWebApplication, wiring.OnNotWebApplication:
				out["spring.main.web-application-type"] = append(out["spring.main.web-application-type"], g.Why)
			case wiring.Custom:
				if g.Class == "jago/NotExcluded" {
					out["spring.autoconfigure.exclude"] = append(out["spring.autoconfigure.exclude"], g.Why)
				}
			}
		}
	}
	walk(c.Guards)
	return out
}

// InactiveRefusals says, for each inactive bean source, which keys
// select it and which values the region allows for each
// (docs/design/generator.md, "A refusal names what to change"). A
// source whose guards consult no key (only conditions or beans) says
// so.
func (p *WiringPlan) InactiveRefusals(region []KeyStatus) map[string]string {
	byKey := map[string]KeyStatus{}
	for _, k := range region {
		byKey[canonicalKey(k.Key)] = k
	}
	out := map[string]string{}
	for _, c := range p.Included {
		if !p.Inactive[c.Source] {
			continue
		}
		keys := p.GuardKeys(c)
		if len(keys) == 0 {
			out[c.Source] = "; its guards consult no configuration key (they depend on conditions or other beans), so no single value is to blame"
			continue
		}
		var parts []string
		for _, k := range sortedKeys(keys) {
			ks, ok := byKey[canonicalKey(k)]
			allowed := "not classified"
			if ok && len(ks.Allowed) > 0 {
				allowed = strings.Join(ks.Allowed, ", ")
			}
			whys := append([]string{}, keys[k]...)
			sort.Strings(whys)
			parts = append(parts, fmt.Sprintf("%s (%s; allowed: %s)", k, strings.Join(dedupeSorted(whys), "; "), allowed))
		}
		out[c.Source] = "; it is selected by " + strings.Join(parts, ", and ")
	}
	return out
}
