// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/config"
	jsonwitness "github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/wiring"
)

// Options are the flags of a build.
type Options struct {
	// Version is the transpiler version.
	Version string
	// Provisional honours replacement and assertion decisions that
	// have no accepted evidence, and marks the output as provisional.
	Provisional bool
	// Output overrides the manifest's output directory.
	Output string
	// Work holds the source front end's output and the compile check's
	// caches; "<output>.work" when empty.
	Work string
	// NoCheck skips stage 6 (compiling the output). Tests that only
	// compare output use it; jago build never does.
	NoCheck bool
	// WiringOnly stops after stage 3 and returns the wiring plan
	// (jago wiringcheck).
	WiringOnly bool
}

// Result is what a build produced.
type Result struct {
	State *State
	// Region is the classification of every key the wiring consults.
	Region []gen.KeyStatus
	// Dir is the output directory written, Digest identifies its
	// content and Binary is the compiled program.
	Dir, Digest, Binary string
	// Output is the set of files (also when not written).
	Output *gen.Output
	// Wiring is the guarded wiring of the converted operations, and
	// Conditions the build-time answers of each reference
	// configuration's custom conditions.
	Wiring *gen.WiringPlan
}

// QuestionsError stops a build at open decision points; no Go is
// written.
type QuestionsError struct {
	Questions []decisions.Question
}

func (e *QuestionsError) Error() string {
	ids := make([]string, len(e.Questions))
	for i, q := range e.Questions {
		ids[i] = q.ID
	}
	return fmt.Sprintf("%d open decision points: answer them in the decisions file (the questions are in the plan): %s", len(e.Questions), strings.Join(ids, ", "))
}

// referenceEnv is one reference configuration's environment and the
// witness facts recorded under it.
type referenceEnv struct {
	rc    ReferenceConfig
	env   *config.Environment
	facts *witness.Facts
}

// Build runs every stage of docs/design/generator.md. It returns a
// *QuestionsError when decision points are open.
func Build(m *Manifest, opt *Options) (*Result, error) {
	version := opt.Version
	st, err := newState(m)
	if err != nil {
		return nil, err
	}
	out := opt.Output
	if out == "" {
		out = m.Path(m.Output)
	}
	work := opt.Work
	if work == "" {
		work = out + ".work"
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return nil, err
	}

	// Stage 2: the region. Every reference configuration's environment,
	// the candidate universe evaluated under each, and the bean sources
	// none of them registers.
	refs, err := loadReferences(st, work)
	if err != nil {
		return nil, err
	}
	universe := st.Analysis.Ix.Candidates()
	inactive, registered, err := inactiveSources(st, universe, refs)
	if err != nil {
		return nil, err
	}
	st.Analysis.SetInactive(inactive)

	// The source front end, once: stage 4 translates from it.
	var mdl *model.Model
	frontendOnce := func() error {
		if mdl != nil {
			return nil
		}
		mdl, err = frontEnd(st, work)
		return err
	}

	later := map[string]*LaterBlocker{}
	for round := 0; ; round++ {
		if round > 50 {
			return nil, fmt.Errorf("build: the stages did not settle on a set of operations")
		}
		st.replan(version, later)
		res, err := st.convert(&convertArgs{refs: refs, universe: universe, inactive: inactive, registered: registered, later: later, frontend: frontendOnce, model: func() *model.Model { return mdl }, opt: opt, out: out, work: work})
		if errors.Is(err, errReplan) {
			continue
		}
		return res, err
	}
}

var errReplan = errors.New("replan")

type convertArgs struct {
	refs       []*referenceEnv
	universe   *spring.Universe
	inactive   map[string]bool
	registered map[string]map[string]bool
	later      map[string]*LaterBlocker
	frontend   func() error
	model      func() *model.Model
	opt        *Options
	out, work  string
}

// convert runs stages 3 to 6 for the operations the plan converts. It
// returns errReplan after adding to a.later when an operation did not
// really close.
func (st *State) convert(a *convertArgs) (*Result, error) {
	m := st.Manifest
	ix := st.Analysis.Ix
	converted := st.Plan.Converted()

	// Advised methods and what the generated code asks of the wiring.
	enableMethodSecurity := false
	for _, n := range st.App.AppClasses() {
		if ix.Has(ix.ClassAnnotations(n), "org/springframework/security/config/annotation/method/configuration/EnableMethodSecurity") {
			enableMethodSecurity = true
		}
	}
	_, hasSecurity := st.App.Classes[gen.TypeSecurityFilterChain]
	securityVersion := jarVersion(st.App.Jars, "spring-security-core-")
	bootVersion := jarVersion(st.App.Jars, "spring-boot-")
	bootLine := ""
	if parts := strings.SplitN(bootVersion, ".", 3); len(parts) >= 2 {
		bootLine = parts[0] + "." + parts[1]
	}

	type opWork struct {
		res     *closure.Result
		wiring  *gen.WiringPlan
		roots   *closure.Result
		advised []gen.AdvisedMethod
	}
	replacements := st.beanReplacements(a.universe, a.opt.Provisional)
	ops := map[string]*opWork{}
	opNames := []string{}
	for _, res := range converted {
		name := res.Operation.Name
		w := &opWork{res: res}
		methods := map[string]bool{}
		classes := map[string]bool{}
		for _, k := range res.Methods {
			methods[k] = true
		}
		for _, c := range res.Classes {
			classes[c] = true
		}
		w.advised = advisedIn(ix, res.Methods, enableMethodSecurity)
		var needTypes, needNames []string
		for _, adv := range w.advised {
			if adv.Tx != nil {
				needTypes = append(needTypes, gen.TypePlatformTransactionManager)
			}
			if adv.Security != nil {
				for _, p := range adv.Security.BeforePaths {
					if strings.HasPrefix(p, "@") {
						bean, _, _ := strings.Cut(p[1:], ".")
						needNames = append(needNames, bean)
					}
				}
			}
		}
		if hasSecurity && res.Operation.Kind == "http" {
			needTypes = append(needTypes, gen.TypeSecurityFilterChain)
		}
		w.wiring = gen.PlanWiring(&gen.PlanArgs{Ix: ix, Universe: a.universe, Model: st.Model, Classes: classes, Methods: methods, NeedTypes: needTypes, NeedNames: needNames, Inactive: a.inactive, Replacements: replacements})
		if len(w.wiring.Unsupported) > 0 {
			a.later[name] = &LaterBlocker{Stage: "wiring", What: w.wiring.Unsupported[0].Error(), Count: len(w.wiring.Unsupported)}
			return nil, errReplan
		}
		// The operation's wiring must hold under every reference
		// configuration: a bean it needs that Go does not implement
		// keeps it on Java.
		for _, r := range a.refs {
			if err := w.wiring.CheckConfig(r.env, wildcard(w.wiring.Universe, witnessAnswer(r.facts, assertedFrom(st)))); err != nil {
				a.later[name] = &LaterBlocker{Stage: "region", What: fmt.Sprintf("under reference configuration %q: %v", r.rc.Name, err), Count: 1}
				return nil, errReplan
			}
		}
		// The code the wiring runs: constructors, bean methods,
		// injection and lifecycle methods.
		roots := wiringRoots(w.wiring)
		w.roots = st.Analysis.AnalyzeRoots("wiring of "+name, roots)
		if len(w.roots.Blockers) > 0 {
			b := w.roots.Blockers[0]
			a.later[name] = &LaterBlocker{Stage: "wiring code", What: b.Kind + " " + b.Name + " (in " + b.Where.Class + ")", Count: len(w.roots.Blockers)}
			return nil, errReplan
		}
		ops[name] = w
		opNames = append(opNames, name)
	}
	sort.Strings(opNames)

	// The wiring of every converted operation together.
	allMethods, allClasses := map[string]bool{}, map[string]bool{}
	var needTypes, needNames []string
	advisedByKey := map[string]gen.AdvisedMethod{}
	for _, name := range opNames {
		w := ops[name]
		for _, k := range append(append([]string{}, w.res.Methods...), w.roots.Methods...) {
			allMethods[k] = true
		}
		for _, c := range append(append([]string{}, w.res.Classes...), w.roots.Classes...) {
			allClasses[c] = true
		}
		for _, adv := range w.advised {
			advisedByKey[adv.Key] = adv
			if adv.Tx != nil {
				needTypes = append(needTypes, gen.TypePlatformTransactionManager)
			}
			if adv.Security != nil {
				for _, p := range adv.Security.BeforePaths {
					if strings.HasPrefix(p, "@") {
						bean, _, _ := strings.Cut(p[1:], ".")
						needNames = append(needNames, bean)
					}
				}
			}
		}
		if hasSecurity && w.res.Operation.Kind == "http" {
			needTypes = append(needTypes, gen.TypeSecurityFilterChain)
		}
	}
	wplan := gen.PlanWiring(&gen.PlanArgs{Ix: ix, Universe: a.universe, Model: st.Model, Classes: allClasses, Methods: allMethods, NeedTypes: needTypes, NeedNames: needNames, Inactive: a.inactive, Replacements: replacements})

	// Stage 2's questions: condition classes with no implementation
	// that guard the wiring. Each is an assertion, pre-filled with what
	// the witness observed under every reference configuration.
	asserted := map[string]bool{}
	assertedKeys := map[string][]string{}
	for _, o := range wplan.Opaque {
		observed := map[string]any{}
		for _, r := range a.refs {
			observed[r.rc.Name] = witnessOutcome(r.facts, o.Class, o.Sources)
		}
		q := decisions.Question{
			ID:          "condition:" + strings.ReplaceAll(o.Class, "/", "."),
			Site:        fmt.Sprintf("condition class %s, guarding %s", strings.ReplaceAll(o.Class, "/", "."), strings.ReplaceAll(strings.Join(o.Sources, ", "), "/", ".")),
			Observed:    map[string]any{"witness": observed, "why": o.Why, "answer": "holds: true or false, for every configuration in the region"},
			Permitted:   []string{decisions.KindAssertion, decisions.KindKeepOnJava},
			Fingerprint: classFingerprint(st, o.Class),
		}
		d := st.Resolver.Ask(q)
		if d == nil && a.opt.Provisional {
			if d0 := st.Resolver.Peek(q.ID); d0 != nil && d0.Kind == decisions.KindAssertion && d0.Fingerprint == q.Fingerprint {
				// -provisional honours it without evidence.
				st.Resolver.Open = st.Resolver.Open[:len(st.Resolver.Open)-1]
				st.Resolver.Honoured = append(st.Resolver.Honoured, d0)
				d = d0
			}
		}
		if d == nil {
			continue
		}
		v, ok := d.Answer["holds"].(bool)
		if !ok {
			st.Resolver.Refuse(q.ID, "an assertion about a condition must answer holds: true or false")
			continue
		}
		asserted[o.Class] = v
		// The keys the condition reads, with the values for which the
		// assertion holds: the binary refuses any other value
		// (DECISIONS.md G15).
		if keys, ok := d.Answer["keys"].(map[string]any); ok {
			for k, vs := range keys {
				switch x := vs.(type) {
				case []any:
					for _, y := range x {
						assertedKeys[k] = append(assertedKeys[k], fmt.Sprint(y))
					}
				default:
					assertedKeys[k] = append(assertedKeys[k], fmt.Sprint(x))
				}
			}
		}
	}
	// Keys the decisions file constrains, and a single point.
	constrained := map[string][]string{}
	single := ""
	for _, d := range st.decisionsFile.Decisions {
		if d.Kind != decisions.KindConstrain {
			continue
		}
		if key, ok := strings.CutPrefix(d.ID, "key:"); ok {
			var allowed []string
			if vs, ok := d.Answer["allowed"].([]any); ok {
				for _, v := range vs {
					allowed = append(allowed, fmt.Sprint(v))
				}
			}
			d := d
			st.Resolver.Honoured = append(st.Resolver.Honoured, &d)
			constrained[key] = allowed
		}
		if d.ID == "region:single-point" {
			single, _ = d.Answer["config"].(string)
			d := d
			st.Resolver.Honoured = append(st.Resolver.Honoured, &d)
		}
	}
	for k, vs := range assertedKeys {
		if _, ok := constrained[k]; !ok {
			constrained[k] = vs
		}
	}
	st.finishPlan()
	if len(st.Plan.Questions) > 0 {
		return &Result{State: st}, &QuestionsError{Questions: st.Plan.Questions}
	}

	// Stage 3: the region. Conditions with a Go implementation are
	// answered at build time by what the witness observed for each
	// reference configuration; asserted ones by the assertion.
	envs := map[string]wiring.Env{}
	conds := map[string]map[string]wiring.CustomCondition{}
	for _, r := range a.refs {
		envs[r.rc.Name] = r.env
		conds[r.rc.Name] = wildcard(wplan.Universe, witnessAnswer(r.facts, asserted))
	}
	for _, r := range a.refs {
		if err := wplan.CheckConfig(r.env, conds[r.rc.Name]); err != nil {
			return nil, fmt.Errorf("stage 3: reference configuration %q is outside the supported region: %w", r.rc.Name, err)
		}
	}
	region, err := wplan.Region(envs, conds[a.refs[0].rc.Name], constrained)
	if err != nil {
		return nil, fmt.Errorf("stage 3: %w", err)
	}
	var singlePoint *gen.SinglePoint
	if single != "" {
		var ref *referenceEnv
		for _, r := range a.refs {
			if r.rc.Name == single {
				ref = r
			}
		}
		if ref == nil {
			return nil, fmt.Errorf("the decision region:single-point names %q, which is not a reference configuration", single)
		}
		ctx := &wiring.Context{Env: ref.env, WebApplication: wplan.Universe.WebApplication, Conditions: mergeConds(wiring.Builtin(), conds[single]), Gates: wplan.Gates}
		traces, err := ctx.Evaluate(wplan.Included)
		if err != nil {
			return nil, err
		}
		singlePoint = &gen.SinglePoint{Config: single, Value: map[string]string{}, Unset: map[string]bool{}, Keys: wplan.Keys}
		for _, t := range traces {
			if t.Registered {
				singlePoint.Registered = append(singlePoint.Registered, t.Candidate)
			}
		}
		for _, k := range wplan.Keys {
			if v, ok := ref.env.Get(k); ok {
				singlePoint.Value[k] = v
			} else {
				singlePoint.Unset[k] = true
			}
		}
	}

	if a.opt.WiringOnly {
		return &Result{State: st, Region: region, Wiring: wplan}, nil
	}

	// Stage 4: translate exactly the closure of the converted
	// operations and of their wiring.
	if err := a.frontend(); err != nil {
		return nil, err
	}
	mdl := a.model()
	var classes, methods, advised []string
	for c := range allClasses {
		if mc := mdl.Classes[c]; mc != nil && mc.Tree != nil {
			classes = append(classes, c)
		}
	}
	for k := range allMethods {
		methods = append(methods, k)
	}
	for k := range advisedByKey {
		advised = append(advised, k)
	}
	sort.Strings(classes)
	sort.Strings(methods)
	sort.Strings(advised)
	targs := &translate.Args{Model: mdl, Packs: st.Model, Module: m.GoModule, Package: gen.AppPackage, Classes: classes, Methods: methods, Advised: advised}
	tres, err := translate.Translate(targs)
	if err != nil {
		return nil, err
	}
	bad := map[string]bool{}
	for _, k := range tres.NotEmitted {
		bad[k] = true
	}
	for _, k := range tres.Tainted {
		bad[k] = true
	}
	firstDiag := map[string]string{}
	for _, d := range tres.Diagnostics {
		if d.Method != "" && firstDiag[d.Method] == "" {
			firstDiag[d.Method] = d.String()
		}
	}
	replan := false
	for _, name := range opNames {
		w := ops[name]
		count, first := 0, ""
		for _, k := range append(append([]string{}, w.res.Methods...), w.roots.Methods...) {
			if !bad[k] {
				continue
			}
			count++
			if first == "" {
				if fd := firstDiag[k]; fd != "" {
					first = fd
				} else {
					first = "reaches a stub: " + k
				}
			}
		}
		// A class with no source in the closure cannot be translated.
		for _, c := range append(append([]string{}, w.res.Classes...), w.roots.Classes...) {
			if mc := mdl.Classes[c]; mc == nil || mc.Tree == nil {
				count++
				if first == "" {
					first = "no source for " + strings.ReplaceAll(c, "/", ".")
				}
			}
		}
		if count > 0 {
			a.later[name] = &LaterBlocker{Stage: "translate", What: first, Count: count}
			replan = true
		}
	}
	if replan {
		return nil, errReplan
	}

	// Stage 5: generate.
	emit, err := st.emitArgs(&emitInputs{refs: a.refs, wplan: wplan, tres: tres, region: region, single: singlePoint, asserted: asserted, constrained: constrained, advised: advisedByKey, ops: opNames, bootLine: bootLine, securityVersion: securityVersion, hasSecurity: hasSecurity, opt: a.opt, inactive: a.inactive, converted: converted, work: a.work})
	if err != nil {
		var replanErr *opReplan
		if errors.As(err, &replanErr) {
			a.later[replanErr.op] = replanErr.blocker
			if replanErr.all {
				for _, op := range opNames {
					a.later[op] = replanErr.blocker
				}
			}
			return nil, errReplan
		}
		return nil, err
	}
	output := gen.NewOutput()
	if err := gen.Emit(emit, output); err != nil {
		return nil, err
	}
	if err := output.AddRuntime(m.GoModule, runtimePacks(emit)); err != nil {
		return nil, err
	}
	result := &Result{State: st, Region: region, Output: output, Digest: output.Digest(), Dir: a.out}
	if err := output.Write(a.out); err != nil {
		return nil, err
	}

	// Stage 6: check.
	if !a.opt.NoCheck {
		bin := filepath.Join(a.out, "bin", m.Name)
		cmd := exec.Command("go", "build", "-o", bin, ".")
		cmd.Dir = a.out
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
		if data, err := cmd.CombinedOutput(); err != nil {
			return result, fmt.Errorf("stage 6: the output does not compile; each error is a defect in a generator or a pack model entry (never fix the output):\n%s", data)
		}
		result.Binary = bin
	}
	return result, nil
}

type opReplan struct {
	op      string
	blocker *LaterBlocker
	// all sends every converted operation back, not only op.
	all bool
}

func (e *opReplan) Error() string { return e.op + ": " + e.blocker.What }

// beanReplacements asks a question for every replacement decision about
// a framework bean (id bean:<candidate source>, answer go, go_type and
// fallible: the Go that builds it instead of a pack) and returns those
// honoured: with accepted evidence, or with -provisional.
func (st *State) beanReplacements(u *spring.Universe, provisional bool) map[string]*packs.ModelBean {
	out := map[string]*packs.ModelBean{}
	for _, d := range st.decisionsFile.Decisions {
		src, ok := strings.CutPrefix(d.ID, "bean:")
		if !ok {
			continue
		}
		var cand *wiring.Candidate
		for _, c := range u.Candidates {
			if c.Source == src {
				cand = c
			}
		}
		fp := "absent"
		if cand != nil {
			h := sha256.New()
			fmt.Fprintf(h, "%s %s %v %+v\n", cand.Source, cand.Type, cand.Types, cand.Guards)
			fp = hex.EncodeToString(h.Sum(nil))
		}
		q := decisions.Question{ID: d.ID, Site: "framework bean " + strings.ReplaceAll(src, "/", "."), Observed: "a replacement decision supplies its Go implementation", Permitted: []string{decisions.KindReplacement}, Fingerprint: fp}
		got := st.Resolver.Ask(q)
		if got == nil && provisional && d.Kind == decisions.KindReplacement && d.Fingerprint == fp {
			st.Resolver.Open = st.Resolver.Open[:len(st.Resolver.Open)-1]
			dd := d
			st.Resolver.Honoured = append(st.Resolver.Honoured, &dd)
			got = &dd
		}
		if got == nil {
			continue
		}
		goExpr, _ := got.Answer["go"].(string)
		goType, _ := got.Answer["go_type"].(string)
		fallible, _ := got.Answer["fallible"].(bool)
		if goExpr == "" || goType == "" {
			st.Resolver.Refuse(d.ID, "a bean replacement must answer go and go_type")
			continue
		}
		out[src] = &packs.ModelBean{Type: cand.Type, GoType: goType, Go: goExpr, Fallible: fallible}
	}
	return out
}

// assertedFrom reads the condition assertions in the decisions file
// whose fingerprint still matches, honoured or not: the per-operation
// region check uses them as answers. The build honours them only after
// the evidence check in convert.
func assertedFrom(st *State) map[string]bool {
	out := map[string]bool{}
	for _, d := range st.decisionsFile.Decisions {
		if d.Kind != decisions.KindAssertion || !strings.HasPrefix(d.ID, "condition:") {
			continue
		}
		if v, ok := d.Answer["holds"].(bool); ok {
			out[strings.ReplaceAll(strings.TrimPrefix(d.ID, "condition:"), ".", "/")] = v
		}
	}
	return out
}

func mergeConds(a, b map[string]wiring.CustomCondition) map[string]wiring.CustomCondition {
	out := map[string]wiring.CustomCondition{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func jarVersion(jars []string, prefix string) string {
	re := regexp.MustCompile("^" + regexp.QuoteMeta(prefix) + `(\d+\.\d+\.\d+[^/]*)\.jar$`)
	for _, j := range jars {
		if m := re.FindStringSubmatch(j); m != nil {
			return m[1]
		}
	}
	return ""
}

// wiringRoots are the methods the wiring calls on application classes.
func wiringRoots(p *gen.WiringPlan) []closure.Root {
	var roots []closure.Root
	seen := map[string]bool{}
	add := func(class string, m *classfile.Member) {
		k := class + "." + m.Name + m.Descriptor
		if !seen[k] {
			seen[k] = true
			roots = append(roots, closure.Root{Class: class, Method: m.Name + m.Descriptor})
		}
	}
	for _, c := range p.Included {
		impl := p.Impl[c]
		if impl == nil || impl.Kind == gen.ImplPack || impl.Method == nil {
			continue
		}
		add(impl.Class, impl.Method)
		for _, mi := range impl.Methods {
			add(mi.Class, mi.Method)
		}
		for _, pc := range impl.PostConstruct {
			cls, nd, _ := strings.Cut(pc, ".")
			name, desc, _ := strings.Cut(nd, "(")
			k := cls + "." + nd
			if !seen[k] {
				seen[k] = true
				roots = append(roots, closure.Root{Class: cls, Method: name + "(" + desc})
			}
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].Class+roots[i].Method < roots[j].Class+roots[j].Method })
	return roots
}

// classFingerprint identifies one class's code for a decision about it.
func classFingerprint(st *State, class string) string {
	e, ok := st.App.Classes[class]
	if !ok {
		return "absent"
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s %s %v\n", e.Class.Name, e.Class.Super, e.Class.Interfaces)
	for _, m := range e.Class.Methods {
		fmt.Fprintf(h, "%s%s\n", m.Name, m.Descriptor)
		if m.Code != nil {
			h.Write(m.Code.Digest[:])
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// loadReferences builds each reference configuration's environment
// with rt/config, from the jar's packaged resources and the
// configuration's arguments, environment and directory, and reads the
// witness facts recorded under it.
func loadReferences(st *State, work string) ([]*referenceEnv, error) {
	m := st.Manifest
	jarSum, err := witness.JarSHA256(m.Path(m.Jar))
	if err != nil {
		return nil, err
	}
	resources := fstest.MapFS{}
	for p, data := range st.App.Resources {
		if strings.HasPrefix(p, "BOOT-INF/") || p == "META-INF/MANIFEST.MF" {
			continue
		}
		resources[p] = &fstest.MapFile{Data: data}
	}
	empty := filepath.Join(work, "no-working-directory")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		return nil, err
	}
	var out []*referenceEnv
	for _, rc := range m.ReferenceConfigs {
		dir := empty
		if rc.Dir != "" {
			dir = m.Path(rc.Dir)
		}
		var environ []string
		for _, k := range sortedKeys(rc.Env) {
			environ = append(environ, k+"="+os.ExpandEnv(rc.Env[k]))
		}
		var args []string
		for _, a := range rc.Args {
			args = append(args, os.ExpandEnv(a))
		}
		env, err := config.Load(&config.Args{Dir: dir, Classpath: fs.FS(resources), Environ: environ, Args: args})
		if err != nil {
			return nil, fmt.Errorf("stage 2: reference configuration %q: %w", rc.Name, err)
		}
		if m.Facts == "" {
			return nil, fmt.Errorf("stage 2: the manifest names no facts directory; run jago witness for each reference configuration")
		}
		path := filepath.Join(m.Path(m.Facts), rc.Name+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("stage 2: witness facts for reference configuration %q: %w (run jago witness -config %s)", rc.Name, err, rc.Name)
		}
		f := &witness.Facts{}
		if err := json.Unmarshal(data, f); err != nil {
			return nil, fmt.Errorf("stage 2: %s: %w", path, err)
		}
		if f.JarSHA256 != jarSum {
			return nil, fmt.Errorf("stage 2: %s was made from another jar (sha256 %s; this build's jar is %s): run jago witness again", path, f.JarSHA256, jarSum)
		}
		if f.Config != rc.Name {
			return nil, fmt.Errorf("stage 2: %s records configuration %q, not %q", path, f.Config, rc.Name)
		}
		out = append(out, &referenceEnv{rc: rc, env: env, facts: f})
	}
	return out, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// witnessOutcome is what Spring's condition report says about a
// condition class at its sources, per source.
func witnessOutcome(f *witness.Facts, class string, sources []string) map[string]any {
	out := map[string]any{}
	cls := strings.ReplaceAll(class, "/", ".")
	for _, src := range sources {
		key := strings.ReplaceAll(strings.ReplaceAll(src, "/", "."), "#", ".")
		res, ok := f.Conditions[key]
		if !ok {
			res, ok = f.Conditions[strings.ReplaceAll(src, "/", ".")]
		}
		if !ok {
			// Spring's report records only Boot's conditions; whether the
			// bean was registered says whether every condition on its
			// source held.
			if reg, known := sourceRegistered(f, src); known {
				out[key] = map[string]any{"in_condition_report": false, "bean_registered": reg}
			} else {
				out[key] = "not evaluated by Spring under this configuration"
			}
			continue
		}
		for _, o := range res.Outcomes {
			if o.Condition == cls {
				out[key] = map[string]any{"match": o.Match, "message": o.Message}
			}
		}
		if out[key] == nil {
			out[key] = "not in Spring's report for this source"
		}
	}
	return out
}

// witnessAnswer answers a custom condition from Spring's own condition
// report for the configuration, or from an assertion.
func witnessAnswer(f *witness.Facts, asserted map[string]bool) wiring.CustomCondition {
	return func(ctx *wiring.Context, g *wiring.Guard) (bool, error) {
		if v, ok := asserted[g.Class]; ok {
			return v, nil
		}
		cls := strings.ReplaceAll(g.Class, "/", ".")
		for _, key := range []string{strings.ReplaceAll(strings.ReplaceAll(g.Source, "/", "."), "#", "."), strings.ReplaceAll(g.Source, "/", ".")} {
			if res, ok := f.Conditions[key]; ok {
				for _, o := range res.Outcomes {
					if o.Condition == cls {
						return o.Match, nil
					}
				}
			}
		}
		// Not in the report (Spring records Boot's conditions only):
		// whether the source's bean was registered.
		if reg, known := sourceRegistered(f, g.Source); known {
			return reg, nil
		}
		// Spring did not evaluate it: an earlier condition on the same
		// source failed, or the source was never reached.
		return false, nil
	}
}

// sourceRegistered reports whether the witness saw a bean defined by a
// source (a class, or class#method). known is false for a source that
// defines no bean itself (a condition on a configuration class that
// declares only other beans cannot be read this way).
func sourceRegistered(f *witness.Facts, source string) (registered, known bool) {
	class, method, isMethod := strings.Cut(source, "#")
	dotted := strings.ReplaceAll(class, "/", ".")
	for _, b := range f.Beans {
		if isMethod {
			if b.FactoryMethod == method && (b.FactoryBean != "" || b.DefinitionClass == dotted) {
				fb, ok := f.Beans[b.FactoryBean]
				if b.FactoryBean == "" || (ok && (fb.Type == dotted || strings.HasPrefix(fb.DefinitionClass, dotted))) {
					return true, true
				}
			}
			continue
		}
		if b.Type == dotted || b.DefinitionClass == dotted || strings.HasPrefix(b.DefinitionClass, dotted+"$$") {
			return true, true
		}
	}
	if isMethod {
		return false, true
	}
	return false, false
}

// inactiveSources evaluates the whole candidate universe under every
// reference configuration and returns the application bean sources
// none registers, and what each configuration registers.
func inactiveSources(st *State, u *spring.Universe, refs []*referenceEnv) (map[string]bool, map[string]map[string]bool, error) {
	registered := map[string]map[string]bool{}
	active := map[string]bool{}
	for _, r := range refs {
		ctx := &wiring.Context{Env: r.env, WebApplication: u.WebApplication, Conditions: wildcard(u, witnessAnswer(r.facts, nil)), Gates: u.Gates}
		traces, err := ctx.Evaluate(u.Candidates)
		if err != nil {
			return nil, nil, fmt.Errorf("stage 2: reference configuration %q: %w", r.rc.Name, err)
		}
		reg := map[string]bool{}
		for _, t := range traces {
			if t.Registered {
				reg[t.Candidate.Name] = true
				active[t.Candidate.Source] = true
			}
		}
		registered[r.rc.Name] = reg
	}
	inactive := map[string]bool{}
	for _, c := range u.Candidates {
		class, _, _ := strings.Cut(c.Source, "#")
		e, ok := st.App.Classes[class]
		if !ok || e.Origin != "app" {
			continue
		}
		if !active[c.Source] {
			inactive[c.Source] = true
		}
	}
	return inactive, registered, nil
}

// wildcard gives every custom condition class the universe names the
// one answer, keeping the built-in implementations.
func wildcard(u *spring.Universe, answer wiring.CustomCondition) map[string]wiring.CustomCondition {
	out := wiring.Builtin()
	visit := func(gs []wiring.Guard) {
		for _, g := range gs {
			if g.Kind == wiring.Custom && out[g.Class] == nil {
				out[g.Class] = answer
			}
		}
	}
	for _, c := range u.Candidates {
		visit(c.Guards)
	}
	for _, g := range u.Gates {
		visit(g.Guards)
	}
	return out
}

// frontEnd runs javac's export over the source roots and joins the
// trees with the class files.
func frontEnd(st *State, work string) (*model.Model, error) {
	m := st.Manifest
	if len(m.SourceRoots) == 0 {
		return nil, fmt.Errorf("stage 4: the manifest names no source roots: nothing can take the faithful source lane")
	}
	var cp []string
	if m.ClasspathFile != "" {
		data, err := os.ReadFile(m.Path(m.ClasspathFile))
		if err != nil {
			return nil, err
		}
		for _, e := range strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == os.PathListSeparator }) {
			if e = strings.TrimSpace(e); e != "" {
				cp = append(cp, e)
			}
		}
	}
	var roots []string
	for _, r := range m.SourceRoots {
		roots = append(roots, m.Path(r))
	}
	trees := filepath.Join(work, "trees")
	os.RemoveAll(trees)
	sum, err := frontend.Export(&frontend.Args{SourceRoots: roots, Classpath: cp, OutDir: trees, WorkDir: filepath.Join(work, "javac"), Release: m.Release, JavacArgs: m.JavacArgs})
	if err != nil {
		return nil, fmt.Errorf("stage 4: the source front end: %w", err)
	}
	if len(sum.Unresolved) > 0 {
		return nil, fmt.Errorf("stage 4: javac left %d expressions or calls unresolved", len(sum.Unresolved))
	}
	units, err := frontend.Load(trees)
	if err != nil {
		return nil, err
	}
	return model.Build(st.App, units), nil
}

// runtimePacks lists the runtime packages the output imports.
func runtimePacks(e *gen.EmitArgs) []string {
	set := map[string]bool{"java": true, "config": true, "log": true, "web": true, "web/webjava": true, "json": true, "json/witness": true, "wiring": true}
	for _, path := range e.Model.Imports {
		p := strings.TrimPrefix(path, "rt/")
		set[p] = true
	}
	var out []string
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// mvcKey is the class and method name of Method.toGenericString().
func mvcKey(generic string) string {
	head, _, _ := strings.Cut(generic, "(")
	return head[strings.LastIndexByte(head, ' ')+1:]
}

// mvcParams are the raw parameter types of Method.toGenericString().
func mvcParams(generic string) []string {
	_, rest, _ := strings.Cut(generic, "(")
	inner := rest[:strings.LastIndexByte(rest, ')')]
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	if s := strings.TrimSpace(inner[start:]); s != "" {
		out = append(out, s)
	}
	for i, p := range out {
		if j := strings.IndexByte(p, '<'); j >= 0 {
			p = p[:j] + p[strings.LastIndexByte(p, '>')+1:]
		}
		out[i] = strings.TrimSuffix(p, "...") // varargs prints as T...
		if strings.HasSuffix(p, "...") {
			out[i] += "[]"
		}
	}
	return out
}

func toDesc(t string) string {
	dims := ""
	for strings.HasSuffix(t, "[]") {
		dims += "["
		t = t[:len(t)-2]
	}
	prim := map[string]string{"boolean": "Z", "byte": "B", "char": "C", "short": "S", "int": "I", "long": "J", "float": "F", "double": "D"}
	if p, ok := prim[t]; ok {
		return dims + p
	}
	return dims + "L" + strings.ReplaceAll(t, ".", "/") + ";"
}

// loadDump decodes a dump from the facts with rt/web's format check.
func loadMVC(raw json.RawMessage) (*web.MVCDump, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	d := &web.MVCDump{}
	if err := json.Unmarshal(raw, d); err != nil {
		return nil, err
	}
	if d.Format != 1 {
		return nil, fmt.Errorf("MVC dump format %d is not supported", d.Format)
	}
	return d, nil
}

// loadJSONDump reads a JSON dump through rt/json's loader, which maps
// Jackson 3's class names to Jackson 2's.
func loadJSONDump(raw json.RawMessage, work string) (*jsonwitness.Dump, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	path := filepath.Join(work, "json-dump.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return nil, err
	}
	return jsonwitness.Load(path)
}

var _ = bytes.Equal
var _ = security.UseVersion

// WitnessConditions answers every custom condition the universe names
// from a witness boot (Spring's condition report, else whether the
// source's bean was registered), honouring the decisions file's
// condition assertions: what jago wiringcheck evaluates the wiring
// with when it has no binary.
func WitnessConditions(u *spring.Universe, f *witness.Facts, st *State) map[string]wiring.CustomCondition {
	return wildcard(u, witnessAnswer(f, assertedFrom(st)))
}
