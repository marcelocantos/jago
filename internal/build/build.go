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
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/cut"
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
	// Wiring is the guarded wiring of the converted operations.
	Wiring *gen.WiringPlan
	// Asserted are the condition assertions the build honoured, and
	// Constrained every key the binary checks at startup with its
	// allowed values.
	Asserted    map[string]bool
	Constrained map[string][]string
	// Identity is the build identity.
	Identity string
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
	out := opt.Output
	if out == "" {
		out = m.Path(m.Output)
	}
	work := opt.Work
	if work == "" {
		work = out + ".work"
	}
	st, err := newStateWriting(m, version, []string{out, work})
	if err != nil {
		return nil, err
	}
	st.provisional = opt.Provisional
	if err := os.MkdirAll(work, 0o755); err != nil {
		return nil, err
	}

	if st.Analysis.JPA != nil {
		return st.buildReads(opt, out)
	}
	// Stage 2: the region. Every reference configuration's environment,
	// the candidate universe evaluated under each, and the bean sources
	// none of them registers.
	refs, err := loadReferences(st, work)
	if err != nil {
		return nil, err
	}
	st.contextPaths = contextPaths(refs)
	if st.replay, err = measurementReplay(m, refs); err != nil {
		return nil, err
	}
	st.jpaProvider = jpaProvider(refs)
	universe := st.Analysis.Ix.Candidates()
	inactive, registered, participants, err := inactiveSources(st, universe, refs)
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
		res, err := st.convert(&convertArgs{refs: refs, universe: universe, inactive: inactive, registered: registered, participants: participants, later: later, frontend: frontendOnce, model: func() *model.Model { return mdl }, opt: opt, out: out, work: work})
		if errors.Is(err, errReplan) {
			continue
		}
		return res, err
	}
}

var errReplan = errors.New("replan")

// opWork is one converted operation's closure, wiring and advice.
type opWork struct {
	res    *closure.Result
	wiring *gen.WiringPlan
	// reach is the wiring the operation itself needs, without the
	// inactive beans every wiring carries for the startup refusal: what
	// a condition is attributed to (second review, finding 7).
	reach   *gen.WiringPlan
	roots   *closure.Result
	advised []gen.AdvisedMethod
}

type convertArgs struct {
	refs         []*referenceEnv
	participants []*activeParticipant
	universe     *spring.Universe
	inactive     map[string]bool
	registered   map[string]map[string]bool
	later        map[string]*LaterBlocker
	frontend     func() error
	model        func() *model.Model
	opt          *Options
	out, work    string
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
	hasTelemetry, err := telemetryOf(st.App)
	if err != nil {
		return nil, fmt.Errorf("stage 5: %w", err)
	}
	securityVersion := jarVersion(st.App.Jars, "spring-security-core-")
	bootVersion := jarVersion(st.App.Jars, "spring-boot-")
	bootLine := ""
	if parts := strings.SplitN(bootVersion, ".", 3); len(parts) >= 2 {
		bootLine = parts[0] + "." + parts[1]
	}

	replacements := st.beanReplacements(a.universe, a.refs)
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
		w.reach = gen.PlanWiring(&gen.PlanArgs{Ix: ix, Universe: a.universe, Model: st.Model, Classes: classes, Methods: methods, NeedTypes: needTypes, NeedNames: needNames, Replacements: replacements})
		if len(w.wiring.Unsupported) > 0 {
			a.later[name] = &LaterBlocker{Stage: "wiring", What: w.wiring.Unsupported[0].Error(), Count: len(w.wiring.Unsupported)}
			return nil, errReplan
		}
		// The operation's wiring must hold under every reference
		// configuration: a bean it needs that Go does not implement
		// keeps it on Java.
		for _, r := range a.refs {
			// Under a reference configuration Spring's own outcome for
			// each condition is known; no assertion is consulted here.
			if err := w.wiring.CheckConfig(r.env, wildcard(w.wiring.Universe, witnessAnswer(r.facts, nil))); err != nil {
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
	// With no operation converted the binary only proxies: no bean of
	// the application's is built, so there is nothing for an inactive
	// bean to make wrong, and no wiring.
	inactive := a.inactive
	if len(opNames) == 0 {
		inactive = nil
	}
	wplan := gen.PlanWiring(&gen.PlanArgs{Ix: ix, Universe: a.universe, Model: st.Model, Classes: allClasses, Methods: allMethods, NeedTypes: needTypes, NeedNames: needNames, Inactive: inactive, Replacements: replacements})

	// Stage 2's questions: definition-phase participants the packs do
	// not model, condition classes with no implementation that guard
	// the wiring, then the constrain decisions, which are tied to the
	// code that reads their keys.
	presence, sendBack := st.participantQuestions(a, ops, opNames)
	if sendBack {
		return nil, errReplan
	}
	if len(presence) > 0 {
		wplan.AddPresence(presence)
	}
	asserted, assertedKeys, sendBack := st.conditionQuestions(a, ops, opNames, wplan)
	if sendBack {
		return nil, errReplan
	}
	// With no operation converted nothing in the binary reads a key and
	// the binary only proxies: a constrain decision is not asked (its
	// fingerprint would be of an empty wiring) and keeps its place.
	constrained, single := map[string][]string{}, ""
	if len(opNames) > 0 {
		constrained, single = st.constrainQuestions(wplan, ops, opNames, assertedKeys)
	} else {
		for _, d := range st.decisionsFile.Decisions {
			if strings.HasPrefix(d.ID, "key:") || d.ID == "region:single-point" {
				st.Resolver.Used(d.ID)
			}
		}
	}
	for k, vs := range assertedKeys {
		if prev, ok := constrained[k]; ok {
			// Both a constrain decision and an assertion limit the key:
			// the binary allows what both allow.
			constrained[k] = intersect(prev, vs)
		} else {
			constrained[k] = vs
		}
	}
	// With a JPA provider registered, spring.jpa.open-in-view keeps the
	// reference configurations' values: changing it registers an
	// EntityManager bound to each request that a JDBC-only transaction
	// would join (DECISIONS.md G4).
	if st.jpaProvider != "" {
		if _, ok := constrained[jpaOpenInView]; !ok {
			var vs []string
			for _, r := range a.refs {
				v, ok := r.env.Get(jpaOpenInView)
				if !ok {
					v = "(unset)"
				}
				vs = union(vs, []string{v})
			}
			constrained[jpaOpenInView] = vs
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
	// The region is classified as the binary evaluates: a condition no
	// reference configuration reaches has no answer there.
	regionConds := map[string]wiring.CustomCondition{}
	for k, v := range conds[a.refs[0].rc.Name] {
		regionConds[k] = v
	}
	for class := range st.unreached {
		regionConds[class] = opaqueRefusal
	}
	region, err := wplan.Region(envs, regionConds, constrained)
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
		return &Result{State: st, Region: region, Wiring: wplan, Asserted: asserted, Constrained: constrained, Identity: st.identity}, nil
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
	emit, err := st.emitArgs(&emitInputs{refs: a.refs, wplan: wplan, tres: tres, region: region, single: singlePoint, asserted: asserted, constrained: constrained, advised: advisedByKey, ops: opNames, bootLine: bootLine, securityVersion: securityVersion, hasSecurity: hasSecurity, hasTelemetry: hasTelemetry, opt: a.opt, inactive: inactive, converted: converted, work: a.work})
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
	result := &Result{State: st, Region: region, Output: output, Digest: output.Digest(), Dir: a.out, Wiring: wplan, Asserted: asserted, Constrained: constrained, Identity: st.identity}
	return checkOutput(result, a.opt)
}

func checkOutput(result *Result, opt *Options) (*Result, error) {
	if err := result.Output.Write(result.Dir); err != nil {
		return nil, err
	}

	// Stage 6: check.
	if !opt.NoCheck {
		bin, err := filepath.Abs(filepath.Join(result.Dir, "bin", result.State.Manifest.Name))
		if err != nil {
			return nil, err
		}
		cmd := child.Command("go", "build", "-trimpath", "-buildvcs=false", "-tags", cut.ProbeTags, "-o", bin, ".")
		cmd.Dir = result.Dir
		cmd.Env = reproducibleEnv()
		if data, err := cmd.CombinedOutput(); err != nil {
			return result, fmt.Errorf("stage 6: the output does not compile; each error is a defect in a generator or a pack model entry (never fix the output):\n%s", data)
		}
		result.Binary = bin
	}
	return result, nil
}

const jpaOpenInView = "spring.jpa.open-in-view"

// jpaProvider names the JPA provider bean (an EntityManagerFactory) a
// reference configuration registers, or "".
func jpaProvider(refs []*referenceEnv) string {
	for _, r := range refs {
		for _, name := range sortedKeys(r.facts.Beans) {
			b := r.facts.Beans[name]
			if b.FactoryMethod == "entityManagerFactory" || strings.Contains(b.Type, "EntityManagerFactory") || strings.Contains(b.DefinitionClass, "EntityManagerFactory") {
				return name
			}
		}
	}
	return ""
}

// jpaRefusals says what the binary refuses when a JPA provider bean is
// registered (DECISIONS.md G4); the operation questions repeat it.
func jpaRefusals(provider string) string {
	return fmt.Sprintf("the reference configurations register the JPA provider bean %s. Go converts only operations whose transactions touch JDBC alone, and the binary refuses at startup, naming the key: spring.jpa.hibernate.ddl-auto other than none or validate, spring.jpa.generate-ddl=true (the provider must not manage the schema), any value of spring.jpa.open-in-view other than the reference configurations' (it binds an EntityManager to each request), and whatever rt/tx refuses by name that a JDBC-only transaction could observe from JPA", provider)
}

// reproducibleEnv is the environment stage 6 compiles in: the binary is
// a function of the output's sources and the Go toolchain alone
// (docs/design/generator.md, "The whole output is reproducible"). No
// cgo, no VCS stamping, paths trimmed, the local toolchain, and the
// variables that select code generation fixed; the caches and the
// module proxy stay the user's, as they change no output byte.
func reproducibleEnv() []string {
	keep := map[string]bool{"PATH": true, "HOME": true, "GOCACHE": true, "GOMODCACHE": true, "GOPATH": true, "GOPROXY": true, "GONOSUMDB": true, "GONOPROXY": true, "GOPRIVATE": true, "GOSUMDB": true, "TMPDIR": true, "GOROOT": true}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if keep[k] {
			env = append(env, kv)
		}
	}
	return append(env, "GOWORK=off", "GOFLAGS=-mod=mod", "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOEXPERIMENT=", "GOAMD64=v1", "GOARM64=v8.0", "GODEBUG=")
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
// honoured. A replacement is risky: it needs a passed oracle report of
// this build with a case for every converted operation (a framework
// bean may serve any of them), or -provisional. The question's
// observation is what the replacement must reproduce: the candidate's
// declaration and, under each reference configuration, the bean the
// witness saw it register, with its concrete class and factory (second
// review, finding 9).
func (st *State) beanReplacements(u *spring.Universe, refs []*referenceEnv) map[string]*packs.ModelBean {
	out := map[string]*packs.ModelBean{}
	var converted []string
	for _, op := range st.Plan.Operations {
		if op.Lane == "go" {
			converted = append(converted, op.Name)
		}
	}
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
		obs := map[string]any{"answer": "replacement: go (a Go expression that builds the bean), go_type, fallible; it must build what the witness saw under every reference configuration"}
		if cand == nil {
			obs["candidate"] = "no bean candidate in the universe has this source"
		} else {
			obs["candidate"] = map[string]any{"name": cand.Name, "declared_type": strings.ReplaceAll(cand.Type, "/", "."), "guards": len(cand.Guards)}
			seen := map[string]any{}
			for _, r := range refs {
				b, ok := r.facts.Beans[cand.Name]
				if !ok || !springRegistered(r.facts, cand) {
					seen[r.rc.Name] = "not registered by this source"
					continue
				}
				w := map[string]any{"concrete_type": b.Type, "definition_class": b.DefinitionClass}
				if b.FactoryMethod != "" {
					w["factory_bean"], w["factory_method"] = b.FactoryBean, b.FactoryMethod
				}
				seen[r.rc.Name] = w
			}
			obs["witness"] = seen
		}
		q := decisions.Question{ID: d.ID, Site: "framework bean " + strings.ReplaceAll(src, "/", "."), Observed: obs, Permitted: []string{decisions.KindReplacement}, Fingerprint: fp, Affects: converted}
		got := st.Resolver.Ask(q)
		if got == nil {
			continue
		}
		goExpr, _ := got.Answer["go"].(string)
		goType, _ := got.Answer["go_type"].(string)
		fallible, _ := got.Answer["fallible"].(bool)
		if goExpr == "" || goType == "" || cand == nil {
			st.Resolver.Refuse(q, "a bean replacement must answer go and go_type, for a bean the universe has")
			continue
		}
		out[src] = &packs.ModelBean{Type: cand.Type, GoType: goType, Go: goExpr, Fallible: fallible}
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

// measurementReplay is what a measurement behind a participant
// assertion must be a replay of: the manifest's suite, whose reference
// recording names every case, against this build's jar (the digest every
// reference configuration's facts were checked against). Nil when the
// manifest names no suite.
func measurementReplay(m *Manifest, refs []*referenceEnv) (*decisions.Replay, error) {
	if m.Suite == "" || len(refs) == 0 {
		return nil, nil
	}
	path := filepath.Join(m.Path(m.Suite), "reference", "manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the suite's reference recording: %w", err)
	}
	var rec struct {
		Suite string   `json:"suite"`
		Cases []string `json:"cases"`
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &decisions.Replay{JarSHA256: refs[0].facts.JarSHA256, Suite: rec.Suite, Cases: rec.Cases}, nil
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
	for i, rc := range m.ReferenceConfigs {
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
		var read []string
		env, err := config.Load(&config.Args{Dir: dir, Classpath: fs.FS(resources), Environ: environ, Args: args, ReadFile: func(p string) { read = append(read, p) }})
		if err != nil {
			return nil, fmt.Errorf("stage 2: reference configuration %q: %w", rc.Name, err)
		}
		for _, p := range read {
			real, err := realPath(p)
			if err != nil {
				return nil, fmt.Errorf("stage 2: reference configuration %q: %w", rc.Name, err)
			}
			if rc.Dir == "" || !within(dir, p) || !st.inputs.refs[i].files[real] {
				return nil, fmt.Errorf("stage 2: reference configuration %q reads %s, which the build identity does not cover: it covers the files under the configuration's dir, outside the output and work directories", rc.Name, p)
			}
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
		// The facts must have been recorded under this configuration's
		// arguments (the witness may choose its own port).
		if f.Args != nil && !sameArgs(f.Args, args) {
			return nil, fmt.Errorf("stage 2: %s was recorded with arguments %q, and reference configuration %q has %q: run jago witness again", path, f.Args, rc.Name, args)
		}
		out = append(out, &referenceEnv{rc: rc, env: env, facts: f})
	}
	// The jar, the facts and the working directories are read by now.
	if err := st.inputs.verify(); err != nil {
		return nil, err
	}
	return out, nil
}

// sameArgs compares two argument lists as multisets, ignoring the
// server port.
func sameArgs(a, b []string) bool {
	keep := func(xs []string) []string {
		var out []string
		for _, x := range xs {
			if !strings.HasPrefix(x, "--server.port=") {
				out = append(out, x)
			}
		}
		sort.Strings(out)
		return out
	}
	return strings.Join(keep(a), "\x00") == strings.Join(keep(b), "\x00")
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
func inactiveSources(st *State, u *spring.Universe, refs []*referenceEnv) (map[string]bool, map[string]map[string]bool, []*activeParticipant, error) {
	registered := map[string]map[string]bool{}
	active := map[string]bool{}
	byKey := map[string]*activeParticipant{}
	var parts []*activeParticipant
	for _, r := range refs {
		// Probe answers guards over beans from the witness when an
		// unmodelled participant may have registered the bean they look
		// for (DECISIONS.md G25).
		traces, ps, undecided, err := Probe(st.Analysis.Ix, u, r.env, r.facts)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("stage 2: reference configuration %q: %w", r.rc.Name, err)
		}
		reg := map[string]bool{}
		for _, t := range traces {
			if t.Registered {
				reg[t.Candidate.Name] = true
				active[t.Candidate.Source] = true
			}
		}
		registered[r.rc.Name] = reg
		for name, why := range undecided {
			st.witnessGuards[r.rc.Name+": "+name] = why
		}
		for _, p := range ps {
			k := p.Class + " " + p.Bean + " " + p.Source
			ap := byKey[k]
			if ap == nil {
				ap = &activeParticipant{Participant: p}
				byKey[k] = ap
				parts = append(parts, ap)
			}
			ap.activeIn = append(ap.activeIn, r.rc.Name)
		}
	}
	for _, p := range bootstrapParticipants(st, u, refs) {
		ap := &activeParticipant{Participant: p}
		for _, r := range refs {
			ap.activeIn = append(ap.activeIn, r.rc.Name)
		}
		parts = append(parts, ap)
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
	return inactive, registered, parts, nil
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
// trees with the class files. javac is handed the lists the identity was
// computed from, and the inputs are checked again once it has read them.
func frontEnd(st *State, work string) (*model.Model, error) {
	m := st.Manifest
	if len(m.SourceRoots) == 0 {
		return nil, fmt.Errorf("stage 4: the manifest names no source roots: nothing can take the faithful source lane")
	}
	var roots []string
	for _, r := range m.SourceRoots {
		roots = append(roots, m.Path(r))
	}
	trees := filepath.Join(work, "trees")
	os.RemoveAll(trees)
	sum, err := frontend.Export(&frontend.Args{SourceRoots: roots, Sources: st.inputs.javaSources(), Classpath: st.inputs.declared, Searched: st.inputs.searched(), OutDir: trees, WorkDir: filepath.Join(work, "javac"), Release: m.Release, JavacArgs: m.JavacArgs})
	// A change under javac explains its failure better than javac does.
	if changed := st.inputs.verify(); changed != nil {
		return nil, fmt.Errorf("stage 4: %w", changed)
	}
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

// within reports whether path is dir or under it.
func within(dir, path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	d, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(d, abs)
	return err == nil && filepath.IsLocal(rel)
}

// runtimePacks lists the runtime packages the output imports.
func runtimePacks(e *gen.EmitArgs) []string {
	set := map[string]bool{"java": true, "config": true, "log": true, "web": true, "web/webjava": true, "json": true, "json/witness": true, "wiring": true}
	if len(e.KafkaListeners) > 0 {
		set["kafka"], set["kafka/slice"] = true, true
	}
	for _, path := range e.Model.Imports {
		p := strings.TrimPrefix(path, "rt/")
		set[p] = true
	}
	if len(e.TemporalActivities) > 0 || len(e.TemporalWorkflows) > 0 || len(e.TemporalActivityStubs) > 0 {
		set["temporal"] = true
	}
	if set["temporal"] {
		set["temporal/slice"] = true
	}
	if e.Telemetry {
		// Kept out of webjava so a service without the starter does
		// not carry the OpenTelemetry SDK.
		set["telemetry"], set["web/webotel"] = true, true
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

// telemetryOf says whether the class path has the OpenTelemetry starter's
// WebMvc6 provider and filter, so the generated service traces its
// requests (rt/telemetry). It refuses by name a starter the model was not
// held to, as jago try does (spring.TelemetryUnmodeled).
func telemetryOf(app *appjar.App) (bool, error) {
	provider := app.Classes[spring.TelemetryProviderClass]
	if provider == nil {
		return false, nil
	}
	if why := spring.TelemetryUnmodeled(app, spring.TelemetryProviderClass, provider.Origin); why != "" {
		return false, errors.New(why)
	}
	return true, nil
}
