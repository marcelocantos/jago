// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

//go:embed support/web.go.tmpl
var webSupport string

// AppPackage is the directory and package name of the generated
// application code (docs/design/encoding.md, "Shape of the output").
const AppPackage = "app"

// EmitArgs are everything the generators read. internal/build fills
// them from the stages before; nothing here decides what converts.
type EmitArgs struct {
	Module, Name, Version string
	// Boot is the Spring Boot line ("4.0") and Security the version of
	// spring-security-core on the class path ("" without it).
	Boot, Security string
	// ApplicationVersion is the jar manifest's Implementation-Version.
	ApplicationVersion string
	// Provisional marks output that honours risky decisions without
	// accepted evidence (jago build -provisional).
	Provisional bool

	Ix          *spring.Index
	Model       *packs.Model
	Translation *translate.Result
	Wiring      *WiringPlan
	// Single is the reference configuration the region is narrowed to,
	// with its registered candidates and every consulted key's value;
	// nil when guards are emitted.
	Single *SinglePoint
	// Asserted are condition classes fixed by an honoured assertion.
	Asserted map[string]bool
	// Constrained are keys the decisions file constrains, with their
	// allowed values ("(unset)" for absent).
	Constrained map[string][]string
	// Handlers maps the class and method name of each converted handler
	// method (the MVC dump's key, "com.acme.OwnerController.addOwner")
	// to its symbol key (owner.name+descriptor); ExceptionHandlers the
	// same for @ExceptionHandler methods.
	Handlers          map[string]string
	ExceptionHandlers map[string]string
	// Advised are the methods that get an m__proxy.
	Advised []AdvisedMethod
	// SkipAdvice are advice classes of self-contained frameworks, left
	// out of the advice chain.
	SkipAdvice []string
	// JPA is set when a JPA provider (Hibernate) is on the class path:
	// its mapping annotations are modelled as consumed by nobody, which
	// holds only while it does not manage the schema (DECISIONS.md G4).
	JPA bool
	// SecurityChains is set when the application has Spring Security on
	// its class path: the filter chain proxy is built from the
	// SecurityFilterChain beans and installed in the web pack's hook.
	SecurityChains bool
	// Telemetry is set when the OpenTelemetry Spring Boot starter's WebMvc6
	// provider is on the class path: the binary reads its otel.*
	// properties, builds the SDK and registers rt/telemetry's server-span
	// filter ahead of the security chain (rt/telemetry/README.md).
	Telemetry bool
	// SpringChains are the filters of each chain of the application's
	// FilterChainProxy as the witness recorded them, in its order: the
	// emitted proxy is held to them at startup (rt/security S32).
	SpringChains [][]string
	// MVC, JSON and Validation are the dumps (JSON pruned to the types
	// the converted operations use, normalised as rt/json loads it).
	MVC, JSON, Validation []byte
	// BeanClasses are the translated application classes rt/jdbc may
	// use as beans, registered at startup (jdbc.RegisterBean); empty
	// when no converted code uses rt/jdbc.
	BeanClasses []*BeanClass
	// JSONBeans, JSONEnums are the bean and enum types of the JSON dump
	// by Java name, with the members it reads.
	JSONBeans map[string]*JSONBean
	// JSONDescribed are the manifest's describe list as the dump keys
	// them: types converted code writes as JSON where no handler
	// signature says so. The emitted start refuses one rt/json cannot
	// write.
	JSONDescribed []string
	// ValidationProps are the properties the validation dump reads, by
	// class.
	ValidationProps map[string][]string
	// Resources are the jar's packaged resources.
	Resources map[string][]byte
	// ResponseStatus are application exception classes with
	// @ResponseStatus: binary name to code and reason.
	ResponseStatus map[string][2]string
	// Region is REGION.md's content.
	Region *RegionDoc
	// Identity is the build identity; the binary answers
	// --jago.identity with it.
	Identity string
	// InactiveWhy is, for each inactive bean source, the refusal that
	// names the keys whose values would register it and the values the
	// region allows.
	InactiveWhy map[string]string
	// KafkaListeners are the converted @KafkaListener methods, started
	// after the context is ready (jago_kafka.go).
	KafkaListeners []KafkaListener
	// TemporalStubs are the @WorkflowInterface types converted code
	// builds workflow stubs of (jago_temporal.go).
	TemporalStubs []TemporalStub
	// TemporalActivities are the converted activity methods, run by Go
	// workers started after the context is ready (jago_temporal.go).
	TemporalActivities []TemporalActivity
	// TemporalWorkflows are the converted workflow methods, run by Go
	// workers on their task queues (🎯T39).
	TemporalWorkflows []TemporalWorkflow
	// TemporalActivityStubs are the @ActivityInterface types converted
	// workflow code builds stubs of.
	TemporalActivityStubs []TemporalActivityStub
}

// AdvisedMethod is one method Spring proxies.
type AdvisedMethod struct {
	// Key is owner.name+descriptor of the implementation advised.
	Key string
	// Tx is set for @Transactional.
	Tx *TxAttributes
	// Security is the merged method security, nil for none.
	Security *SecurityRule
}

// TxAttributes are the attributes of a @Transactional method.
type TxAttributes struct {
	Method                                                                   string
	Propagation                                                              string
	Isolation                                                                string
	Timeout                                                                  int
	ReadOnly                                                                 bool
	RollbackFor, RollbackForClassName, NoRollbackFor, NoRollbackForClassName []string
}

// SecurityRule is a secured method's annotations and how each
// variable path its expressions read is resolved.
type SecurityRule struct {
	Method                      string
	PreAuthorize, PostAuthorize string
	Secured, RolesAllowed       []string
	PermitAll, DenyAll          bool
	// BeforePaths are the variable paths the before-invocation rule
	// reads (security.MethodRule.VariablePaths); BeanClasses the class
	// of each bean a path names (@name.property), and ParamNames the
	// Java parameter names (#name).
	BeforePaths []string
	BeanClasses map[string]string
	ParamNames  []string
}

// BeanClass is an application class as Spring's BeanWrapper sees it
// (the witness's bean_properties): rt/jdbc's bean-based parameter
// sources and row mappers read and write it through these.
type BeanClass struct {
	Class            string // binary name
	NoArgConstructor bool
	Properties       []BeanClassProperty
}

// BeanClassProperty is one PropertyDescriptor.
type BeanClassProperty struct {
	Name, Type  string      // the type's binary name
	Read, Write *JSONMember // nil when absent
}

// JSONBean is a bean type of the JSON dump.
type JSONBean struct {
	Class   string
	Default bool
	// Getters, Setters and Creators are the dump's members by key, with
	// their Java member.
	Getters  map[string]JSONMember
	Setters  map[string]JSONMember
	Creators map[string]JSONMember
}

// JSONMember names one member of a bean.
type JSONMember struct {
	Kind   string // method, field, constructor
	Class  string // binary name
	Name   string
	Params []string // Java type names
}

// SinglePoint is a region narrowed to one reference configuration.
type SinglePoint struct {
	Config string
	// Registered are the candidates registered, in registration order.
	Registered []*wiring.Candidate
	// Keys are the keys the guards consulted, with the value each had
	// ("" and Unset for absent).
	Keys  []string
	Value map[string]string
	Unset map[string]bool
}

// emitter writes the generated files.
type emitter struct {
	a       *EmitArgs
	sym     *translate.Symbols
	imports map[string]bool
	fields  map[string][]string // Go struct type -> field names
	errs    []string
}

func (e *emitter) fail(format string, args ...any) {
	e.errs = append(e.errs, fmt.Sprintf(format, args...))
}

// EmitError lists everything the generators could not express. Each
// is a defect in a generator, a pack or a decision, never something
// to fix in the output.
type EmitError struct{ Problems []string }

func (e *EmitError) Error() string {
	return "gen: " + strings.Join(e.Problems, "\ngen: ")
}

// Emit writes the generated files of a build into out: the translated
// package with the glue next to it, main.go and REGION.md. The runtime
// and go.mod are the caller's (Output.AddRuntime).
func Emit(a *EmitArgs, out *Output) error {
	e := &emitter{a: a, sym: a.Translation.Symbols, fields: map[string][]string{}}
	e.parseStructs()
	names := make([]string, 0, len(a.Translation.Files))
	for n := range a.Translation.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := out.Add(AppPackage+"/"+n, a.Translation.Files[n]); err != nil {
			return err
		}
	}
	files := map[string]string{
		"jago_main.go":     e.main(),
		"jago_wiring.go":   e.wiring(),
		"jago_proxies.go":  e.proxies(),
		"jago_routes.go":   e.routes(),
		"jago_json.go":     e.json(),
		"jago_beans.go":    e.beanDescriptors(),
		"jago_kafka.go":    e.kafka(),
		"jago_temporal.go": e.temporal(),
		// The probes jago hybrid runs, compiled in only under the build
		// tag jago build sets; jago hybrid reads the tag from the
		// binary's build information before it runs a probe
		// (internal/cut), so no binary without them is started by one.
		"jago_probe.go":     probeOn,
		"jago_probe_off.go": probeOff,
	}
	if len(e.errs) > 0 {
		sort.Strings(e.errs)
		return &EmitError{Problems: e.errs}
	}
	fnames := make([]string, 0, len(files))
	for n := range files {
		fnames = append(fnames, n)
	}
	sort.Strings(fnames)
	for _, n := range fnames {
		if err := out.AddGo(AppPackage+"/"+n, files[n]); err != nil {
			return err
		}
	}
	if err := out.AddGo(AppPackage+"/jago_web.go", strings.ReplaceAll(webSupport, "{{MODULE}}", a.Module)); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{"jago_mvc.json", a.MVC}, {"jago_json.json", a.JSON}, {"jago_validation.json", a.Validation}} {
		data := f.data
		if len(data) == 0 {
			data = []byte("null\n")
		}
		if err := out.Add(AppPackage+"/"+f.name, data); err != nil {
			return err
		}
	}
	// Packaged resources, embedded for rt/config's class-path sources.
	if err := out.Add(AppPackage+"/jago_resources/.jago", []byte("the application's packaged resources\n")); err != nil {
		return err
	}
	res := make([]string, 0, len(a.Resources))
	for p := range a.Resources {
		res = append(res, p)
	}
	sort.Strings(res)
	for _, p := range res {
		if err := out.Add(AppPackage+"/jago_resources/"+p, a.Resources[p]); err != nil {
			return err
		}
	}
	if err := out.AddGo("main.go", fmt.Sprintf(`// Code generated by jago; DO NOT EDIT.

// Command %s is %s converted to Go by jago %s; REGION.md says what it
// supports and refuses.
package main

import %q

func main() { app.Main() }
`, goIdentSafe(a.Name), a.Name, a.Version, a.Module+"/"+AppPackage)); err != nil {
		return err
	}
	return out.Add("REGION.md", []byte(a.Region.Markdown()))
}

func goIdentSafe(s string) string {
	return regexp.MustCompile(`[^A-Za-z0-9_]`).ReplaceAllString(s, "_")
}

// parseStructs reads the Go field names of the translated structs, so
// that injected fields and JSON field accessors use the names the
// translator chose (it renames a field that collides with a method).
func (e *emitter) parseStructs() {
	fset := token.NewFileSet()
	names := make([]string, 0, len(e.a.Translation.Files))
	for n := range e.a.Translation.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, e.a.Translation.Files[n], 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				ts := s.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, fl := range st.Fields.List {
					for _, nm := range fl.Names {
						e.fields[ts.Name.Name] = append(e.fields[ts.Name.Name], nm.Name)
					}
				}
			}
		}
	}
}

// fieldName is the Go name of a Java field of a class.
func (e *emitter) fieldName(class, field string) (string, bool) {
	cs, ok := e.sym.Classes[class]
	if !ok {
		return "", false
	}
	typ := strings.TrimPrefix(cs.GoType, "*")
	base := field
	if strings.ContainsRune(base, '$') {
		base = strings.ReplaceAll(base, "$", "_S_")
	}
	var found []string
	for _, f := range e.fields[typ] {
		if f == base || f == base+"_" || f == base+"_f" || strings.HasPrefix(f, base+"_f_") {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 1:
		return found[0], true
	case 0:
		return "", false
	}
	for _, f := range found {
		if f == base {
			return f, true
		}
	}
	return found[0], true
}

// method finds a method symbol by owner, name and descriptor, walking
// application superclasses.
func (e *emitter) method(class, nameDesc string) (string, translate.MethodSymbol, bool) {
	for c := class; c != ""; {
		k := c + "." + nameDesc
		if m, ok := e.sym.Methods[k]; ok {
			return k, m, true
		}
		ent, ok := e.a.Ix.App.Classes[c]
		if !ok {
			break
		}
		c = ent.Class.Super
	}
	return "", translate.MethodSymbol{}, false
}

// methodByJava finds a method by its Java name and parameter type
// names ("java.lang.String"), walking application superclasses.
func (e *emitter) methodByJava(class, name string, params []string) (string, translate.MethodSymbol, bool) {
	want := "("
	for _, p := range params {
		want += javaToDesc(p)
	}
	want += ")"
	for c := class; c != ""; {
		var keys []string
		for k := range e.sym.Methods {
			if strings.HasPrefix(k, c+"."+name+want) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			return keys[0], e.sym.Methods[keys[0]], true
		}
		ent, ok := e.a.Ix.App.Classes[c]
		if !ok {
			break
		}
		c = ent.Class.Super
	}
	return "", translate.MethodSymbol{}, false
}

// javaToDesc turns a Java type name as reflection prints it into a
// descriptor ("java.lang.String" -> "Ljava/lang/String;", "int[]" ->
// "[I"); generic arguments are erased.
func javaToDesc(t string) string {
	if i := strings.IndexByte(t, '<'); i >= 0 {
		t = t[:i] + t[strings.LastIndexByte(t, '>')+1:]
	}
	dims := ""
	for strings.HasSuffix(t, "[]") {
		dims += "["
		t = t[:len(t)-2]
	}
	if strings.HasPrefix(t, "[") {
		return strings.ReplaceAll(t, ".", "/")
	}
	prim := map[string]string{"boolean": "Z", "byte": "B", "char": "C", "short": "S", "int": "I", "long": "J", "float": "F", "double": "D", "void": "V"}
	if p, ok := prim[t]; ok {
		return dims + p
	}
	return dims + "L" + strings.ReplaceAll(t, ".", "/") + ";"
}

// call renders a call of a translated method or constructor.
func call(recv string, m translate.MethodSymbol, th string, args []string) string {
	if m.Thread {
		args = append([]string{th}, args...)
	}
	if recv == "" || m.Static {
		return m.GoName + "(" + strings.Join(args, ", ") + ")"
	}
	return recv + "." + m.GoName + "(" + strings.Join(args, ", ") + ")"
}

// asType converts an `any` to a Go type of translated code.
func asType(goType, v string) string {
	if goType == "any" || goType == "" {
		return v
	}
	return "java.As[" + goType + "](" + v + ")"
}

// toAny converts a value of a Go type to an `any` under the encoding's
// representation rules.
func toAny(goType, v string) string {
	switch goType {
	case "", "any":
		return v
	case "string", "bool", "int8", "int16", "int32", "int64", "uint16", "float32", "float64":
		return "any(" + v + ")"
	}
	return "java.Any(" + v + ")"
}

func q(s string) string { return strconv.Quote(s) }

// ---- main

func (e *emitter) main() string {
	a := e.a
	var b strings.Builder
	b.WriteString("// Code generated by jago; DO NOT EDIT.\n\npackage app\n\n")
	b.WriteString(`import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"` + a.Module + `/rt/config"
	"` + a.Module + `/rt/java"
	jagolog "` + a.Module + `/rt/log"
	"` + a.Module + `/rt/web"
	"` + a.Module + `/rt/web/webjava"
	"` + a.Module + `/rt/wiring"
`)
	if a.Security != "" {
		b.WriteString("\t\"" + a.Module + "/rt/security\"\n")
	}
	if a.Telemetry {
		b.WriteString("\t\"" + a.Module + "/rt/telemetry\"\n\t\"" + a.Module + "/rt/web/webotel\"\n")
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, `// The application's packaged resources (rt/config reads
// application.properties and its siblings from them).
//
//go:embed all:jago_resources
var jagoResources embed.FS

// jagoProvisional is set when the build honoured risky decisions
// without accepted evidence (jago build -provisional).
const jagoProvisional = %v

// jagoIdentity is the build identity (REGION.md, "Inputs").
const jagoIdentity = %q

// jagoTh is the logical thread that builds the beans.
var jagoTh *java.Thread

// jagoContainer holds the beans once built.
var jagoContainer *wiring.Container

// jagoEnv is the configuration environment.
var jagoEnv *config.Environment

// Main runs the service: configuration, region checks, wiring, the
// web application. It exits with status 1, naming the key or bean,
// when the configuration lies outside the supported region.
func Main() { os.Exit(jagoRun(os.Args[1:])) }

func jagoRefuse(format string, args ...any) int {
	fmt.Fprintf(os.Stderr, "jago: refusing to start: "+format+"\n", args...)
	return 1
}

// jagoRunQuestions are the --jago. questions jagoRun answers itself
// (its switch below); jagoProbe passes them through and refuses any
// other.
var jagoRunQuestions = map[string]bool{"--jago.identity": true, "--jago.beans": true}

func jagoRun(args []string) (status int) {
	if jagoProbe(args) {
		return 0
	}
	printBeans := false
	var springArgs []string
	for _, arg := range args {
		switch arg {
		case "--jago.identity":
			fmt.Println(jagoIdentity)
			return 0
		case "--jago.beans":
			printBeans = true
			continue
		}
		springArgs = append(springArgs, arg)
	}
	// A service is stopped, not run to exit: System.out is written
	// through at once, as the JVM's is.
	java.StandardOutImmediate()
	res, err := fs.Sub(jagoResources, "jago_resources")
	if err != nil {
		return jagoRefuse("%%v", err)
	}
	env, err := config.Load(&config.Args{Dir: ".", Classpath: res, Environ: os.Environ(), Args: springArgs, ApplicationVersion: %q})
	if err != nil {
		return jagoRefuse("%%v", err)
	}
	jagoEnv = env
	// rt/jdbc's bean descriptors of the application's classes, before
	// any bean is built.
	jagoRegisterBeans()
	defer func() {
		// rt/config panics with Boot's error on a read Boot throws on.
		if r := recover(); r != nil {
			if err, ok := r.(error); ok {
				status = jagoRefuse("%%v", err)
				return
			}
			panic(r)
		}
	}()
	th := java.NewThread(context.Background(), "main")
	defer java.Bind(th)()
	jagoTh = th
	if jagoProvisional {
		fmt.Fprintln(os.Stderr, "jago: PROVISIONAL BUILD: risky decisions are honoured without accepted oracle evidence")
	}
	ctx := &wiring.Context{Env: env, WebApplication: %q, Conditions: jagoConditions(), Gates: jagoGates()}
	traces, err := ctx.Evaluate(jagoCandidates)
	if err != nil {
		return jagoRefuse("%%v", err)
	}
	if err := jagoCheckRegion(env, traces); err != nil {
		return jagoRefuse("%%v", err)
	}
	if err := jagolog.Configure(&jagolog.Config{Levels: jagoLogLevels(env), Application: jagoGet(env, "spring.application.name")}); err != nil {
		return jagoRefuse("%%v", err)
	}
`, a.Provisional, a.Identity, a.ApplicationVersion, e.webApplication())
	if a.Security != "" {
		fmt.Fprintf(&b, `	// The Spring Security line of the original class path, before any
	// bean is built.
	if err := security.UseVersion(%q); err != nil {
		return jagoRefuse("%%v", err)
	}
`, a.Security)
	}
	b.WriteString(`	k := wiring.NewContainer(ctx, jagoFactories(env))
	jagoContainer = k
	if printBeans {
		// One line per registered bean, sorted by name: name, declared
		// type, the factory that makes it, and the concrete class of the
		// bean Go built, tab-separated (what jago wiringcheck compares
		// with Spring's registry). The application's beans are built as
		// at startup; a pack's bean and a presence-only bean report no
		// concrete class.
		cands := ctx.RegisteredCandidates()
		sort.Slice(cands, func(i, j int) bool { return cands[i].Name < cands[j].Name })
		for _, c := range cands {
			concrete := ""
			if jagoEager[c.Source] {
				obj, err := k.Build(c, "bean "+c.Name)
				switch {
				case err != nil:
					concrete = "(not built: " + strings.ReplaceAll(err.Error(), "\t", " ") + ")"
				case obj != nil:
					if cl, ok := obj.(interface{ Class_() *java.Class }); ok {
						concrete = cl.Class_().GetName()
					}
				}
			}
			fmt.Printf("%s\t%s\t%s\t%s\n", c.Name, strings.ReplaceAll(c.Type, "/", "."), c.Factory(), concrete)
		}
		return 0
	}
	// Application singletons are created eagerly, as Spring creates
	// them, in registration order.
	for _, t := range traces {
		if t.Registered && jagoEager[t.Candidate.Source] {
			if _, err := k.Build(t.Candidate, "bean "+t.Candidate.Name); err != nil {
				return jagoRefuse("%v", err)
			}
			if err := jagoFinish(t.Candidate.Source); err != nil {
				return jagoRefuse("%v", err)
			}
		}
	}
	if err := jagoResolveProxies(k); err != nil {
		return jagoRefuse("%v", err)
	}
	// The pack's default-deny over properties needs the keys as well as
	// the values: a map-shaped key is seen only by enumerating them.
	wcfg, err := web.ConfigFromSource(` + q(a.Boot) + `, &web.PropertySource{Get: env.Get, Keys: env.Keys})
	if err != nil {
		return jagoRefuse("%v", err)
	}
	mapper, types, err := jagoJSON()
	if err != nil {
		return jagoRefuse("%v", err)
	}
	wcfg.JSON, wcfg.Java = mapper, webjava.Java()
	if up, ok := env.Get("jago.upstream.url"); ok && up != "" {
		wcfg.Upstream = up
	}
	// For oracle replay runs: converted handlers name themselves in
	// X-Jago-Handler. Clients see no such header without it.
	switch v, _ := env.Get("jago.served-by-header"); strings.ToLower(v) {
	case "true":
		wcfg.HandlerHeader = true
	case "", "false":
	default:
		return jagoRefuse("jago.served-by-header is %q: it is true or false", v)
	}
	wcfg.ResponseStatus = jagoResponseStatus
`)
	switch {
	case a.Telemetry:
		// The starter's filter is registered at HIGHEST_PRECEDENCE+1, so
		// it runs outside the security chain whatever order they are
		// given here. A property rt/telemetry does not model refuses the
		// start, naming it.
		b.WriteString(`	telemetrySettings, err := telemetry.FromSource(telemetry.Source{Get: env.Get, Sub: env.Sub})
	if err != nil {
		return jagoRefuse("%v", err)
	}
	otel, err := telemetry.Open(telemetrySettings, telemetry.Options{})
	if err != nil {
		return jagoRefuse("%v", err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = otel.Shutdown(c)
	}()
	var filters []webjava.Registered
	if reg, ok := webotel.Telemetry(otel); ok {
		filters = append(filters, reg)
	}
`)
		if a.SecurityChains {
			b.WriteString(`	proxy, err := jagoSecurityProxy(k)
	if err != nil {
		return jagoRefuse("%v", err)
	}
	filters = append(filters, webjava.EveryDispatch(proxy))
`)
		}
		b.WriteString(`	if len(filters) != 0 {
		if wcfg.Filter, err = webjava.HookRegistered(filters...); err != nil {
			return jagoRefuse("%v", err)
		}
	}
`)
	case a.SecurityChains:
		b.WriteString(`	proxy, err := jagoSecurityProxy(k)
	if err != nil {
		return jagoRefuse("%v", err)
	}
	wcfg.Filter = webjava.Hook(proxy)
`)
	}
	b.WriteString(`	mvc, val, err := jagoLoadMVC()
	if err != nil {
		return jagoRefuse("%v", err)
	}
`)
	if len(a.MVC) > 0 {
		// With no MVC dump no HTTP operation converts (emitArgs maps
		// each to a route of the dump), so no request reaches a
		// converter here: a listener-only binary (rt/kafka) proxies
		// every request to Java.
		b.WriteString(`	// The application's message converters, each marked modelled or not
	// (the witness records them; the build refuses facts that do not): a
	// request to a converted operation that an unmodelled one may read or
	// write goes through the proxy to Java (rt/web W42, W46).
	if wcfg.Converters, err = mvc.ConverterPlan(); err != nil {
		return jagoRefuse("%v", err)
	}
`)
	}
	b.WriteString(`	w := &jagoWeb{jdk: webjava.JDK(), types: types, methods: jagoMethods(k), handlers: jagoHandlers(k)}
	w.valArgs = &web.ValidatorArgs{JDK: w.jdk, Getter: jagoGetter, Custom: jagoCustomValidators}
	if w.validators, err = web.BuildValidators(val, w.valArgs); err != nil {
		return jagoRefuse("%v", err)
	}
	if wcfg.Advice, err = w.advice(mvc); err != nil {
		return jagoRefuse("%v", err)
	}
	app, err := web.New(wcfg)
	if err != nil {
		return jagoRefuse("%v", err)
	}
	if err := w.register(app, mvc); err != nil {
		return jagoRefuse("%v", err)
	}
	// Listener containers start once the context is ready and stop
	// before the beans are closed, as Spring's lifecycle orders them.
	stopKafka, err := jagoStartKafka(k, env)
	if err != nil {
		return jagoRefuse("%v", err)
	}
	// The starter's WorkerFactoryStarter starts the workers once the
	// context is ready; they stop before the beans are closed.
	stopTemporal, err := jagoStartTemporal(k, env)
	if err != nil {
		stopKafka()
		return jagoRefuse("%v", err)
	}
	// The listener honours server.port and server.address (rt/web's
	// ListenAddress rejects a port Boot's binder would).
	addr, err := web.ListenAddress(env.Get)
	if err != nil {
		return jagoRefuse("%v", err)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return jagoRefuse("%v", err)
	}
	srv := &http.Server{Handler: app}
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGTERM, os.Interrupt)
	go func() {
		<-done
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	fmt.Fprintf(os.Stderr, "jago: %s listening on %s\n", ` + q(a.Name) + `, ln.Addr())
	// web.Listen keeps each connection's bytes, which the proxy to the
	// Java service forwards as the client sent them.
	if err := srv.Serve(web.Listen(ln)); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "jago:", err)
		stopTemporal()
		stopKafka()
		return 1
	}
	if err := stopTemporal(); err != nil {
		fmt.Fprintln(os.Stderr, "jago:", err)
	}
	if err := stopKafka(); err != nil {
		fmt.Fprintln(os.Stderr, "jago:", err)
	}
	jagoClose(k)
	return 0
}

func jagoGet(env *config.Environment, key string) string {
	v, _ := env.Get(key)
	return v
}

// jagoLogLevels is logging.level.* (Boot's LoggingApplicationListener).
func jagoLogLevels(env *config.Environment) map[string]string {
	out := map[string]string{}
	for k, v := range env.Sub("logging.level") {
		out[k] = v
	}
	return out
}

// jagoResponseStatus reports the @ResponseStatus of an exception's
// class or its nearest annotated superclass.
func jagoResponseStatus(ex any) (int, string, bool) {
	t := java.Caught(ex)
	if t == nil {
		return 0, "", false
	}
	for _, c := range web.ExceptionClassChain(t) {
		if s, ok := jagoStatuses[c]; ok {
			return s.code, s.reason, true
		}
	}
	return 0, "", false
}

type jagoStatus struct {
	code   int
	reason string
}

var _ = sort.Strings
var _ = strings.Cut
`)
	b.WriteString("\n// jagoSkipAdvice are advice beans of self-contained frameworks (J22).\nvar jagoSkipAdvice = map[string]bool{\n")
	for _, c := range a.SkipAdvice {
		fmt.Fprintf(&b, "\t%q: true,\n", c)
	}
	b.WriteString("}\n")
	// @ResponseStatus classes
	b.WriteString("\nvar jagoStatuses = map[string]jagoStatus{\n")
	for _, c := range sortedKeys(a.ResponseStatus) {
		v := a.ResponseStatus[c]
		fmt.Fprintf(&b, "\t%q: {%s, %q},\n", c, v[0], v[1])
	}
	b.WriteString("}\n")
	return b.String()
}

func (e *emitter) webApplication() string {
	if e.a.Wiring.Universe.WebApplication == "" {
		return "SERVLET"
	}
	return e.a.Wiring.Universe.WebApplication
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---- wiring

var tmplRef = regexp.MustCompile(`\$(dep|opt)\(([^)]+)\)|\$env|\$container`)

// goTypeOfBean is the Go type a bean of a Java type has in generated
// code.
func (e *emitter) goTypeOfBean(typ string) string {
	if cs, ok := e.sym.Classes[typ]; ok {
		return cs.GoType
	}
	if mt, ok := e.a.Model.Types[typ]; ok && mt.Go != "" {
		e.useQualifiers(mt.Go)
		return mt.Go
	}
	if b, ok := e.a.Model.Beans[typ]; ok && b.GoType != "" {
		e.useQualifiers(b.GoType)
		return b.GoType
	}
	return "any"
}

var qualRef = regexp.MustCompile(`\b([a-z][a-z0-9]*)\.[A-Z]`)

// useQualifiers records the pack imports a Go expression names.
func (e *emitter) useQualifiers(expr string) {
	for _, m := range qualRef.FindAllStringSubmatch(expr, -1) {
		if _, ok := e.a.Model.Imports[m[1]]; ok {
			e.imports[m[1]] = true
		}
	}
}

func (e *emitter) importBlock(extra ...string) string {
	// By path: the alias, "" for the package's own name.
	byPath := map[string]string{}
	add := func(alias, path string) {
		if alias == path[strings.LastIndexByte(path, '/')+1:] {
			alias = ""
		}
		if old, ok := byPath[path]; ok && old != alias && old != "" {
			return
		}
		byPath[path] = alias
	}
	for q := range e.imports {
		add(q, e.a.Module+"/"+e.a.Model.Imports[q])
	}
	for _, x := range extra {
		alias, quoted := "", x
		if i := strings.IndexByte(x, ' '); i >= 0 {
			alias, quoted = x[:i], x[i+1:]
		}
		path, err := strconv.Unquote(quoted)
		if err != nil {
			continue
		}
		if alias == "" {
			byPath[path] = byPath[path]
			continue
		}
		add(alias, path)
	}
	var lines []string
	for _, path := range sortedKeys(byPath) {
		if alias := byPath[path]; alias != "" {
			lines = append(lines, fmt.Sprintf("\t%s %q", alias, path))
		} else {
			lines = append(lines, fmt.Sprintf("\t%q", path))
		}
	}
	return "import (\n" + strings.Join(lines, "\n") + "\n)\n"
}

func dedupe(in []string) []string {
	var out []string
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// guardLit renders a guard as a Go literal.
func guardLit(g wiring.Guard, asserted map[string]bool) string {
	if g.Kind == wiring.Custom {
		if v, ok := asserted[g.Class]; ok {
			g = wiring.Guard{Kind: wiring.Asserted, Value: v, Why: g.Why + " (asserted by the decisions file)", Source: g.Source, Class: g.Class}
		}
	}
	s := fmt.Sprintf("%#v", g)
	return strings.TrimPrefix(s, "wiring.Guard")
}

func candidateLit(c *wiring.Candidate, asserted map[string]bool, presence bool) string {
	var gs []string
	for _, g := range c.Guards {
		gs = append(gs, guardLit(g, asserted))
	}
	guards := "nil"
	if len(gs) > 0 {
		guards = "[]wiring.Guard{\n\t\t" + strings.Join(gs, ",\n\t\t") + ",\n\t}"
	}
	return fmt.Sprintf("{Name: %q, Type: %q, Types: %#v, Source: %q, Primary: %v, Fallback: %v, Presence: %v, Guards: %s}",
		c.Name, c.Type, c.Types, c.Source, c.Primary, c.Fallback, presence, guards)
}

func (e *emitter) wiring() string {
	a := e.a
	p := a.Wiring
	e.imports = map[string]bool{}
	var b strings.Builder
	// Candidates.
	cands := p.Included
	if a.Single != nil {
		cands = a.Single.Registered
	}
	b.WriteString("// jagoCandidates is the guarded wiring: Spring's candidate bean\n// definitions in registration order, each behind its guards\n// (docs/design/principles.md section 4).")
	if a.Single != nil {
		fmt.Fprintf(&b, " The region is narrowed to the\n// reference configuration %q: the guards were evaluated at build time\n// and only the beans it registers remain, unconditionally; the keys\n// they consulted are checked at startup (jagoCheckRegion).", a.Single.Config)
	}
	b.WriteString("\nvar jagoCandidates = []*wiring.Candidate{\n")
	for _, c := range cands {
		presence := p.Impl[c] == nil
		if a.Single != nil {
			cc := *c
			cc.Guards = nil
			fmt.Fprintf(&b, "\t%s,\n", candidateLit(&cc, nil, presence))
			continue
		}
		fmt.Fprintf(&b, "\t%s,\n", candidateLit(c, a.Asserted, presence))
	}
	b.WriteString("}\n\n")
	b.WriteString("// jagoCandidate is each candidate by its source.\nvar jagoCandidate = func() map[string]*wiring.Candidate {\n\tm := map[string]*wiring.Candidate{}\n\tfor _, c := range jagoCandidates {\n\t\tif m[c.Source] == nil {\n\t\t\tm[c.Source] = c\n\t\t}\n\t}\n\treturn m\n}()\n\n")
	// Gates.
	b.WriteString("func jagoGates() map[string]*wiring.Gate {\n\treturn map[string]*wiring.Gate{\n")
	if a.Single == nil {
		for _, name := range sortedKeys(p.Gates) {
			g := p.Gates[name]
			var gs []string
			for _, x := range g.Guards {
				gs = append(gs, guardLit(x, a.Asserted))
			}
			guards := "nil"
			if len(gs) > 0 {
				guards = "[]wiring.Guard{" + strings.Join(gs, ", ") + "}"
			}
			fmt.Fprintf(&b, "\t\t%q: {Importers: %#v, Guards: %s},\n", name, g.Importers, guards)
		}
	}
	b.WriteString("\t}\n}\n\n")
	// Conditions.
	b.WriteString("// jagoConditions are the Go implementations of the condition classes\n// the guards name.\nfunc jagoConditions() map[string]wiring.CustomCondition {\n\tm := wiring.Builtin()\n")
	if a.Single == nil {
		for _, class := range sortedKeys(a.Model.Conditions) {
			if !e.usesCondition(class) {
				continue
			}
			expr := a.Model.Conditions[class]
			e.useQualifiers(expr)
			fmt.Fprintf(&b, "\tm[%q] = %s\n", class, expr)
		}
	}
	b.WriteString("\treturn m\n}\n\n")
	// Eager application singletons.
	b.WriteString("// jagoEager are the candidates Go builds at startup, as Spring\n// instantiates non-lazy singletons.\nvar jagoEager = map[string]bool{\n")
	for _, c := range cands {
		if impl := p.Impl[c]; impl != nil && impl.Kind != ImplPack {
			fmt.Fprintf(&b, "\t%q: true,\n", c.Source)
		}
	}
	b.WriteString("}\n\n")
	e.regionCheck(&b)
	e.factories(&b)
	e.closeBeans(&b)
	e.securityProxy(&b)
	head := "// Code generated by jago; DO NOT EDIT.\n\npackage app\n\n" + e.importBlock(
		q(a.Module+"/rt/config"), q(a.Module+"/rt/java"), q(a.Module+"/rt/web"), q(a.Module+"/rt/wiring"), `"fmt"`, `"strconv"`, `"strings"`, `"os"`, `"sort"`)
	return head + "\nvar _, _, _, _ = strconv.Itoa, strings.Cut, os.Exit, sort.Strings\nvar _ = fmt.Sprint\nvar _ = java.Any[int]\n\n" + b.String()
}

func (e *emitter) usesCondition(class string) bool {
	visit := func(gs []wiring.Guard) bool {
		for _, g := range gs {
			if g.Kind == wiring.Custom && g.Class == class {
				return true
			}
		}
		return false
	}
	for _, c := range e.a.Wiring.Included {
		if visit(c.Guards) {
			return true
		}
	}
	for _, g := range e.a.Wiring.Gates {
		if visit(g.Guards) {
			return true
		}
	}
	return false
}

// regionCheck emits the startup checks of the supported region: keys
// the decisions file constrains, the single point's keys, and inactive
// beans that would register.
func (e *emitter) regionCheck(b *strings.Builder) {
	a := e.a
	b.WriteString("// jagoCheckRegion refuses a configuration outside the supported\n// region, naming the key or bean and what is allowed.\nfunc jagoCheckRegion(env *config.Environment, traces []wiring.Trace) error {\n")
	b.WriteString("\tcheck := func(key string, allowed []string) error {\n\t\tv, ok := env.Get(key)\n\t\tif !ok {\n\t\t\tv = \"(unset)\"\n\t\t}\n\t\tfor _, x := range allowed {\n\t\t\tif x == v || (x == \"(any other value)\") {\n\t\t\t\treturn nil\n\t\t\t}\n\t\t}\n\t\treturn fmt.Errorf(\"configuration key %s is %q, outside the supported region; allowed: %s\", key, v, strings.Join(allowed, \", \"))\n\t}\n\t_ = check\n")
	for _, k := range sortedKeys(a.Constrained) {
		fmt.Fprintf(b, "\tif err := check(%q, %#v); err != nil {\n\t\treturn err\n\t}\n", k, a.Constrained[k])
	}
	if a.Single != nil {
		for _, k := range a.Single.Keys {
			v := a.Single.Value[k]
			if a.Single.Unset[k] {
				v = "(unset)"
			}
			fmt.Fprintf(b, "\tif err := check(%q, []string{%q}); err != nil {\n\t\treturn fmt.Errorf(\"%%w (the region is narrowed to reference configuration %s)\", err)\n\t}\n", k, v, a.Single.Config)
		}
	}
	if a.JPA {
		b.WriteString("\t// The JPA provider must not manage the schema: its mapping\n\t// annotations are modelled as consumed by nobody (DECISIONS.md G4).\n\tif v, ok := env.Get(\"spring.jpa.hibernate.ddl-auto\"); ok && v != \"none\" && v != \"validate\" {\n\t\treturn fmt.Errorf(\"configuration key spring.jpa.hibernate.ddl-auto is %q, outside the supported region; allowed: (unset), none, validate\", v)\n\t}\n\tif v, ok := env.Get(\"spring.jpa.generate-ddl\"); ok && strings.EqualFold(v, \"true\") {\n\t\treturn fmt.Errorf(\"configuration key spring.jpa.generate-ddl is %q, outside the supported region; allowed: (unset), false\", v)\n\t}\n")
	}
	b.WriteString("\tfor _, t := range traces {\n\t\tif why, ok := jagoInactive[t.Candidate.Source]; ok && t.Registered {\n\t\t\treturn fmt.Errorf(\"bean %s (%s) would be registered; no reference configuration registers it, so its code is not part of this binary%s\", t.Candidate.Name, strings.ReplaceAll(t.Candidate.Source, \"/\", \".\"), why)\n\t\t}\n\t}\n\treturn nil\n}\n\n")
	b.WriteString("// jagoInactive are bean sources no reference configuration registers,\n// each with the keys that select it and the values the region allows.\nvar jagoInactive = map[string]string{\n")
	for _, s := range sortedKeys(a.Wiring.Inactive) {
		fmt.Fprintf(b, "\t%q: %q,\n", s, a.InactiveWhy[s])
	}
	b.WriteString("}\n\n")
}

// injectionExpr renders the Go expression for one injection, of the
// Go type goType.
func (e *emitter) injectionExpr(in Injection, goType string) string {
	switch in.Kind {
	case InjectValue:
		return fmt.Sprintf("jagoValue[%s](env, %q)", goType, in.Placeholder)
	case InjectDerived:
		return fmt.Sprintf("jagoDep[%s](k, %q, \"\", \"\", false).%s()", e.goTypeOfBean(in.Type), in.Type, in.Derive)
	case InjectAll:
		return fmt.Sprintf("java.As[%s](jagoAll(k, %q))", goType, in.Type)
	case InjectOptional:
		if strings.HasPrefix(in.Descriptor, "Ljava/util/Optional;") {
			return fmt.Sprintf("java.As[%s](jagoOptional(k, %q, %q, %q))", goType, in.Type, in.Name, in.Qualifier)
		}
		return fmt.Sprintf("jagoDep[%s](k, %q, %q, %q, true)", goType, in.Type, in.Name, in.Qualifier)
	}
	return fmt.Sprintf("jagoDep[%s](k, %q, %q, %q, false)", goType, in.Type, in.Name, in.Qualifier)
}

func (e *emitter) factories(b *strings.Builder) {
	a := e.a
	p := a.Wiring
	b.WriteString(`// jagoDep resolves a bean for an injection point, as Spring does: by
// type, then primary, then by name.
func jagoDep[T any](k *wiring.Container, typ, name, qualifier string, optional bool) T {
	v, err := k.Get(typ, name, qualifier, optional)
	if err != nil {
		panic(jagoWiringError{err})
	}
	return java.As[T](v)
}

// jagoPending are the @Autowired and lifecycle methods of configuration
// classes still to run, by source; jagoFinish runs them once, before any
// of the class's bean methods and after it is registered.
var jagoPending = map[string]func() error{}
var jagoFinishing = map[string]bool{}

func jagoFinish(source string) error {
	f := jagoPending[source]
	if f == nil || jagoFinishing[source] {
		return nil
	}
	jagoFinishing[source] = true
	defer delete(jagoFinishing, source)
	delete(jagoPending, source)
	return f()
}

// jagoAll is an injected List<T>: every registered bean of the type.
func jagoAll(k *wiring.Container, typ string) any {
	vs, err := k.All(typ)
	if err != nil {
		panic(jagoWiringError{err})
	}
	l := java.NewArrayList()
	for _, v := range vs {
		l.Add(v)
	}
	return l
}

// jagoOptional is an injected Optional<T>.
func jagoOptional(k *wiring.Container, typ, name, qualifier string) any {
	v, err := k.Get(typ, name, qualifier, true)
	if err != nil {
		panic(jagoWiringError{err})
	}
	return java.OptionalOfNullable(v)
}

type jagoWiringError struct{ err error }

// jagoRecover turns a failure while building a bean into an error:
// a wiring error, an error a pack raised by name, or a Java exception.
func jagoRecover(name string, err *error) {
	r := recover()
	if r == nil {
		return
	}
	switch x := r.(type) {
	case jagoWiringError:
		*err = x.err
	case error:
		*err = fmt.Errorf("creating bean %s: %w", name, x)
	default:
		if t := java.Caught(r); t != nil {
			*err = fmt.Errorf("creating bean %s: %s", name, t.ToString())
			return
		}
		panic(r)
	}
}

// jagoValue is @Value("${...}"): the placeholders resolved through the
// environment and the text converted to the injected type.
func jagoValue[T any](env *config.Environment, expr string) T {
	var text string
	var err error
	if sp, ok := web.ResolveSpEL(env, expr); ok {
		// A SpEL expression the pack supports (the generator refuses
		// every other before this function is emitted).
		text = sp
	} else {
		text, err = jagoResolve(env, expr)
		if err != nil {
			panic(jagoWiringError{err})
		}
	}
	var z T
	var v any
	switch any(z).(type) {
	case string:
		v = text
	case int32, *int32:
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 32)
		if err != nil {
			panic(jagoWiringError{fmt.Errorf("@Value(%q): %q is not an int", expr, text)})
		}
		v = java.BoxInt(int32(n))
		if _, ok := any(z).(int32); ok {
			v = int32(n)
		}
	case int64, *int64:
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			panic(jagoWiringError{fmt.Errorf("@Value(%q): %q is not a long", expr, text)})
		}
		v = java.BoxLong(n)
		if _, ok := any(z).(int64); ok {
			v = n
		}
	case bool, *bool:
		var bv bool
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "true", "on", "yes", "1":
			bv = true
		case "false", "off", "no", "0":
		default:
			panic(jagoWiringError{fmt.Errorf("@Value(%q): %q is not a boolean", expr, text)})
		}
		v = java.BoxBool(bv)
		if _, ok := any(z).(bool); ok {
			v = bv
		}
	default:
		panic(jagoWiringError{fmt.Errorf("@Value(%q): conversion to %T is not implemented", expr, z)})
	}
	return v.(T)
}

// jagoResolve resolves ${key:default} placeholders, nested, as
// Spring's PropertySourcesPlaceholderConfigurer does with its defaults.
func jagoResolve(env *config.Environment, s string) (string, error) {
	var out strings.Builder
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			out.WriteString(s)
			return out.String(), nil
		}
		out.WriteString(s[:i])
		depth, j := 0, i+2
		for ; j < len(s); j++ {
			if strings.HasPrefix(s[j:], "${") {
				depth++
				j++
				continue
			}
			if s[j] == '}' {
				if depth == 0 {
					break
				}
				depth--
			}
		}
		if j >= len(s) {
			return "", fmt.Errorf("unterminated placeholder in %q", s)
		}
		inner := s[i+2 : j]
		key, def, hasDef := inner, "", false
		if k := jagoTopColon(inner); k >= 0 {
			key, def, hasDef = inner[:k], inner[k+1:], true
		}
		key, err := jagoResolve(env, key)
		if err != nil {
			return "", err
		}
		v, ok := env.Get(key)
		if !ok {
			if !hasDef {
				return "", fmt.Errorf("Could not resolve placeholder '%s' in value \"%s\"", key, s)
			}
			if v, err = jagoResolve(env, def); err != nil {
				return "", err
			}
		}
		out.WriteString(v)
		s = s[j+1:]
	}
}

func jagoTopColon(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "${"):
			depth++
			i++
		case s[i] == '}':
			depth--
		case s[i] == ':' && depth == 0:
			return i
		}
	}
	return -1
}

`)
	b.WriteString("// jagoFactories build the candidates Go implements.\nfunc jagoFactories(env *config.Environment) map[string]wiring.Factory {\n\t_ = env\n\treturn map[string]wiring.Factory{\n")
	cands := p.Included
	if a.Single != nil {
		cands = a.Single.Registered
	}
	done := map[string]bool{}
	for _, c := range cands {
		impl := p.Impl[c]
		if impl == nil || done[c.Source] {
			continue
		}
		done[c.Source] = true
		fmt.Fprintf(b, "\t\t%q: func(k *wiring.Container) (bean any, err error) {\n\t\t\tdefer jagoRecover(%q, &err)\n", c.Source, c.Name)
		switch impl.Kind {
		case ImplComponent:
			e.componentFactory(b, impl)
		case ImplBeanMethod:
			e.beanMethodFactory(b, impl)
		case ImplPack:
			e.packFactory(b, impl)
		}
		b.WriteString("\t\t},\n")
	}
	b.WriteString("\t}\n}\n\n")
}

func (e *emitter) params(key string, m translate.MethodSymbol, ins []Injection, b *strings.Builder) []string {
	var args []string
	for i, in := range ins {
		goType := "any"
		if i < len(m.Params) {
			goType = m.Params[i]
		}
		e.useQualifiers(goType)
		v := fmt.Sprintf("a%d", i)
		fmt.Fprintf(b, "\t\t\t%s := %s\n", v, e.injectionExpr(in, goType))
		args = append(args, v)
	}
	return args
}

func (e *emitter) componentFactory(b *strings.Builder, impl *BeanImpl) {
	ctorKey, m, ok := e.method(impl.Class, impl.Method.Name+impl.Method.Descriptor)
	if !ok || m.Stub {
		e.fail("%s: constructor %s%s was not translated", dotted(impl.Class), impl.Method.Name, impl.Method.Descriptor)
		return
	}
	args := e.params(ctorKey, m, impl.Injections, b)
	fmt.Fprintf(b, "\t\t\tobj := %s\n", call("", m, "jagoTh", args))
	for _, f := range impl.Fields {
		name, ok := e.fieldName(f.Class, f.Field)
		if !ok {
			e.fail("%s: injected field %s has no Go field in the translation", dotted(f.Class), f.Field)
			continue
		}
		goType := e.fieldGoType(f.Class, name)
		recv := "obj"
		if f.Class != impl.Class {
			recv = "obj.As_" + strings.TrimPrefix(e.sym.Classes[f.Class].GoType, "*") + "()"
		}
		fmt.Fprintf(b, "\t\t\t%s.%s = %s\n", recv, name, e.injectionExpr(f.Injection, goType))
	}
	if impl.Deferred() {
		// A configuration class's @Autowired methods and lifecycle
		// methods run once it is registered (DECISIONS.md G8).
		fmt.Fprintf(b, "\t\t\tjagoPending[%q] = func() (err error) {\n\t\t\t\tdefer jagoRecover(%q, &err)\n", impl.Candidate.Source, impl.Candidate.Name)
	}
	for _, mi := range impl.Methods {
		key, ms, ok := e.method(mi.Class, mi.Method.Name+mi.Method.Descriptor)
		if !ok || ms.Stub {
			e.fail("%s: @Autowired method %s was not translated", dotted(mi.Class), mi.Method.Name)
			continue
		}
		var args []string
		for i, in := range mi.Injections {
			goType := "any"
			if i < len(ms.Params) {
				goType = ms.Params[i]
			}
			e.useQualifiers(goType)
			args = append(args, e.injectionExpr(in, goType))
		}
		_ = key
		fmt.Fprintf(b, "\t\t\t%s\n", call("obj", ms, "jagoTh", args))
	}
	for _, pc := range impl.PostConstruct {
		cls, nd, _ := strings.Cut(pc, ".")
		_, ms, ok := e.method(cls, nd)
		if !ok || ms.Stub {
			e.fail("%s: lifecycle method %s was not translated", dotted(cls), nd)
			continue
		}
		fmt.Fprintf(b, "\t\t\t%s\n", call("obj", ms, "jagoTh", nil))
	}
	if impl.Deferred() {
		b.WriteString("\t\t\t\treturn nil\n\t\t\t}\n")
	}
	b.WriteString("\t\t\treturn obj, nil\n")
}

// fieldGoType reads the Go type of a struct field from the
// translation.
func (e *emitter) fieldGoType(class, field string) string {
	cs := e.sym.Classes[class]
	typ := strings.TrimPrefix(cs.GoType, "*")
	fset := token.NewFileSet()
	src := e.a.Translation.Files[cs.File]
	f, err := parser.ParseFile(fset, cs.File, src, 0)
	if err != nil {
		return "any"
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, s := range g.Specs {
			ts := s.(*ast.TypeSpec)
			st, ok := ts.Type.(*ast.StructType)
			if !ok || ts.Name.Name != typ {
				continue
			}
			for _, fl := range st.Fields.List {
				for _, nm := range fl.Names {
					if nm.Name == field {
						var buf bytes.Buffer
						start, end := fset.Position(fl.Type.Pos()).Offset, fset.Position(fl.Type.End()).Offset
						buf.Write(src[start:end])
						t := buf.String()
						e.useQualifiers(t)
						return t
					}
				}
			}
		}
	}
	return "any"
}

func dotted(s string) string { return strings.ReplaceAll(s, "/", ".") }

func (e *emitter) beanMethodFactory(b *strings.Builder, impl *BeanImpl) {
	key, m, ok := e.method(impl.Class, impl.Method.Name+impl.Method.Descriptor)
	if !ok || m.Stub {
		e.fail("%s: bean method %s was not translated", dotted(impl.Class), impl.Method.Name)
		return
	}
	recv := ""
	if impl.Config != nil {
		cs := e.sym.Classes[impl.Class]
		fmt.Fprintf(b, "\t\t\tcfgBean, err := k.Build(jagoCandidate[%q], %q)\n\t\t\tif err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n\t\t\tif err := jagoFinish(%q); err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n\t\t\tcfg := java.As[%s](cfgBean)\n", impl.Config.Source, "configuration class "+impl.Config.Name, impl.Config.Source, cs.GoType)
		recv = "cfg"
	}
	args := e.params(key, m, impl.Injections, b)
	e.useQualifiers(m.Result)
	fmt.Fprintf(b, "\t\t\treturn %s, nil\n", toAny(m.Result, call(recv, m, "jagoTh", args)))
}

func (e *emitter) packFactory(b *strings.Builder, impl *BeanImpl) {
	bean := impl.Pack
	expr := tmplRef.ReplaceAllStringFunc(bean.Go, func(s string) string {
		switch s {
		case "$env":
			return "env"
		case "$container":
			return "k"
		}
		m := tmplRef.FindStringSubmatch(s)
		typ := strings.ReplaceAll(m[2], ".", "/")
		if m[1] == "opt" {
			return fmt.Sprintf("jagoOpt(k, %q)", typ)
		}
		return fmt.Sprintf("jagoDep[%s](k, %q, \"\", \"\", false)", e.goTypeOfBean(typ), typ)
	})
	e.useQualifiers(expr)
	if bean.Fallible {
		fmt.Fprintf(b, "\t\t\tv, err := %s\n\t\t\tif err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n\t\t\treturn v, nil\n", expr)
		return
	}
	fmt.Fprintf(b, "\t\t\treturn %s, nil\n", expr)
}

func (e *emitter) closeBeans(b *strings.Builder) {
	b.WriteString(`// jagoOpt is an optional bean as a pack constructor takes it: nil
// when absent.
func jagoOpt(k *wiring.Container, typ string) any {
	v, err := k.Get(typ, "", "", true)
	if err != nil {
		panic(jagoWiringError{err})
	}
	return v
}

// jagoClose calls the close methods of the pack beans built, in the
// reverse of the order they were built.
func jagoClose(k *wiring.Container) {
	for i := len(k.Order) - 1; i >= 0; i-- {
		c := k.Order[i]
		v, err := k.Build(c, c.Name)
		if err != nil {
			continue
		}
		_ = v
		switch c.Source {
`)
	for _, c := range e.a.Wiring.Included {
		impl := e.a.Wiring.Impl[c]
		if impl == nil || impl.Kind != ImplPack || impl.Pack.Close == "" {
			continue
		}
		e.useQualifiers(impl.Pack.GoType)
		fmt.Fprintf(b, "\t\tcase %q:\n\t\t\tjava.As[%s](v).%s()\n", c.Source, impl.Pack.GoType, impl.Pack.Close)
	}
	b.WriteString("\t\t}\n\t}\n}\n\n")
}

func (e *emitter) securityProxy(b *strings.Builder) {
	if !e.a.SecurityChains {
		return
	}
	e.imports["security"] = true
	b.WriteString(`// jagoSecurityProxy is springSecurityFilterChain: the SecurityFilterChain
// beans in registration order (rt/security, "For the generator").
func jagoSecurityProxy(k *wiring.Container) (proxy *security.FilterChainProxy, err error) {
	defer jagoRecover("springSecurityFilterChain", &err)
	beans, err := k.All(` + q(TypeSecurityFilterChain) + `)
	if err != nil {
		return nil, err
	}
	var chains []security.SecurityFilterChain
	for _, v := range beans {
		chains = append(chains, java.As[security.SecurityFilterChain](v))
	}
	return security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: chains, SpringChains: jagoSpringChains})
}

// jagoSpringChains are the filters of each chain of the application's
// FilterChainProxy as the witness recorded them under the reference
// configuration: the proxy refuses to start unless every chain built
// here has exactly those (rt/security S32).
`)
	b.WriteString("var jagoSpringChains = [][]string{\n")
	for _, chain := range e.a.SpringChains {
		b.WriteString("\t{")
		for i, f := range chain {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(q(f))
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n\n")
}

// ---- proxies

var propagation = map[string]string{
	"REQUIRED": "PropagationRequired", "SUPPORTS": "PropagationSupports", "MANDATORY": "PropagationMandatory",
	"REQUIRES_NEW": "PropagationRequiresNew", "NOT_SUPPORTED": "PropagationNotSupported", "NEVER": "PropagationNever", "NESTED": "PropagationNested",
}

var isolation = map[string]string{
	"DEFAULT": "IsolationDefault", "READ_UNCOMMITTED": "IsolationReadUncommitted", "READ_COMMITTED": "IsolationReadCommitted",
	"REPEATABLE_READ": "IsolationRepeatableRead", "SERIALIZABLE": "IsolationSerializable",
}

// TxLiteral is the Go literal of a method's transaction attributes: the
// rt/tx.Attributes the generated proxy runs the method under.
func TxLiteral(t *TxAttributes) string {
	var b strings.Builder
	fmt.Fprintf(&b, "&tx.Attributes{Method: %q", t.Method)
	if t.Propagation != "" && t.Propagation != "REQUIRED" {
		fmt.Fprintf(&b, ", Propagation: tx.%s", propagation[t.Propagation])
	}
	if t.Isolation != "" && t.Isolation != "DEFAULT" {
		fmt.Fprintf(&b, ", Isolation: tx.%s", isolation[t.Isolation])
	}
	if t.Timeout > 0 {
		fmt.Fprintf(&b, ", Timeout: %d", t.Timeout)
	}
	if t.ReadOnly {
		b.WriteString(", ReadOnly: true")
	}
	for _, r := range []struct {
		name string
		v    []string
	}{{"RollbackFor", t.RollbackFor}, {"RollbackForClassName", t.RollbackForClassName}, {"NoRollbackFor", t.NoRollbackFor}, {"NoRollbackForClassName", t.NoRollbackForClassName}} {
		if len(r.v) > 0 {
			fmt.Fprintf(&b, ", %s: %#v", r.name, r.v)
		}
	}
	b.WriteString("}")
	return b.String()
}

func (e *emitter) proxies() string {
	a := e.a
	e.imports = map[string]bool{}
	var b strings.Builder
	var resolve strings.Builder
	resolve.WriteString("// jagoResolveProxies compiles the method rules and finds the\n// transaction manager once the beans exist.\nfunc jagoResolveProxies(k *wiring.Container) error {\n\t_ = k\n")
	txManager := false
	for i, adv := range a.Advised {
		owner, nd, _ := strings.Cut(adv.Key, ".")
		_, m, ok := e.method(owner, nd)
		if !ok || m.Stub {
			e.fail("%s: advised method %s was not translated", dotted(owner), nd)
			continue
		}
		cs := e.sym.Classes[owner]
		var params, args []string
		params = append(params, "th *java.Thread")
		for j, t := range m.Params {
			e.useQualifiers(t)
			params = append(params, fmt.Sprintf("p%d %s", j, t))
			args = append(args, fmt.Sprintf("p%d", j))
		}
		e.useQualifiers(m.Result)
		inner := call("this", m, "th", args)
		body, before := "", ""
		if adv.Tx != nil {
			e.imports["tx"] = true
			txManager = true
			t := adv.Tx
			fmt.Fprintf(&b, "var jagoTx%d = %s\n\n", i, TxLiteral(t))
			if m.Result == "" {
				body = fmt.Sprintf("tx.Run(th, jagoTxManager, jagoTx%d, func() any {\n\t\t%s\n\t\treturn nil\n\t})", i, inner)
			} else {
				body = fmt.Sprintf("java.As[%s](tx.Run(th, jagoTxManager, jagoTx%d, func() any {\n\t\treturn %s\n\t}))", m.Result, i, toAny(m.Result, inner))
			}
		} else {
			body = inner
		}
		if adv.Security != nil {
			e.imports["security"] = true
			s := adv.Security
			fmt.Fprintf(&b, "var jagoRule%d *security.MethodRule\n\n", i)
			fmt.Fprintf(&resolve, "\tif r, err := security.NewMethodRule(&security.MethodRuleArgs{Method: %q, PreAuthorize: %q, PostAuthorize: %q, Secured: %#v, RolesAllowed: %#v, PermitAll: %v, DenyAll: %v}); err != nil {\n\t\treturn err\n\t} else {\n\t\tjagoRule%d = r\n\t}\n",
				s.Method, s.PreAuthorize, s.PostAuthorize, s.Secured, s.RolesAllowed, s.PermitAll, s.DenyAll, i)
			var cases strings.Builder
			for _, path := range s.BeforePaths {
				expr, ok := e.securityPath(s, m, path)
				if !ok {
					e.fail("%s: the security expression's variable %s cannot be resolved", s.Method, path)
					continue
				}
				fmt.Fprintf(&cases, "\t\tcase %q:\n\t\t\treturn %s\n", path, expr)
			}
			before = fmt.Sprintf("jagoRule%d.Before(th, func(path string) any {\n\t\tswitch path {\n%s\t\t}\n\t\tpanic(java.NewIllegalStateException(\"no variable \" + path))\n\t})\n\t", i, cases.String())
			if s.PostAuthorize != "" {
				e.fail("%s: @PostAuthorize is not generated", s.Method)
			}
		}
		ret := ""
		if m.Result != "" {
			ret = " " + m.Result
			body = "return " + body
		}
		fmt.Fprintf(&b, "// %s__proxy is Spring's proxy around %s.\nfunc (this %s) %s__proxy(%s)%s {\n\t%s%s\n}\n\n",
			m.GoName, dotted(owner)+"."+strings.SplitN(nd, "(", 2)[0], cs.GoType, m.GoName, strings.Join(params, ", "), ret, before, body)
	}
	if txManager {
		e.imports["tx"] = true
		b.WriteString("// jagoTxManager is the transaction manager the proxies use: with one\n// transaction manager, that one.\nvar jagoTxManager *tx.Manager\n\n")
		fmt.Fprintf(&resolve, "\tif v, err := k.Get(%q, \"\", \"\", false); err != nil {\n\t\treturn err\n\t} else {\n\t\tjagoTxManager = java.As[*tx.Manager](v)\n\t}\n", TypePlatformTransactionManager)
	}
	resolve.WriteString("\treturn nil\n}\n")
	head := "// Code generated by jago; DO NOT EDIT.\n\npackage app\n\n" + e.importBlock(q(a.Module+"/rt/java"), q(a.Module+"/rt/wiring"))
	return head + "\nvar _ = java.Any[int]\n\n" + b.String() + resolve.String()
}

// securityPath renders the read of one variable a security expression
// uses: @bean.property (a bean's field or getter) or #param and
// #param.property.
func (e *emitter) securityPath(s *SecurityRule, m translate.MethodSymbol, path string) (string, bool) {
	if rest, ok := strings.CutPrefix(path, "@"); ok {
		bean, prop, _ := strings.Cut(rest, ".")
		class := s.BeanClasses[bean]
		cs, ok := e.sym.Classes[class]
		if !ok || prop == "" || strings.Contains(prop, ".") {
			return "", false
		}
		expr, goType, ok := e.getter(class, prop)
		if !ok {
			return "", false
		}
		return toAny(goType, strings.ReplaceAll(expr, "$o", "jagoBeanByName["+cs.GoType+"]("+q(bean)+")")), true
	}
	if rest, ok := strings.CutPrefix(path, "#"); ok {
		name, prop, _ := strings.Cut(rest, ".")
		for i, n := range s.ParamNames {
			if n != name || i >= len(m.Params) {
				continue
			}
			v := fmt.Sprintf("p%d", i)
			if prop == "" {
				return toAny(m.Params[i], v), true
			}
			class := strings.TrimPrefix(m.Params[i], "*")
			for k, cs := range e.sym.Classes {
				if cs.GoType == m.Params[i] {
					class = k
				}
			}
			expr, goType, ok := e.getter(class, prop)
			if !ok || strings.Contains(prop, ".") {
				return "", false
			}
			return toAny(goType, strings.ReplaceAll(expr, "$o", v)), true
		}
	}
	return "", false
}

// ---- routes

func (e *emitter) routes() string {
	a := e.a
	e.imports = map[string]bool{}
	var b strings.Builder
	b.WriteString("// jagoMethods are the converted handler methods, called on their\n// controller beans with the arguments rt/web bound.\nfunc jagoMethods(k *wiring.Container) map[string]jagoMethod {\n\tm := map[string]jagoMethod{}\n")
	for _, key := range sortedKeys(a.Handlers) {
		sk := a.Handlers[key]
		owner, nd, _ := strings.Cut(sk, ".")
		_, m, ok := e.method(owner, nd)
		if !ok || m.Stub {
			e.fail("handler %s was not translated", key)
			continue
		}
		cs := e.sym.Classes[owner]
		var args []string
		for i, t := range m.Params {
			e.useQualifiers(t)
			args = append(args, asType(t, fmt.Sprintf("a[%d]", i)))
		}
		e.useQualifiers(m.Result)
		name := m.GoName
		if e.advised(sk) {
			// Spring calls the handler through its proxy.
			m.GoName, m.Thread = name+"__proxy", true
		}
		fmt.Fprintf(&b, "\t{\n\t\tctrl := jagoBean[%s](k, %q)\n\t\tm[%q] = func(c *web.Ctx, a []any) any {\n\t\t\tc.ServedBy(%q)\n\t\t\tth := c.Thread.(*java.Thread)\n\t\t\t_ = th\n", cs.GoType, owner, key, key)
		if m.Result == "" {
			fmt.Fprintf(&b, "\t\t\t%s\n\t\t\treturn nil\n", call("ctrl", m, "th", args))
		} else {
			fmt.Fprintf(&b, "\t\t\treturn %s\n", toAny(m.Result, call("ctrl", m, "th", args)))
		}
		b.WriteString("\t\t}\n\t}\n")
	}
	b.WriteString("\treturn m\n}\n\n")
	b.WriteString("// jagoHandlers are the converted @ExceptionHandler methods.\nfunc jagoHandlers(k *wiring.Container) map[string]jagoHandler {\n\tm := map[string]jagoHandler{}\n")
	for _, key := range sortedKeys(a.ExceptionHandlers) {
		sk := a.ExceptionHandlers[key]
		owner, nd, _ := strings.Cut(sk, ".")
		_, m, ok := e.method(owner, nd)
		if !ok || m.Stub {
			e.fail("exception handler %s was not translated", key)
			continue
		}
		cs := e.sym.Classes[owner]
		params, _ := classfile.SplitDescriptor(nd[strings.IndexByte(nd, '('):])
		var args []string
		for i, t := range m.Params {
			e.useQualifiers(t)
			desc := ""
			if i < len(params) {
				desc = params[i]
			}
			switch desc {
			case "Ljakarta/servlet/http/HttpServletRequest;":
				args = append(args, asType(t, "webjava.Request(c)"))
			case "Ljakarta/servlet/http/HttpServletResponse;":
				args = append(args, asType(t, "webjava.Response(c)"))
			default:
				if e.isThrowable(desc) {
					args = append(args, asType(t, "webjava.Throwable(ex)"))
				} else {
					e.fail("exception handler %s: a parameter of type %s is not bound", key, desc)
				}
			}
		}
		e.useQualifiers(m.Result)
		fmt.Fprintf(&b, "\t{\n\t\tbean := jagoBean[%s](k, %q)\n\t\tm[%q] = func(c *web.Ctx, ex any) any {\n\t\t\tc.ServedBy(%q)\n\t\t\tth := c.Thread.(*java.Thread)\n\t\t\t_ = th\n", cs.GoType, owner, key, key)
		if m.Result == "" {
			fmt.Fprintf(&b, "\t\t\t%s\n\t\t\treturn nil\n", call("bean", m, "th", args))
		} else {
			fmt.Fprintf(&b, "\t\t\treturn %s\n", toAny(m.Result, call("bean", m, "th", args)))
		}
		b.WriteString("\t\t}\n\t}\n")
	}
	b.WriteString("\treturn m\n}\n\n")
	b.WriteString(`// jagoBean is the singleton bean of a class, built by the wiring.
func jagoBean[T any](k *wiring.Container, source string) T {
	c := jagoCandidate[source]
	if c == nil {
		panic(fmt.Sprintf("jago: no candidate for %s", source))
	}
	v, err := k.Build(c, "bean "+c.Name)
	if err != nil {
		panic(err)
	}
	return java.As[T](v)
}

// jagoBeanByName is a bean by its name, as a security expression's
// @name reads it.
func jagoBeanByName[T any](name string) T {
	v, err := jagoContainer.ByName(name)
	if err != nil {
		panic(java.NewIllegalStateException(err.Error()))
	}
	return java.As[T](v)
}

`)
	// Validation getters.
	b.WriteString("// jagoGetter is the accessor of a validated class's property.\nfunc jagoGetter(class, property string) func(bean any) any {\n\tswitch class + \"#\" + property {\n")
	for _, class := range sortedKeys(a.ValidationProps) {
		internal := strings.ReplaceAll(class, ".", "/")
		cs, ok := e.sym.Classes[internal]
		if !ok {
			continue
		}
		for _, prop := range a.ValidationProps[class] {
			expr, goType, ok := e.getter(internal, prop)
			if !ok {
				continue
			}
			fmt.Fprintf(&b, "\tcase %q:\n\t\treturn func(bean any) any { return %s }\n", class+"#"+prop, toAny(goType, strings.ReplaceAll(expr, "$o", "bean.("+cs.GoType+")")))
		}
	}
	b.WriteString("\t}\n\treturn nil\n}\n\n")
	var validators []string
	for _, class := range sortedKeys(e.sym.Classes) {
		if !e.sym.Classes[class].Interface && e.a.Ix.IsA(class, "jakarta/validation/ConstraintValidator") {
			validators = append(validators, class)
		}
	}
	e.customValidators(&b, validators)
	head := "// Code generated by jago; DO NOT EDIT.\n\npackage app\n\n" + e.importBlock(`"fmt"`, q(a.Module+"/rt/java"), q(a.Module+"/rt/web"), q(a.Module+"/rt/web/webjava"), q(a.Module+"/rt/wiring"))
	return head + "\nvar _ = webjava.Java\nvar _ = fmt.Sprint\nvar _ *web.Ctx\n\n" + b.String()
}

// customValidators writes jagoCustomValidators: the isValid of each
// application ConstraintValidator class (given by internal name) that
// translated, by the class's Java name, which is what the validation
// dump's validatedBy names. Hibernate Validator builds one validator per
// constraint with its no-argument constructor and calls initialize; a
// class with its own initialize is left out, and so is one whose
// constructor or isValid is a stub, so the pack refuses it by name
// instead of validating with something else.
func (e *emitter) customValidators(b *strings.Builder, classes []string) {
	b.WriteString("// jagoCustomValidators is the isValid of an application's ConstraintValidator class.\nfunc jagoCustomValidators(class string) web.CustomValidator {\n\tswitch class {\n")
	for _, class := range classes {
		ctor, ok := e.sym.Methods[class+".<init>()V"]
		if !ok || ctor.Stub {
			continue
		}
		valid, ok := e.sym.Methods[class+".isValid(Ljava/lang/Object;Ljakarta/validation/ConstraintValidatorContext;)Z"]
		if !ok || valid.Stub {
			continue
		}
		declaresInit := false
		for k, m := range e.sym.Methods {
			if strings.HasPrefix(k, class+".initialize(") && !m.Stub {
				declaresInit = true
			}
		}
		if declaresInit {
			continue
		}
		args := ""
		if ctor.Thread {
			args = "java.CurrentThread()"
		}
		fmt.Fprintf(b, "\tcase %q:\n\t\treturn web.Custom(%s(%s))\n", strings.ReplaceAll(class, "/", "."), ctor.GoName, args)
	}
	b.WriteString("\t}\n\treturn nil\n}\n")
}

func (e *emitter) advised(key string) bool {
	for _, a := range e.a.Advised {
		if a.Key == key {
			return true
		}
	}
	return false
}

func (e *emitter) isThrowable(desc string) bool {
	if !strings.HasPrefix(desc, "L") {
		return false
	}
	t := desc[1 : len(desc)-1]
	if strings.HasPrefix(t, "java/lang/") && (strings.HasSuffix(t, "Exception") || strings.HasSuffix(t, "Error") || t == "java/lang/Throwable") {
		return true
	}
	return e.a.Ix.IsA(t, "java/lang/Throwable") || strings.HasSuffix(t, "Exception")
}

// getter renders the read of a bean property: the getter Spring's
// BeanWrapper uses, else the field. $o stands for the typed bean.
func (e *emitter) getter(class, prop string) (expr, goType string, ok bool) {
	cap := strings.ToUpper(prop[:1]) + prop[1:]
	for _, name := range []string{"get" + cap, "is" + cap} {
		if key, m, found := e.methodByJava(class, name, nil); found && !m.Stub {
			_ = key
			return call("$o", m, "java.CurrentThread()", nil), m.Result, true
		}
	}
	if f, found := e.fieldName(class, prop); found {
		return "$o." + f, e.fieldGoType(class, f), true
	}
	return "", "", false
}

// ---- JSON

func (e *emitter) json() string {
	a := e.a
	e.imports = map[string]bool{}
	var b strings.Builder
	// The manifest's describe list is held at start as handler body
	// types are (jagoWeb.writer): a type rt/json cannot write stops the
	// start by name, before a request can meet it.
	described := ""
	if len(a.JSONDescribed) > 0 {
		var names []string
		for _, n := range a.JSONDescribed {
			names = append(names, strconv.Quote(n))
		}
		described = `	for _, name := range []string{` + strings.Join(names, ", ") + `} {
		t := built.Type(name)
		if t == nil {
			return nil, nil, fmt.Errorf("the manifest's describe list names %s, which the JSON dump does not describe", name)
		}
		if t.Unwritable != nil {
			return nil, nil, fmt.Errorf("the manifest's describe list names %s, which rt/json cannot write: %w", name, t.Unwritable)
		}
	}
`
	}
	b.WriteString(strings.Replace(`//go:embed jago_json.json
var jagoJSONDump []byte

// jagoJSON builds the application's ObjectMapper from the witness's
// JSON dump (rt/json, "For the generator"): Jackson's resolved
// properties over the translated classes' accessors.
func jagoJSON() (*rtjson.Mapper, func(string) *rtjson.Type, error) {
	d := &witness.Dump{}
	if err := json.Unmarshal(jagoJSONDump, d); err != nil {
		return nil, nil, fmt.Errorf("the embedded JSON dump: %w", err)
	}
	if d.Format == 0 {
		// No JSON dump (nothing converted reads or writes JSON): Boot's
		// default mapper, which only the web pack's own error bodies use.
		mapper, err := rtjson.NewMapper(rtjson.BootDefaults(webjava.JDK()))
		if err != nil {
			return nil, nil, err
		}
		return mapper, func(string) *rtjson.Type { return nil }, nil
	}
	built, err := witness.Build(d, webjava.JDK(), jagoAccessors())
	if err != nil {
		return nil, nil, err
	}
	mapper, err := rtjson.NewMapper(built.Config)
	if err != nil {
		return nil, nil, err
	}
	return mapper, built.Type, nil
}

func jagoAccessors() *witness.Accessors {
	return &witness.Accessors{
		Beans: map[string]*witness.BeanAccessors{
`, "\treturn mapper, built.Type, nil\n", described+"\treturn mapper, built.Type, nil\n", 1))
	for _, class := range sortedKeys(a.JSONBeans) {
		jb := a.JSONBeans[class]
		internal := strings.ReplaceAll(class, ".", "/")
		if i := strings.IndexByte(internal, '$'); i >= 0 {
			_ = i
		}
		cs, ok := e.sym.Classes[internal]
		if !ok {
			e.fail("JSON type %s is not in the translation", class)
			continue
		}
		fmt.Fprintf(&b, "\t\t\t%q: {\n\t\t\t\tGoType: reflect.TypeOf((%s)(nil)),\n", class, cs.GoType)
		if jb.Default {
			if _, m, ok := e.methodByJava(internal, "<init>", nil); ok && !m.Stub {
				fmt.Fprintf(&b, "\t\t\t\tNew: func() any { return %s },\n", call("", m, "java.CurrentThread()", nil))
			} else {
				e.fail("JSON type %s: the default constructor was not translated", class)
			}
		}
		b.WriteString("\t\t\t\tGetters: map[string]func(any) any{\n")
		for _, k := range sortedKeys(jb.Getters) {
			mem := jb.Getters[k]
			o := "o.(" + cs.GoType + ")"
			switch mem.Kind {
			case "method":
				owner := strings.ReplaceAll(mem.Class, ".", "/")
				_, m, ok := e.methodByJava(owner, mem.Name, nil)
				if !ok || m.Stub {
					e.fail("JSON type %s: getter %s was not translated", class, mem.Name)
					continue
				}
				fmt.Fprintf(&b, "\t\t\t\t\t%q: func(o any) any { return %s },\n", k, jsonOut(m.Result, call(e.upcast(o, internal, owner), m, "java.CurrentThread()", nil)))
			case "field":
				owner := strings.ReplaceAll(mem.Class, ".", "/")
				f, ok := e.fieldName(owner, mem.Name)
				if !ok {
					e.fail("JSON type %s: field %s has no Go field", class, mem.Name)
					continue
				}
				fmt.Fprintf(&b, "\t\t\t\t\t%q: func(o any) any { return %s },\n", k, jsonOut(e.fieldGoType(owner, f), e.upcast(o, internal, owner)+"."+f))
			}
		}
		b.WriteString("\t\t\t\t},\n\t\t\t\tSetters: map[string]func(any, any){\n")
		for _, k := range sortedKeys(jb.Setters) {
			mem := jb.Setters[k]
			o := "o.(" + cs.GoType + ")"
			owner := strings.ReplaceAll(mem.Class, ".", "/")
			switch mem.Kind {
			case "method":
				_, m, ok := e.methodByJava(owner, mem.Name, mem.Params)
				if !ok || m.Stub || len(m.Params) != 1 {
					e.fail("JSON type %s: setter %s was not translated", class, mem.Name)
					continue
				}
				e.useQualifiers(m.Params[0])
				fmt.Fprintf(&b, "\t\t\t\t\t%q: func(o, v any) { %s },\n", k, call(e.upcast(o, internal, owner), m, "java.CurrentThread()", []string{asType(m.Params[0], "v")}))
			case "field":
				f, ok := e.fieldName(owner, mem.Name)
				if !ok {
					e.fail("JSON type %s: field %s has no Go field", class, mem.Name)
					continue
				}
				ft := e.fieldGoType(owner, f)
				fmt.Fprintf(&b, "\t\t\t\t\t%q: func(o, v any) { %s.%s = %s },\n", k, e.upcast(o, internal, owner), f, asType(ft, "v"))
			}
		}
		b.WriteString("\t\t\t\t},\n\t\t\t\tCreators: map[string]func([]any) any{\n")
		for _, k := range sortedKeys(jb.Creators) {
			mem := jb.Creators[k]
			_, m, ok := e.methodByJava(internal, "<init>", mem.Params)
			if !ok || m.Stub {
				e.fail("JSON type %s: creator %s was not translated", class, k)
				continue
			}
			var args []string
			for i, t := range m.Params {
				e.useQualifiers(t)
				args = append(args, asType(t, fmt.Sprintf("a[%d]", i)))
			}
			fmt.Fprintf(&b, "\t\t\t\t\t%q: func(a []any) any { return %s },\n", k, call("", m, "java.CurrentThread()", args))
		}
		b.WriteString("\t\t\t\t},\n\t\t\t},\n")
	}
	b.WriteString("\t\t},\n\t}\n}\n")
	head := "// Code generated by jago; DO NOT EDIT.\n\npackage app\n\n" + e.importBlock(`_ "embed"`, `"encoding/json"`, `"fmt"`, `"reflect"`, q(a.Module+"/rt/java"), `rtjson `+q(a.Module+"/rt/json"), q(a.Module+"/rt/json/witness"), q(a.Module+"/rt/web/webjava"))
	return head + "\nvar _ = java.Any[int]\nvar _ = reflect.TypeOf\n\n" + b.String()
}

// upcast narrows a typed bean to a superclass that declares a member.
func (e *emitter) upcast(o, class, owner string) string {
	if owner == class || owner == "" {
		return o
	}
	cs, ok := e.sym.Classes[owner]
	if !ok {
		return o
	}
	return o + ".As_" + strings.TrimPrefix(cs.GoType, "*") + "()"
}

// jsonOut converts a value read from a bean to the form rt/json takes:
// primitives and strings as they are (a null String is
// java.NullString), references through java.Any.
func jsonOut(goType, v string) string {
	switch goType {
	case "string", "bool", "int8", "int16", "int32", "int64", "uint16", "float32", "float64":
		return v
	}
	return "java.Any(" + v + ")"
}

// MarshalIndentSorted renders JSON deterministically.
func MarshalIndentSorted(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// beanDescriptors is jago_beans.go: jagoRegisterBeans gives rt/jdbc the
// descriptors of each application class it may use as a bean, bound to
// the translated accessors (translated classes have no reflection).
// Values cross as rt/jdbc's tests give them: a primitive boxed, a
// String as a Java string, anything else as its Java object.
func (e *emitter) beanDescriptors() string {
	a := e.a
	var b strings.Builder
	var left []string
	b.WriteString("// jagoRegisterBeans registers rt/jdbc's bean descriptors of the\n// application's classes (the witness's bean_properties).\nfunc jagoRegisterBeans() {\n")
	for _, bc := range a.BeanClasses {
		internal := strings.ReplaceAll(bc.Class, ".", "/")
		cs, ok := e.sym.Classes[internal]
		if !ok || cs.Shell || cs.Interface {
			continue
		}
		// A class is registered whole or not at all: one whose
		// accessor has no translation is left out, and rt/jdbc refuses it
		// by name if converted code uses it as a bean.
		var cb strings.Builder
		why := ""
		o := "o.(" + cs.GoType + ")"
		fmt.Fprintf(&cb, "\tjdbc.RegisterBean(&jdbc.BeanInfo{Class: %s_class,\n", strings.TrimPrefix(cs.GoType, "*"))
		if bc.NoArgConstructor {
			if _, m, ok := e.methodByJava(internal, "<init>", nil); ok && !m.Stub {
				fmt.Fprintf(&cb, "\t\tNew: func() any { return %s },\n", call("", m, "java.CurrentThread()", nil))
			} else {
				why = "its no-argument constructor"
			}
		}
		cb.WriteString("\t\tProperties: []jdbc.BeanProperty{\n")
		bind := func(acc *JSONMember) (translate.MethodSymbol, string, bool) {
			owner := strings.ReplaceAll(acc.Class, ".", "/")
			if ocs, ok := e.sym.Classes[owner]; !ok || ocs.Interface {
				return translate.MethodSymbol{}, "", false
			}
			_, m, ok := e.methodByJava(owner, acc.Name, acc.Params)
			return m, owner, ok && !m.Stub
		}
		for _, p := range bc.Properties {
			fmt.Fprintf(&cb, "\t\t\t{Name: %q, Type: %s", p.Name, e.classExpr(p.Type))
			if r := p.Read; r != nil {
				if r.Class == "java.lang.Object" && r.Name == "getClass" {
					cb.WriteString(", Get: func(o any) any { return java.GetClass(o) }")
				} else if m, owner, ok := bind(r); ok {
					e.useQualifiers(m.Result)
					fmt.Fprintf(&cb, ", Get: func(o any) any { return %s }", beanOut(m.Result, call(e.upcast(o, internal, owner), m, "java.CurrentThread()", nil)))
				} else if why == "" {
					why = r.Class + "." + r.Name
				}
			}
			if w := p.Write; w != nil {
				if m, owner, ok := bind(w); ok && len(m.Params) == 1 {
					e.useQualifiers(m.Params[0])
					fmt.Fprintf(&cb, ", Set: func(o, v any) { %s }", call(e.upcast(o, internal, owner), m, "java.CurrentThread()", []string{beanIn(m.Params[0], "v")}))
				} else if why == "" {
					why = w.Class + "." + w.Name
				}
			}
			cb.WriteString("},\n")
		}
		cb.WriteString("\t\t},\n\t})\n")
		if why != "" {
			left = append(left, bc.Class+": "+why+" has no translation")
			continue
		}
		b.WriteString(cb.String())
	}
	b.WriteString("}\n")
	if len(left) > 0 {
		b.WriteString("\n// Not registered (rt/jdbc refuses them by name as beans):\n")
		for _, l := range left {
			b.WriteString("//   " + l + "\n")
		}
	}
	imports := []string{q(a.Module + "/rt/java")}
	body := b.String()
	if strings.Contains(body, "jdbc.RegisterBean") {
		imports = append(imports, q(a.Module+"/rt/jdbc"))
	}
	return "// Code generated by jago; DO NOT EDIT.\n\npackage app\n\n" + e.importBlock(imports...) + "\nvar _ = java.Any[int]\n\n" + body
}

// classExpr is the *java.Class of a type by binary name: an application
// class's own, a JDK or framework type's by name.
func (e *emitter) classExpr(name string) string {
	if cs, ok := e.sym.Classes[strings.ReplaceAll(name, ".", "/")]; ok && !cs.Interface {
		return strings.TrimPrefix(cs.GoType, "*") + "_class"
	}
	if name == "" {
		return "nil"
	}
	return "java.JDKClass(" + q(name) + ")"
}

// beanBoxes are the boxing functions of the primitive Go types.
var beanBoxes = map[string]string{"int32": "BoxInt", "int64": "BoxLong", "int16": "BoxShort", "int8": "BoxByte", "uint16": "BoxChar", "bool": "BoxBool", "float64": "BoxDouble", "float32": "BoxFloat"}

// beanOut converts a getter's result to the value rt/jdbc reads.
func beanOut(goType, v string) string {
	if box, ok := beanBoxes[goType]; ok {
		return "java." + box + "(" + v + ")"
	}
	return "java.Any(" + v + ")"
}

// beanIn converts the value rt/jdbc writes to a setter's parameter.
func beanIn(goType, v string) string {
	if _, ok := beanBoxes[goType]; ok {
		return "java.Unbox(java.As[*" + goType + "](" + v + "), \"\")"
	}
	if goType == "string" {
		return "java.AStr(" + v + ")"
	}
	return asType(goType, v)
}

const probeOn = `// Code generated by jago; DO NOT EDIT.

//go:build jago_probe_1

package app

import (
	"fmt"
	"os"
	"strings"
)

// jagoProbe answers jago hybrid's questions about this binary and
// reports whether it did; it never starts the service.
// --jago.kafka-listeners prints the converted @KafkaListener methods;
// --jago.temporal-queues the task queues this binary's Temporal workers
// serve; --jago.temporal-replay FILE... replays Temporal histories
// against its converted workflows, exiting 1 with the reason when one
// does not replay. Any other --jago. flag is refused, so a later question asked
// of this binary fails instead of starting the service (jago_probe_2).
func jagoProbe(args []string) bool {
	if len(args) == 1 && args[0] == "--jago.kafka-listeners" {
		for _, m := range jagoKafkaListenerMethods {
			fmt.Println(m)
		}
		return true
	}
	if len(args) == 1 && args[0] == "--jago.temporal-queues" {
		for _, q := range jagoTemporalQueues {
			fmt.Println(q)
		}
		return true
	}
	if len(args) > 0 && args[0] == "--jago.temporal-replay" {
		if why := jagoTemporalReplay(args[1:]); why != "" {
			fmt.Fprintf(os.Stderr, "jago: %s\n", why)
			os.Exit(1)
		}
		return true
	}
	for _, a := range args {
		// A question has no value; --jago.x=v is a property setting.
		if strings.HasPrefix(a, "--jago.") && !strings.Contains(a, "=") && !jagoRunQuestions[a] {
			fmt.Fprintf(os.Stderr, "jago: %s is not a question this binary answers\n", a)
			os.Exit(2)
		}
	}
	return false
}
`

const probeOff = `// Code generated by jago; DO NOT EDIT.

//go:build !jago_probe_1

package app

// jagoProbe answers nothing: built without jago build's tag, this binary
// has no probes, and jago hybrid refuses it rather than run it.
func jagoProbe([]string) bool { return false }
`
