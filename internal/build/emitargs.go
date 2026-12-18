// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/internal/witness"
	rtjson "github.com/marcelocantos/jago/rt/json"
	jsonwitness "github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

type emitInputs struct {
	refs            []*referenceEnv
	wplan           *gen.WiringPlan
	tres            *translate.Result
	region          []gen.KeyStatus
	single          *gen.SinglePoint
	asserted        map[string]bool
	constrained     map[string][]string
	advised         map[string]gen.AdvisedMethod
	ops             []string
	bootLine        string
	securityVersion string
	hasSecurity     bool
	hasTelemetry    bool
	opt             *Options
	inactive        map[string]bool
	converted       []*closure.Result
	work            string
}

const (
	annTransactional    = "org/springframework/transaction/annotation/Transactional"
	annJtaTransactional = "jakarta/transaction/Transactional"
	annPreAuthorize     = "org/springframework/security/access/prepost/PreAuthorize"
	annPostAuthorize    = "org/springframework/security/access/prepost/PostAuthorize"
	annSecured          = "org/springframework/security/access/annotation/Secured"
	annRolesAllowed     = "jakarta/annotation/security/RolesAllowed"
	annPermitAll        = "jakarta/annotation/security/PermitAll"
	annDenyAll          = "jakarta/annotation/security/DenyAll"
	annResponseStatus   = "org/springframework/web/bind/annotation/ResponseStatus"
	annEnableMethodSec  = "org/springframework/security/config/annotation/method/configuration/EnableMethodSecurity"
	annExceptionHandler = "org/springframework/web/bind/annotation/ExceptionHandler"
)

// advisedIn finds the methods of a closure that Spring proxies:
// @Transactional (Spring's or JTA's, as txAttributesOf places them) and,
// under @EnableMethodSecurity, the public methods' security annotations
// merged with the class's.
func advisedIn(ix *spring.Index, methods []string, methodSecurity bool) []gen.AdvisedMethod {
	var out []gen.AdvisedMethod
	for _, key := range methods {
		class, nd, _ := strings.Cut(key, ".")
		e, ok := ix.App.Classes[class]
		if !ok || e.Origin != "app" {
			continue
		}
		name, desc, _ := strings.Cut(nd, "(")
		desc = "(" + desc
		var m *classfile.Member
		for _, cm := range e.Class.Methods {
			if cm.Name == name && cm.Descriptor == desc {
				m = cm
			}
		}
		if m == nil || name == "<init>" || name == "<clinit>" || m.Access&classfile.AccStatic != 0 || m.Access&(classfile.AccSynthetic|classfile.AccBridge) != 0 {
			continue
		}
		method := strings.ReplaceAll(class, "/", ".") + "." + name
		adv := gen.AdvisedMethod{Key: key}
		// A CGLIB proxy intercepts every method it can override: public,
		// protected and package-private, not private (recorded:
		// rt/jdbc/testdata/t29record, "proxied"). Spring Boot builds the
		// attribute source with publicMethodsOnly=false.
		if m.Access&classfile.AccPrivate == 0 {
			adv.Tx = txAttributesOf(ix, class, m, method)
		}
		classAnns := ix.ClassAnnotations(class)
		anns := ix.MethodAnnotations(class, m)
		if m.Access&classfile.AccPublic == 0 {
			// Method security is modelled for public methods only.
			if adv.Tx != nil {
				out = append(out, adv)
			}
			continue
		}
		if methodSecurity {
			r := &gen.SecurityRule{Method: method, BeanClasses: map[string]string{}}
			found := false
			pick := func(ann string) *spring.Merged {
				if a := ix.Find(anns, ann); a != nil {
					return a
				}
				return ix.Find(classAnns, ann)
			}
			if a := pick(annPreAuthorize); a != nil {
				r.PreAuthorize, found = a.Attrs.String("value"), true
			}
			if a := pick(annPostAuthorize); a != nil {
				r.PostAuthorize, found = a.Attrs.String("value"), true
			}
			if a := pick(annSecured); a != nil {
				r.Secured, found = a.Attrs.Strings("value"), true
			}
			if a := pick(annRolesAllowed); a != nil {
				r.RolesAllowed, found = a.Attrs.Strings("value"), true
			}
			if pick(annPermitAll) != nil {
				r.PermitAll, found = true, true
			}
			if pick(annDenyAll) != nil {
				r.DenyAll, found = true, true
			}
			if found {
				for i := range m.ParamNames {
					r.ParamNames = append(r.ParamNames, m.ParamNames[i])
				}
				if rule, err := security.NewMethodRule(&security.MethodRuleArgs{Method: method, PreAuthorize: r.PreAuthorize, PostAuthorize: r.PostAuthorize, Secured: r.Secured, RolesAllowed: r.RolesAllowed, PermitAll: r.PermitAll, DenyAll: r.DenyAll}); err == nil {
					r.BeforePaths, _ = rule.VariablePaths()
					sort.Strings(r.BeforePaths)
				} else {
					// The rule does not compile: the proxy is still
					// emitted and refuses at startup, naming it.
					r.BeforePaths = nil
				}
				adv.Security = r
			}
		}
		if adv.Tx != nil || adv.Security != nil {
			out = append(out, adv)
		}
	}
	return out
}

func (st *State) emitArgs(in *emitInputs) (*gen.EmitArgs, error) {
	m := st.Manifest
	ix := st.Analysis.Ix
	first := in.refs[0]
	for _, r := range in.refs[1:] {
		for _, pair := range [][2][]byte{{first.facts.MVC, r.facts.MVC}, {first.facts.JSON, r.facts.JSON}, {first.facts.Validation, r.facts.Validation}} {
			if !jsonEqual(pair[0], pair[1]) {
				return nil, fmt.Errorf("stage 5: the witness dumps of reference configurations %q and %q differ: configuration that changes Spring MVC's mappings or Jackson's properties is not implemented as part of the region", first.rc.Name, r.rc.Name)
			}
		}
	}
	mvc, err := loadMVC(first.facts.MVC)
	if err != nil {
		return nil, fmt.Errorf("stage 5: %w", err)
	}
	if mvc != nil && len(in.ops) > 0 {
		// Facts the web pack's checks consume must be in the witness
		// (third web review, finding 7): the converter inventory and
		// whether each handler writes a body.
		if mvc.MessageConverters == nil {
			return nil, fmt.Errorf("stage 5: the witness facts of %q record no message converters (made by a witness older than the inventory): record them again with jago witness", first.rc.Name)
		}
		for _, r := range mvc.Routes {
			if r.ResponseBody == nil {
				return nil, fmt.Errorf("stage 5: the witness facts of %q do not say whether %s writes a body (an older witness): record them again with jago witness", first.rc.Name, r.Method)
			}
		}
		// An unmodelled converter no longer sends the operations back:
		// the binary forwards to Java each request it may serve (rt/web
		// W42); the plan only needs the inventory, checked above.
		if _, err := mvc.ConverterPlan(); err != nil {
			return nil, fmt.Errorf("stage 5: %w", err)
		}
	}
	a := &gen.EmitArgs{
		Module: m.GoModule, Name: m.Name, Version: st.Plan.Transpiler, Boot: in.bootLine, Security: in.securityVersion,
		Provisional: in.opt.Provisional, Ix: ix, Model: st.Model, Translation: in.tres, Wiring: in.wplan, Single: in.single,
		Asserted: in.asserted, Constrained: in.constrained, Handlers: map[string]string{}, ExceptionHandlers: map[string]string{},
		SecurityChains: in.hasSecurity, Telemetry: in.hasTelemetry, Resources: map[string][]byte{}, ResponseStatus: map[string][2]string{},
		JSONBeans: map[string]*gen.JSONBean{}, ValidationProps: map[string][]string{},
	}
	if in.hasSecurity && in.securityVersion == "" {
		return nil, fmt.Errorf("stage 5: Spring Security is on the class path but no spring-security-core jar names its version")
	}
	if in.hasSecurity {
		// The emitted proxy is held to the chains the application built
		// (rt/security S32).
		chains := func(r *referenceEnv) ([][]string, error) {
			if r.facts.Chains == nil {
				// Absent, not empty: the witness writes the field even
				// with no chains, so these facts predate it.
				return nil, fmt.Errorf("stage 5: the witness facts of %q record no security filter chains (made by a witness older than security_chains): record them again with jago witness", r.rc.Name)
			}
			out := [][]string{}
			for _, c := range r.facts.Chains {
				if c.Error != "" {
					return nil, fmt.Errorf("stage 5: the witness of %q could not read the application's security filter chains: %s", r.rc.Name, c.Error)
				}
				out = append(out, append([]string{}, c.Filters...))
			}
			return out, nil
		}
		if a.SpringChains, err = chains(first); err != nil {
			return nil, err
		}
		for _, r := range in.refs[1:] {
			other, err := chains(r)
			if err != nil {
				return nil, err
			}
			if !reflect.DeepEqual(a.SpringChains, other) {
				return nil, fmt.Errorf("stage 5: the security filter chains of reference configurations %q and %q differ: configuration that changes the chains is not implemented as part of the region", first.rc.Name, r.rc.Name)
			}
		}
	}
	if in.bootLine == "" {
		return nil, fmt.Errorf("stage 5: no spring-boot jar names the Boot version")
	}
	for _, k := range sortedKeys(in.advised) {
		a.Advised = append(a.Advised, in.advised[k])
	}
	// Bean classes the security expressions name.
	for i := range a.Advised {
		if s := a.Advised[i].Security; s != nil {
			for _, p := range s.BeforePaths {
				if strings.HasPrefix(p, "@") {
					bean, _, _ := strings.Cut(p[1:], ".")
					for _, c := range in.wplan.Included {
						if c.Name == bean {
							s.BeanClasses[bean] = c.Type
						}
					}
				}
			}
		}
	}

	// Map MVC routes to the converted operations' handlers.
	convertedOp := map[string]*closure.Result{}
	for _, r := range in.converted {
		convertedOp[r.Operation.Name] = r
	}
	routeFor := map[string]bool{}
	var bodyTypes, validated []string
	var controllers []string
	if mvc != nil {
		for i := range mvc.Routes {
			r := &mvc.Routes[i]
			class := strings.ReplaceAll(r.Controller, ".", "/")
			key := mvcKey(r.Method)
			name := key[strings.LastIndexByte(key, '.')+1:]
			desc := "("
			for _, p := range mvcParams(r.Method) {
				desc += toDesc(p)
			}
			desc += ")"
			for _, opName := range in.ops {
				op := convertedOp[opName].Operation
				if op.Class == class && strings.HasPrefix(op.Method, name+desc) {
					a.Handlers[key] = op.Class + "." + op.Method
					routeFor[opName] = true
					// What the handler's validation may reach: its
					// parameters' and return value's types.
					validated = append(validated, r.Returns)
					for _, p := range r.Parameters {
						validated = append(validated, p.Type)
					}
					if mv := r.MethodValidation; mv != nil {
						for _, p := range mv.Parameters {
							validated = append(validated, p.Type)
						}
					}
					bodyTypes = append(bodyTypes, jsonNorm(unwrap(r.Returns, "org.springframework.http.ResponseEntity")))
					if b := unmodelledJSONShape(bodyTypes[len(bodyTypes)-1]); b != nil {
						return nil, &opReplan{op: opName, blocker: b}
					}
					for _, p := range r.Parameters {
						if p.Annotation("org.springframework.web.bind.annotation.RequestBody") != nil {
							bodyTypes = append(bodyTypes, jsonNorm(unwrap(p.Type, "java.util.Optional")))
							if b := unmodelledJSONShape(bodyTypes[len(bodyTypes)-1]); b != nil {
								return nil, &opReplan{op: opName, blocker: b}
							}
						}
					}
					controllers = append(controllers, r.Controller)
				}
			}
		}
	}
	// Converted Kafka listeners (docs/design/kafka.md section 3), in
	// operation order, which numbers the containers without an id.
	unnamed := 0
	for _, opName := range in.ops {
		op := convertedOp[opName].Operation
		if !spring.IsKafkaOperation(op) {
			continue
		}
		spec, err := ix.KafkaListenerSpec(op, unnamed)
		if err != nil {
			return nil, &opReplan{op: opName, blocker: &LaterBlocker{Stage: "generate", What: err.Error(), Count: 1}}
		}
		if !spec.ExplicitID {
			unnamed++
		}
		a.KafkaListeners = append(a.KafkaListeners, gen.KafkaListener{Key: op.Class + "." + op.Method, ID: spec.ID,
			ExplicitID: spec.ExplicitID, IDIsGroup: spec.IDIsGroup, GroupID: spec.GroupID, Topics: spec.Topics})
	}
	// Workflow stubs (docs/design/temporal.md section 3): every
	// @WorkflowInterface whose methods a converted closure reaches through
	// a stub call, with the workflow type each @WorkflowMethod starts.
	stubs := map[string]*gen.TemporalStub{}
	for _, r := range in.converted {
		for _, key := range r.Methods {
			owner, nd, _ := strings.Cut(key, ".")
			e := ix.App.Classes[owner]
			if e == nil || e.Class.Access&classfile.AccInterface == 0 || !ix.Has(e.Class.Annotations, spring.TemporalWorkflowInterfaceAnnotation) {
				continue
			}
			s := stubs[owner]
			if s == nil {
				s = &gen.TemporalStub{Interface: owner, WorkflowTypes: map[string]string{}}
				stubs[owner] = s
			}
			for _, m := range e.Class.Methods {
				if m.Name+m.Descriptor == nd && ix.Find(m.Annotations, spring.TemporalWorkflowMethodAnnotation) != nil {
					s.WorkflowTypes[key] = spring.TemporalWorkflowType(ix, owner, m)
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(stubs)) {
		a.TemporalStubs = append(a.TemporalStubs, *stubs[name])
	}
	// Activity stubs (🎯T39): every @ActivityInterface whose methods a
	// converted workflow reaches through Workflow.newActivityStub, with
	// the activity type each method schedules.
	astubs := map[string]*gen.TemporalActivityStub{}
	for _, r := range in.converted {
		for _, key := range r.Methods {
			owner, nd, _ := strings.Cut(key, ".")
			e := ix.App.Classes[owner]
			if e == nil || e.Class.Access&classfile.AccInterface == 0 || !ix.Has(e.Class.Annotations, spring.TemporalActivityInterfaceAnnotation) {
				continue
			}
			s := astubs[owner]
			if s == nil {
				s = &gen.TemporalActivityStub{Interface: owner, ActivityTypes: map[string]string{}}
				astubs[owner] = s
			}
			for _, m := range e.Class.Methods {
				if m.Name+m.Descriptor == nd && m.Access&classfile.AccStatic == 0 {
					s.ActivityTypes[key] = spring.TemporalActivityType(ix, owner, m)
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(astubs)) {
		a.TemporalActivityStubs = append(a.TemporalActivityStubs, *astubs[name])
	}
	// Converted workflows (🎯T39), on the same terms as activities.
	for _, opName := range in.ops {
		op := convertedOp[opName].Operation
		if op.Kind != "workflow" {
			continue
		}
		if op.Temporal == nil || len(op.Temporal.TaskQueues) == 0 {
			return nil, &opReplan{op: opName, blocker: &LaterBlocker{Stage: "generate", What: "the workflow's task queues are not decided", Count: 1}}
		}
		a.TemporalWorkflows = append(a.TemporalWorkflows, gen.TemporalWorkflow{Key: op.Class + "." + op.Method,
			Type: strings.TrimPrefix(op.Name, "temporal workflow "), Queues: op.Temporal.TaskQueues,
			Package: strings.ReplaceAll(path.Dir(op.Class), "/", ".")})
	}
	// Converted activities (🎯T40): jago try converts one only when its
	// namespace and literal task queues are decided and every type on
	// those queues converts, so the binary's workers are the queues'
	// only ones.
	for _, opName := range in.ops {
		op := convertedOp[opName].Operation
		if op.Kind != "activity" {
			continue
		}
		if op.Temporal == nil || len(op.Temporal.TaskQueues) == 0 {
			return nil, &opReplan{op: opName, blocker: &LaterBlocker{Stage: "generate", What: "the activity's task queues are not decided", Count: 1}}
		}
		a.TemporalActivities = append(a.TemporalActivities, gen.TemporalActivity{Key: op.Class + "." + op.Method,
			Type: strings.TrimPrefix(op.Name, "temporal activity "), Queues: op.Temporal.TaskQueues})
	}
	for _, opName := range in.ops {
		op := convertedOp[opName].Operation
		if spring.IsKafkaOperation(op) || op.Kind == "activity" || op.Kind == "workflow" {
			continue
		}
		if op.Kind == "http" && !routeFor[opName] {
			return nil, &opReplan{op: opName, blocker: &LaterBlocker{Stage: "witness", What: "the witness's MVC dump has no mapping for this handler under the reference configurations", Count: 1}}
		}
		if op.Kind != "http" {
			return nil, &opReplan{op: opName, blocker: &LaterBlocker{Stage: "generate", What: "only HTTP operations are generated; a " + op.Kind + " operation is not", Count: 1}}
		}
	}
	// Exception handlers: the converted controllers' own, and every
	// application advice's.
	addHandler := func(h web.MVCHandler) error {
		key := mvcKey(h.Method)
		owner := strings.ReplaceAll(key[:strings.LastIndexByte(key, '.')], ".", "/")
		name := key[strings.LastIndexByte(key, '.')+1:]
		desc := "("
		for _, p := range mvcParams(h.Method) {
			desc += toDesc(p)
		}
		desc += ")"
		found := ""
		for k := range in.tres.Symbols.Methods {
			if strings.HasPrefix(k, owner+"."+name+desc) {
				found = k
			}
		}
		if found == "" {
			return fmt.Errorf("exception handler %s is not in the translation", h.Method)
		}
		a.ExceptionHandlers[key] = found
		bodyTypes = append(bodyTypes, jsonNorm(unwrap(h.Returns, "org.springframework.http.ResponseEntity")))
		return nil
	}
	if mvc != nil {
		sort.Strings(controllers)
		for _, c := range dedupeStrings(controllers) {
			for _, h := range mvc.Controllers[c] {
				if err := addHandler(h); err != nil {
					return nil, fmt.Errorf("stage 5: %w", err)
				}
			}
		}
		for i := range mvc.Advice {
			adv := &mvc.Advice[i]
			if adv.Handlers == nil {
				continue
			}
			applies := false
			for _, c := range controllers {
				applies = applies || adviceApplies(adv, mvc, c)
			}
			if !applies {
				// It advises only controllers left on Java.
				continue
			}
			if fam := st.Catalog.FrameworkOf(strings.ReplaceAll(adv.Class, ".", "/")); fam != "" && st.Catalog.IsSelfContained(fam) {
				// A self-contained framework's advice (springdoc's)
				// handles that framework's own exceptions, which only
				// its own endpoints raise (J22, DECISIONS.md G2).
				a.SkipAdvice = append(a.SkipAdvice, adv.Class)
				continue
			}
			for _, h := range adv.Handlers {
				if err := addHandler(h); err != nil {
					return nil, fmt.Errorf("stage 5: advice %s applies to every converted operation: %w", adv.Class, err)
				}
			}
		}
		raw, _ := json.Marshal(mvc)
		a.MVC = append(raw, '\n')
	}

	// The JSON dump, pruned to the types the converted operations read
	// and write.
	dump, err := loadJSONDump(first.facts.JSON, in.work)
	if err != nil {
		return nil, fmt.Errorf("stage 5: the JSON dump: %w", err)
	}
	if dump != nil && len(in.ops) == 0 {
		// Nothing converts: every request is proxied, and the binary
		// needs no mapper of the application's.
		dump = nil
	}
	if dump != nil {
		// The manifest's describe list: types converted code writes or
		// reads as JSON where no handler signature names them. The
		// witness must have been told of each (jago witness -describe).
		for _, d := range st.Manifest.Describe {
			if !dumpDescribes(dump, jsonNorm(d)) {
				return nil, fmt.Errorf("stage 5: the manifest's describe list names %s, which the witness facts of %s do not describe: witness again with -describe %s", d, first.rc.Name, d)
			}
			bodyTypes = append(bodyTypes, jsonNorm(d))
			for k := range dump.Types {
				if jsonNorm(k) == jsonNorm(d) {
					a.JSONDescribed = append(a.JSONDescribed, k)
				}
			}
		}
		sort.Strings(a.JSONDescribed)
		keep := pruneDump(dump, bodyTypes)
		pruned := &jsonwitness.Dump{Format: dump.Format, Jackson: dump.Jackson, Mapper: dump.Mapper, Types: map[string]*jsonwitness.TypeInfo{}}
		for _, r := range dump.Roots {
			if keep[r] {
				pruned.Roots = append(pruned.Roots, r)
			}
		}
		for k := range keep {
			if t := dump.Types[k]; t != nil {
				pruned.Types[k] = t
			}
		}
		for _, k := range sortedKeys(pruned.Types) {
			t := pruned.Types[k]
			if t.Kind != "bean" {
				if t.Kind == "enum" {
					return nil, fmt.Errorf("stage 5: JSON type %s is an enum: enum accessors are not generated yet", k)
				}
				continue
			}
			jb := &gen.JSONBean{Class: t.Raw, Getters: map[string]gen.JSONMember{}, Setters: map[string]gen.JSONMember{}, Creators: map[string]gen.JSONMember{}}
			if old := a.JSONBeans[t.Raw]; old != nil {
				jb = old
			}
			if t.Ser != nil {
				for _, p := range t.Ser.Properties {
					if p.Member != nil && p.Unsupported == "" {
						jb.Getters[p.Member.Key()] = member(p.Member)
					}
				}
			}
			if t.Deser != nil {
				switch t.Deser.Creator.Kind {
				case "default":
					jb.Default = true
				case "properties":
					if c := t.Deser.Creator.Member; c != nil {
						jb.Creators[c.Key()] = member(c)
					}
				}
				for _, p := range t.Deser.Properties {
					if p.Member != nil && (p.Member.Kind == "method" || p.Member.Kind == "field") {
						jb.Setters[p.Member.Key()] = member(p.Member)
					}
				}
			}
			a.JSONBeans[t.Raw] = jb
		}
		raw, err := json.Marshal(pruned)
		if err != nil {
			return nil, err
		}
		a.JSON = append(raw, '\n')
		// The mapper's configuration is global: one setting the JSON
		// pack refuses keeps every converted HTTP operation on Java.
		cfgOnly := &jsonwitness.Dump{Format: dump.Format, Jackson: dump.Jackson, Mapper: dump.Mapper, Types: map[string]*jsonwitness.TypeInfo{}}
		if built, err := jsonwitness.Build(cfgOnly, webjava.JDK(), &jsonwitness.Accessors{}); err != nil {
			return nil, &opReplan{op: in.ops[0], all: true, blocker: &LaterBlocker{Stage: "json", What: "the application's ObjectMapper: " + err.Error(), Count: 1}}
		} else if _, err := rtjson.NewMapper(built.Config); err != nil {
			return nil, &opReplan{op: in.ops[0], all: true, blocker: &LaterBlocker{Stage: "json", What: "the application's ObjectMapper: " + err.Error(), Count: 1}}
		}
	}
	// The application's classes rt/jdbc may use as beans, when converted
	// code uses rt/jdbc: Spring's own descriptors of each, from the
	// witness (bean_properties), for jdbc.RegisterBean.
	usesJDBC := false
	for _, entries := range in.tres.Uses {
		for _, u := range entries {
			usesJDBC = usesJDBC || strings.HasPrefix(u, "org/springframework/jdbc/")
		}
	}
	if usesJDBC {
		if first.facts.BeanPropertiesError != "" {
			return nil, fmt.Errorf("stage 5: the witness of %q could not read the application's bean properties: %s", first.rc.Name, first.facts.BeanPropertiesError)
		}
		if first.facts.BeanProperties == nil {
			return nil, fmt.Errorf("stage 5: the witness facts of %q record no bean properties (made by a witness older than bean_properties), which rt/jdbc's bean-based parameter sources and row mappers need: record them again with jago witness", first.rc.Name)
		}
		// A class Spring registered as a bean is a component, not data
		// rt/jdbc reads or fills.
		components := map[string]bool{}
		for _, b := range first.facts.Beans {
			components[stripCGLIB(b.Type)] = true
			components[stripCGLIB(b.DefinitionClass)] = true
		}
		for _, class := range sortedKeys(first.facts.BeanProperties) {
			if components[class] {
				continue
			}
			bp := first.facts.BeanProperties[class]
			bc := &gen.BeanClass{Class: class, NoArgConstructor: bp.NoArgConstructor}
			member := func(acc *witness.Accessor) *gen.JSONMember {
				if acc == nil {
					return nil
				}
				return &gen.JSONMember{Kind: "method", Class: acc.Class, Name: acc.Name, Params: acc.Params}
			}
			for _, p := range bp.Properties {
				bc.Properties = append(bc.Properties, gen.BeanClassProperty{Name: p.Name, Type: p.Type, Read: member(p.Read), Write: member(p.Write)})
			}
			a.BeanClasses = append(a.BeanClasses, bc)
		}
	}
	if v := first.facts.Validation; len(v) > 0 && string(v) != "null" {
		vd := &web.ValidationDump{}
		if err := json.Unmarshal(v, vd); err != nil {
			return nil, fmt.Errorf("stage 5: the validation dump: %w", err)
		}
		// Only the classes the converted operations validate: those named
		// in their handlers' parameter and return types, and what those
		// cascade to (a cascaded property or container element, by the
		// classes its type names). A class only other operations validate
		// is left out, with its constraint validators. Each kept class
		// must be translated: the validators read its translation.
		reach := validatedClasses(vd, validated)
		for class := range vd.Types {
			cs, ok := in.tres.Symbols.Classes[strings.ReplaceAll(class, ".", "/")]
			if !reach[class] || !ok || cs.Shell {
				delete(vd.Types, class)
			}
		}
		for class, t := range vd.Types {
			for prop := range t.Properties {
				a.ValidationProps[class] = append(a.ValidationProps[class], prop)
			}
			sort.Strings(a.ValidationProps[class])
		}
		raw, _ := json.Marshal(vd)
		a.Validation = append(raw, '\n')
	}

	// Packaged resources and the jar's version.
	for p, data := range st.App.Resources {
		if strings.HasPrefix(p, "BOOT-INF/") || strings.HasPrefix(p, "META-INF/") || !fs.ValidPath(p) {
			continue
		}
		a.Resources[p] = data
	}
	if mf, ok := st.App.Resources["META-INF/MANIFEST.MF"]; ok {
		for _, line := range strings.Split(strings.ReplaceAll(string(mf), "\r\n ", ""), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Implementation-Version:"); ok {
				a.ApplicationVersion = strings.TrimSpace(v)
			}
		}
	}
	// @ResponseStatus on application exception classes.
	for _, n := range st.App.AppClasses() {
		if !ix.IsA(n, "java/lang/Throwable") {
			continue
		}
		e := st.App.Classes[n]
		if rs := ix.Find(e.Class.Annotations, annResponseStatus); rs != nil {
			code := ""
			for _, attr := range []string{"code", "value"} {
				if es := rs.Attrs.Enums(attr); len(es) > 0 && es[0] != "INTERNAL_SERVER_ERROR" {
					code = statusCode(es[0])
				}
			}
			if code == "" {
				code = "500"
			}
			a.ResponseStatus[strings.ReplaceAll(n, "/", ".")] = [2]string{code, rs.Attrs.String("reason")}
		}
	}
	_, hibernate := st.App.Classes["org/hibernate/SessionFactory"]
	a.JPA = hibernate || st.jpaProvider != ""
	a.Identity = st.identity
	a.InactiveWhy = in.wplan.InactiveRefusals(in.region)
	a.Region = st.regionDoc(in, a)
	return a, nil
}

func member(m *jsonwitness.Member) gen.JSONMember {
	return gen.JSONMember{Kind: m.Kind, Class: m.Class, Name: m.Name, Params: m.Params}
}

func statusCode(name string) string {
	for c := 100; c < 600; c++ {
		if s := web.StatusString(c); s == name || strings.HasSuffix(s, " "+name) {
			return strconv.Itoa(c)
		}
	}
	return ""
}

func dedupeStrings(in []string) []string {
	var out []string
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}

func jsonNorm(s string) string { return strings.ReplaceAll(s, " ", "") }

// unmodelledJSONShapes are the Spring Data types whose Java getters
// rt/jdbc models (page.go) but whose JSON document it does not: a
// PageImpl is written with its pageable, sort, totals and flags.
var unmodelledJSONShapes = []string{
	"org.springframework.data.domain.Page",
	"org.springframework.data.domain.PageImpl",
	"org.springframework.data.domain.Slice",
	"org.springframework.data.domain.SliceImpl",
	"org.springframework.data.domain.Pageable",
	"org.springframework.data.domain.Sort",
}

// unmodelledJSONShape is the later-stage blocker for a handler body
// type that names one of unmodelledJSONShapes, anywhere in its generic
// arguments, and nil for any other type.
func unmodelledJSONShape(typ string) *LaterBlocker {
	t := jsonNorm(typ)
	for _, name := range unmodelledJSONShapes {
		for from := 0; ; {
			i := strings.Index(t[from:], name)
			if i < 0 {
				break
			}
			end := from + i + len(name)
			if end == len(t) || t[end] == '<' || t[end] == ',' || t[end] == '>' {
				return &LaterBlocker{Stage: "generate", What: "the JSON document of " + name + " is not modelled: " + typ, Count: 1}
			}
			from = end
		}
	}
	return nil
}

func unwrap(generic, raw string) string {
	t := strings.ReplaceAll(generic, " ", "")
	if strings.HasPrefix(t, raw+"<") && strings.HasSuffix(t, ">") {
		return t[len(raw)+1 : len(t)-1]
	}
	return t
}

// pruneDump returns the type keys reachable from the roots.
// dumpDescribes reports whether the dump describes the type whose
// canonical name, spaces removed, is want.
func dumpDescribes(d *jsonwitness.Dump, want string) bool {
	for k := range d.Types {
		if jsonNorm(k) == want {
			return true
		}
	}
	return false
}

func pruneDump(d *jsonwitness.Dump, roots []string) map[string]bool {
	keep := map[string]bool{}
	var visit func(k string)
	visit = func(k string) {
		if k == "" || keep[k] {
			return
		}
		t := d.Types[k]
		if t == nil {
			return
		}
		keep[k] = true
		visit(t.Elem)
		visit(t.Key)
		visit(t.Value)
		if t.Ser != nil {
			for _, p := range t.Ser.Properties {
				visit(p.Type)
			}
		}
		if t.Deser != nil {
			for _, p := range t.Deser.Properties {
				visit(p.Type)
			}
			for _, p := range t.Deser.Creator.Params {
				visit(p.Type)
			}
		}
	}
	for _, r := range roots {
		visit(r)
		// A root's key may be its canonical form with spaces removed.
		for k := range d.Types {
			if jsonNorm(k) == r {
				visit(k)
			}
		}
	}
	return keep
}

func jsonEqual(a, b []byte) bool {
	var x, y bytes.Buffer
	if json.Compact(&x, a) != nil || json.Compact(&y, b) != nil {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(x.Bytes(), y.Bytes())
}

func fileSum(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "(unreadable)"
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// treeSum identifies a source tree: every file's path and content.
func treeSum(root string) string {
	h := sha256.New()
	var paths []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)
	for _, p := range paths {
		rel, _ := filepath.Rel(root, p)
		data, _ := os.ReadFile(p)
		fmt.Fprintf(h, "%s %d\n", filepath.ToSlash(rel), len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (st *State) regionDoc(in *emitInputs, a *gen.EmitArgs) *gen.RegionDoc {
	m := st.Manifest
	d := &gen.RegionDoc{Application: m.Name, Version: st.Plan.Transpiler, Provisional: in.opt.Provisional, Decisions: st.Plan.Decisions.ByKind, Keys: in.region, Identity: st.identity, Transpiler: TranspilerDigest()}
	for _, id := range sortedKeys(st.Plan.Decisions.Provisional) {
		d.ProvisionalDecisions = append(d.ProvisionalDecisions, fmt.Sprintf("`%s`: %s", id, st.Plan.Decisions.Provisional[id]))
	}
	d.Inputs = append(d.Inputs, gen.Input{Name: "jar", Path: m.Jar, SHA256: fileSum(m.Path(m.Jar))})
	for _, mod := range st.App.Modules {
		d.Inputs = append(d.Inputs, gen.Input{Name: "project module (in the jar)", Path: mod, SHA256: "-"})
	}
	for _, r := range m.SourceRoots {
		d.Inputs = append(d.Inputs, gen.Input{Name: "source root", Path: r, SHA256: treeSum(m.Path(r))})
	}
	if m.ClasspathFile != "" {
		d.Inputs = append(d.Inputs, gen.Input{Name: "compile class path", Path: m.ClasspathFile, SHA256: fileSum(m.Path(m.ClasspathFile))})
	}
	d.Inputs = append(d.Inputs, gen.Input{Name: "decisions", Path: m.Decisions, SHA256: fileSum(m.Path(m.Decisions))})
	for _, r := range in.refs {
		d.Inputs = append(d.Inputs, gen.Input{Name: "witness facts, " + r.rc.Name, Path: filepath.Join(m.Facts, r.rc.Name+".json"), SHA256: fileSum(filepath.Join(m.Path(m.Facts), r.rc.Name+".json"))})
	}
	for _, op := range st.Plan.Operations {
		d.Operations = append(d.Operations, gen.OpLane{Name: op.Name, Lane: op.Lane, Reason: op.Reason})
	}
	if in.single != nil {
		d.Single = in.single.Config
	}
	for _, c := range sortedKeys(in.asserted) {
		d.Assertions = append(d.Assertions, fmt.Sprintf("condition `%s` holds: %v (decision condition:%s)", strings.ReplaceAll(c, "/", "."), in.asserted[c], strings.ReplaceAll(c, "/", ".")))
	}
	d.Refusals = []string{
		"a configuration in which a bean the converted operations need would be provided by a candidate this binary does not implement (the key and the bean are named);",
		"a configuration that registers a bean no reference configuration registers (listed below);",
		"a key the decisions file constrains, outside its allowed set;",
		"a guard on a condition class with no Go implementation and no assertion;",
		"what each linked pack refuses by name at startup (below);",
		"a Spring Security line other than the recorded ones (rt/security);",
	}
	if a.JPA {
		d.Refusals = append(d.Refusals, "`spring.jpa.hibernate.ddl-auto` set to anything but `none` or `validate`, or `spring.jpa.generate-ddl=true`: the JPA provider on the class path must not manage the schema (internal/gen/DECISIONS.md G4).")
		if st.jpaProvider != "" {
			d.Refusals = append(d.Refusals, "a value of `spring.jpa.open-in-view` other than the reference configurations' (listed with the keys above): the JPA provider bean `"+st.jpaProvider+"` is registered, and open-in-view binds an EntityManager to each request that a JDBC-only transaction would join; and whatever `rt/tx` refuses by name that a JDBC-only transaction could observe from JPA (G4).")
		}
	}
	if in.single != nil {
		d.Refusals = append(d.Refusals, "any consulted key whose value differs from the single reference configuration's.")
	}
	for _, c := range sortedKeys(st.unreached) {
		d.Refusals = append(d.Refusals, fmt.Sprintf("a configuration whose evaluation reaches condition `%s`, which has no Go implementation and which no reference configuration reaches (the keys table says which values do; DECISIONS.md G27).", strings.ReplaceAll(c, "/", ".")))
	}
	d.Inactive = sortedKeys(in.inactive)
	set := map[string]bool{}
	for _, p := range runtimePacks(a) {
		set[strings.SplitN(p, "/", 2)[0]] = true
	}
	d.Packs = sortedKeys(set)
	for _, c := range in.wplan.Included {
		if strings.HasPrefix(c.Source, "jago/synthetic") {
			d.Notes = append(d.Notes, fmt.Sprintf("Bean `%s` is synthetic: Spring registers it through an import selector the static reading cannot follow (internal/gen/DECISIONS.md G7).", c.Name))
		}
	}
	d.Notes = append(d.Notes, "Logging goes through `rt/log`, a stand-in that writes Spring Boot's default console pattern until the logging accommodation of target T14; the oracle does not compare logs.")
	if st.Plan.Decisions.Total > 0 {
		var kinds []string
		for _, k := range decisions.Kinds {
			if n := st.Plan.Decisions.ByKind[k]; n > 0 {
				kinds = append(kinds, fmt.Sprintf("%d %s", n, k))
			}
		}
		d.Notes = append(d.Notes, "Decisions honoured: "+strings.Join(kinds, ", ")+".")
	}
	return d
}

// adviceApplies is ControllerAdviceBean.isApplicableToBeanType for a
// controller class of the dump: no selector applies to every
// controller; otherwise a base package, an assignable type or an
// annotation must match.
func adviceApplies(a *web.MVCAdvice, d *web.MVCDump, class string) bool {
	pk, at, an := a.Packages(), a.AssignableTypes, a.Annotations
	if len(pk)+len(at)+len(an) == 0 {
		return true
	}
	for _, p := range pk {
		if strings.HasPrefix(class, strings.TrimSuffix(p, ".")+".") {
			return true
		}
	}
	types := d.ControllerTypes[class]
	for _, t := range at {
		for _, x := range types.Assignable {
			if x == t {
				return true
			}
		}
	}
	for _, t := range an {
		for _, x := range types.Annotations {
			if x == t {
				return true
			}
		}
	}
	return false
}

// typeNames are the qualified class names in a generic type's spelling.
var typeNames = regexp.MustCompile(`[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)+`)

// validatedClasses are the classes of a validation dump that validating
// the given types can reach: each class a type names, and through each
// cascaded property or container element of a reached class, the
// classes its type names.
func validatedClasses(vd *web.ValidationDump, roots []string) map[string]bool {
	reach := map[string]bool{}
	var queue []string
	add := func(typ string) {
		for _, n := range typeNames.FindAllString(typ, -1) {
			if _, ok := vd.Types[n]; ok && !reach[n] {
				reach[n] = true
				queue = append(queue, n)
			}
		}
	}
	for _, r := range roots {
		add(r)
	}
	var cascades func([]web.ElementInfo) bool
	cascades = func(es []web.ElementInfo) bool {
		for _, e := range es {
			if e.Cascaded || cascades(e.Elements) {
				return true
			}
		}
		return false
	}
	for len(queue) > 0 {
		c := vd.Types[queue[0]]
		queue = queue[1:]
		for _, p := range c.Properties {
			if p.Cascaded || cascades(p.Elements) {
				add(p.Type)
			}
		}
	}
	return reach
}

// txAttributesOf is Spring's AnnotationTransactionAttributeSource for a
// method of class, nil when none applies. Spring tries the method, then
// the class; at each, its own @Transactional is read before
// jakarta.transaction.Transactional, so a JTA annotation on the method
// beats Spring's on the class, and Spring's beats JTA's on the same
// element (recorded: rt/jdbc/testdata/t29record, "placement").
//
// Spring's parser finds its annotation on the method, a method it
// overrides in a superclass or an interface, and on the class, its
// interfaces and superclasses. The JTA parser reads only what the
// method itself declares, and on the class the class and its
// superclasses (the annotation is @Inherited), not interfaces.
func txAttributesOf(ix *spring.Index, class string, m *classfile.Member, method string) *gen.TxAttributes {
	if a := ix.Find(ix.MethodAnnotations(class, m), annTransactional); a != nil {
		return springTxAttributes(method, a)
	}
	if a := ix.Find(m.Annotations, annJtaTransactional); a != nil {
		return jtaTxAttributes(method, a)
	}
	if a := ix.Find(springClassAnnotations(ix, class), annTransactional); a != nil {
		return springTxAttributes(method, a)
	}
	if a := ix.Find(ix.ClassAnnotations(class), annJtaTransactional); a != nil {
		return jtaTxAttributes(method, a)
	}
	return nil
}

// springClassAnnotations are the annotations Spring's find semantics
// see on a class: its own, then its interfaces' (and theirs), then its
// superclass's.
func springClassAnnotations(ix *spring.Index, class string) []*classfile.Annotation {
	var out []*classfile.Annotation
	seen := map[string]bool{}
	var walk func(name string)
	walk = func(name string) {
		e, ok := ix.App.Classes[name]
		if !ok || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, e.Class.Annotations...)
		for _, i := range e.Class.Interfaces {
			walk(i)
		}
		if e.Class.Super != "" {
			walk(e.Class.Super)
		}
	}
	walk(class)
	return out
}

// springTxAttributes are Spring's @Transactional attributes.
func springTxAttributes(method string, tx *spring.Merged) *gen.TxAttributes {
	at := tx.Attrs
	t := &gen.TxAttributes{Method: method, ReadOnly: at.Bool("readOnly")}
	if e := at.Enums("propagation"); len(e) > 0 {
		t.Propagation = e[0]
	}
	if e := at.Enums("isolation"); len(e) > 0 {
		t.Isolation = e[0]
	}
	if v, ok := at["timeout"].(int32); ok && v > 0 {
		t.Timeout = int(v)
	}
	for _, c := range at.Classes("rollbackFor") {
		t.RollbackFor = append(t.RollbackFor, strings.ReplaceAll(c, "/", "."))
	}
	for _, c := range at.Classes("noRollbackFor") {
		t.NoRollbackFor = append(t.NoRollbackFor, strings.ReplaceAll(c, "/", "."))
	}
	t.RollbackForClassName = at.Strings("rollbackForClassName")
	t.NoRollbackForClassName = at.Strings("noRollbackForClassName")
	return t
}

// jtaTxAttributes are Spring's reading of jakarta.transaction.Transactional
// (JtaTransactionAnnotationParser): value is the propagation (a TxType,
// which has no NESTED), rollbackOn the rollback rules and dontRollbackOn
// the exceptions that do not roll back.
func jtaTxAttributes(method string, jta *spring.Merged) *gen.TxAttributes {
	t := &gen.TxAttributes{Method: method}
	if e := jta.Attrs.Enums("value"); len(e) > 0 {
		t.Propagation = e[0]
	}
	for _, c := range jta.Attrs.Classes("rollbackOn") {
		t.RollbackFor = append(t.RollbackFor, strings.ReplaceAll(c, "/", "."))
	}
	for _, c := range jta.Attrs.Classes("dontRollbackOn") {
		t.NoRollbackFor = append(t.NoRollbackFor, strings.ReplaceAll(c, "/", "."))
	}
	return t
}
