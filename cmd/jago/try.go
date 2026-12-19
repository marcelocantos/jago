// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/jparead"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

// tryReportVersion is the stable contract of `jago try`. Adding a field
// is compatible. Renaming or removing one is a new version. 🎯T26 may
// add JPA detail beside these fields; it should not replace them.
const tryReportVersion = 1

// execCommand is the process starter. The default path does not call
// it. Tests replace it to prove that.
var execCommand = child.Command

func init() {
	commands["try"] = command{"assess a built Spring Boot jar offline (one report per project)", runTry}
}

func runTry(args []string) error {
	fs := flag.NewFlagSet("try", flag.ContinueOnError)
	facts := fs.String("jpa-witness", "", "read existing Spring/Hibernate metadata for this executable jar")
	out := fs.String("o", "", "write the JSON report to this file (text still goes to standard output unless -json)")
	asJSON := fs.Bool("json", false, "print the JSON report on standard output instead of the text")
	build := fs.Bool("build", false, "opt in to building a source checkout with Maven or Gradle; this runs the project's build and may use the network. The default does neither")
	var refArgs, refEnv, refSys listFlag
	refDir := fs.String("config-dir", "", "reference configuration: the working directory the application starts in (./application.*, ./config/); required with any other --config-* flag. Use an empty directory for \"none\"")
	fs.Var(&refArgs, "config-arg", "reference configuration: a command-line argument the application starts with, such as --spring.profiles.active=prod (repeatable)")
	fs.Var(&refEnv, "config-env", "reference configuration: an environment variable the application starts with, KEY=VALUE (repeatable); -D options in JAVA_TOOL_OPTIONS, JDK_JAVA_OPTIONS and _JAVA_OPTIONS count as system properties")
	fs.Var(&refSys, "config-sysprop", "reference configuration: a system property the java command line sets, KEY=VALUE for java -DKEY=VALUE -jar (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago try [-o FILE] [-json] [-jpa-witness FILE] [--build] [--config-dir DIR [--config-arg ARG]... [--config-env K=V]... [--config-sysprop K=V]...] <app.jar | project directory>")
		fmt.Fprintln(fs.Output(), "A Spring property (such as a Temporal namespace) is decided only against the reference configuration; without one it is named, not decided.")
		fmt.Fprintln(fs.Output(), "jago cannot see the java command line: with a reference configuration it assumes the only -D system properties are those given with --config-sysprop or in the JAVA option variables given with --config-env, and the report says so.")
		fmt.Fprintln(fs.Output(), "The default reads one Spring Boot executable jar. It does not run the project and does not use the network.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("try: one jar or project directory is required")
	}
	opt := tryOptions{Path: fs.Arg(0), Build: *build, JPAWitness: *facts}
	// A --config-dir given empty is a mistake to name, alone or not: it
	// never means "no reference configuration".
	dirGiven := false
	fs.Visit(func(f *flag.Flag) { dirGiven = dirGiven || f.Name == "config-dir" })
	if dirGiven || len(refArgs) != 0 || len(refEnv) != 0 || len(refSys) != 0 {
		if *refDir == "" {
			fs.Usage()
			if dirGiven {
				return fmt.Errorf("try: --config-dir is empty: give the directory the application starts in, where Spring reads ./application.* and ./config/ (an empty directory if it reads no files outside the jar)")
			}
			return fmt.Errorf("try: --config-arg, --config-env and --config-sysprop also need --config-dir, the directory the application starts in, where Spring reads ./application.* and ./config/ (give an empty directory if it reads no files outside the jar)")
		}
		opt.Reference = &spring.ReferenceConfig{Args: refArgs, Environ: refEnv, SystemProperties: refSys, Dir: *refDir}
	}
	rep, err := assess(opt)
	if rep == nil {
		return err
	}
	data, merr := json.MarshalIndent(rep, "", "  ")
	if merr != nil {
		return merr
	}
	data = append(data, '\n')
	if *out != "" {
		if werr := os.WriteFile(*out, data, 0o644); werr != nil {
			return werr
		}
	}
	if *asJSON {
		os.Stdout.Write(data)
	} else {
		fmt.Print(renderTry(rep))
	}
	return err
}

type tryOptions struct {
	JPAWitness string
	Path       string
	Build      bool
	// Reference is the configuration a Spring property is decided
	// against. Nil means none was given and no property is decided.
	Reference *spring.ReferenceConfig
	// NoReference keeps a test from being given testReference.
	NoReference bool
}

// tryReport is version 1 of the assessment.
type tryReport struct {
	Version                 int             `json:"version"`
	Tool                    string          `json:"tool"`
	Revision                string          `json:"revision"`
	Input                   string          `json:"input"`
	Kind                    string          `json:"kind"`
	Status                  string          `json:"status"` // complete or incomplete
	Static                  bool            `json:"static"`
	Network                 bool            `json:"network"`
	NetworkPermitted        bool            `json:"network_permitted,omitempty"`
	Diagnostic              string          `json:"diagnostic,omitempty"`
	Gaps                    []Gap           `json:"gaps,omitempty"`
	Build                   buildInfo       `json:"build"`
	Preflight               preflightInfo   `json:"preflight"`
	Operations              []operationView `json:"operations"`
	Shared                  []sharedView    `json:"shared_blockers"`
	Unknowns                []unknownView   `json:"unknowns"`
	UnknownsChecked         unknownsChecked `json:"unknowns_checked"`
	Sweep                   *sweepNote      `json:"sweep,omitempty"`
	Totals                  tryTotals       `json:"totals"`
	ExternalConfiguration   []string        `json:"external_configuration,omitempty"`
	PackagedPropertySources []string        `json:"packaged_property_sources,omitempty"`
	Analyses                []string        `json:"analyses"`
	// ReferenceConfiguration says a reference configuration was given.
	// It counts the arguments and variables and never echoes them.
	ReferenceConfiguration *referenceView `json:"reference_configuration,omitempty"`
	// OutsideConfiguration lists the Spring properties that outside
	// configuration can override, which were asked for with no
	// reference configuration, and how many operations depend on each.
	OutsideConfiguration []outsideProperty `json:"outside_configuration,omitempty"`
}

type outsideProperty struct {
	Name       string `json:"name"`
	Operations int    `json:"operations"`
}

type referenceView struct {
	Args             int    `json:"args"`
	Environment      int    `json:"environment"`
	SystemProperties int    `json:"system_properties"`
	Directory        string `json:"directory,omitempty"`
	// Assumption is what the decisions take as given that jago cannot
	// see: the java command line's -D options.
	Assumption string `json:"assumption"`
}

// sysPropAssumption states what a reference configuration takes as
// given about the java command line, which jago cannot see.
func sysPropAssumption(n int) string {
	return fmt.Sprintf("the java command line sets no -D system property beyond the %s given with --config-sysprop; -D options in JAVA_TOOL_OPTIONS, JDK_JAVA_OPTIONS and _JAVA_OPTIONS are read from --config-env", counted(n, "property"))
}

type buildInfo struct {
	Ran     bool     `json:"ran"`
	Command string   `json:"command,omitempty"`
	Jar     string   `json:"jar,omitempty"`
	Also    []string `json:"also_jars,omitempty"`
	Note    string   `json:"note"`
}

type preflightInfo struct {
	Required  bool     `json:"required"`
	JDK       string   `json:"jdk,omitempty"`
	BuildTool string   `json:"build_tool,omitempty"`
	FreeBytes uint64   `json:"free_bytes,omitempty"`
	Problems  []string `json:"problems,omitempty"`
}

type operationView struct {
	Name                       string        `json:"name"`
	Kind                       string        `json:"kind"`
	Class                      string        `json:"class"`
	Method                     string        `json:"method"`
	Line                       int           `json:"line,omitempty"`
	Closes                     bool          `json:"closes"`
	WouldConvert               bool          `json:"would_convert"`
	Claim                      string        `json:"claim"`
	ConfigurationDependent     bool          `json:"configuration_dependent,omitempty"`
	Verdict                    string        `json:"verdict,omitempty"`
	First                      *blockerView  `json:"first_blocker,omitempty"`
	ScopeNotes                 []string      `json:"scope_notes,omitempty"`
	ControllerCallbackBlockers []blockerView `json:"controller_callback_blockers,omitempty"`
	Blockers                   []blockerView `json:"blockers"`
	// Temporal is the namespace, task queue and worker registration
	// decided for a workflow or activity declaration.
	Temporal *spring.TemporalFacts `json:"temporal,omitempty"`
}

type blockerView struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Framework string `json:"framework,omitempty"`
	Class     string `json:"class"`
	Member    string `json:"member,omitempty"`
	Line      int    `json:"line,omitempty"`
	Plain     string `json:"plain"`
}

type sharedView struct {
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Plain      string   `json:"plain"`
	Operations int      `json:"operations"`
	Names      []string `json:"operation_names"`
}

type unknownView struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	Class  string `json:"class,omitempty"`
	Detail string `json:"detail"`
}

type unknownsChecked struct {
	ConfigurationDependent int `json:"configuration_dependent"`
	Scheduled              int `json:"scheduled"`
	Dynamic                int `json:"dynamic"`
}

type sweepNote struct {
	AppClasses int    `json:"app_classes"`
	OpenSites  int    `json:"open_sites"`
	Claim      string `json:"claim"`
}

type tryTotals struct {
	Operations      int `json:"operations"`
	WouldConvert    int `json:"would_convert"`
	WouldNotConvert int `json:"would_not_convert"`
	Unconfirmed     int `json:"unconfirmed"`
	SharedBlockers  int `json:"shared_blockers"`
	Unknowns        int `json:"unknowns"`
}

func newReport(path, kind string) *tryReport {
	return &tryReport{
		Version:    tryReportVersion,
		Tool:       "jago " + toolVersion(),
		Revision:   revision,
		Input:      path,
		Kind:       kind,
		Static:     true,
		Network:    false,
		Operations: []operationView{},
		Shared:     []sharedView{},
		Unknowns:   []unknownView{},
		Analyses:   []string{"ops", "closure", "sweep"},
		Build:      buildInfo{Note: "Not run. The default executes nothing from the project and makes no network calls. --build is opt-in: it runs Maven or Gradle and may download dependencies."},
		Preflight:  preflightInfo{Required: false},
	}
}

// assess reads one executable jar, or, with Build, builds a checkout
// first. The default path does not start a process and does not use
// the network.
// testReference stands in for a reference configuration when a test
// leaves tryOptions.Reference nil. It is nil in the program, so a run
// without --config-* flags decides no Spring property.
var testReference *spring.ReferenceConfig

// listFlag collects a repeated string flag.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, " ") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func assess(opt tryOptions) (*tryReport, error) {
	if opt.Reference == nil && !opt.NoReference {
		opt.Reference = testReference
	}
	kind, err := classify(opt.Path)
	if err != nil {
		rep := newReport(opt.Path, "")
		rep.Status = "incomplete"
		rep.Diagnostic = err.Error()
		rep.Analyses = []string{}
		return rep, err
	}
	if kind != kindExecutable {
		if opt.JPAWitness != "" {
			return nil, fmt.Errorf("try: -jpa-witness requires the executable jar")
		}
		if opt.Build && (kind == kindSource || kind == kindDirectory) {
			return assessBuild(opt.Path, opt.Reference)
		}
		rep := newReport(opt.Path, kind)
		rep.Status = "incomplete"
		rep.Diagnostic = incompleteText(opt.Path, kind)
		rep.Analyses = []string{}
		if opt.Build {
			rep.Diagnostic += "\n--build applies to a project directory that contains pom.xml or a Gradle build file, not to this path."
		}
		return rep, incompleteInput{Path: opt.Path, Kind: kind}
	}
	if opt.Build {
		rep := newReport(opt.Path, kind)
		rep.Build.Note = "Input is already an executable jar. --build was not run."
		err := fillReport(rep, jarSource{direct: opt.Path}, opt.Reference, opt.JPAWitness)
		return rep, err
	}
	rep := newReport(opt.Path, kindExecutable)
	err = fillReport(rep, jarSource{direct: opt.Path}, opt.Reference, opt.JPAWitness)
	return rep, err
}

func fillReport(rep *tryReport, source jarSource, ref *spring.ReferenceConfig, facts string) error {
	app, origin, err := source.load()
	evidence := assessmentEvidence{source: origin}
	if err != nil {
		rep.Analyses = []string{}
		return finishReport(rep, evidence, nil, []Gap{{Stage: stageLoad, Reason: err.Error()}})
	}
	application, gaps := identifyApplication(app)
	evidence.application = application
	cat, err := packs.LoadCatalog()
	if err != nil {
		rep.Analyses = []string{}
		return finishReport(rep, evidence, nil, append(gaps, Gap{Stage: stageLoad, Reason: err.Error()}))
	}
	model, err := packs.LoadModel()
	if err != nil {
		rep.Analyses = []string{}
		return finishReport(rep, evidence, nil, append(gaps, Gap{Stage: stageLoad, Reason: err.Error()}))
	}
	ix := &spring.Index{App: app, Reference: ref}
	if ref != nil {
		rep.ReferenceConfiguration = &referenceView{
			Args: len(ref.Args), Environment: len(ref.Environ), SystemProperties: len(ref.SystemProperties),
			Directory: ref.Dir, Assumption: sysPropAssumption(len(ref.SystemProperties)),
		}
	}
	scan, scanProblems := ix.AssessScan(application.start)
	evidence.scan = scan
	rep.PackagedPropertySources = scan.PropertySources()
	if scan.Covers(app, "") {
		// Sweep and close classes Spring can register as application code,
		// including those supplied by a nested archive.
		app.AdoptClasses(func(name string) bool { return scan.Covers(app, name) })
	}
	an := closure.NewWithScan(app, cat, model, scan)
	an.Config = ix
	if facts != "" {
		an.JPA, err = jparead.Load(app, source.jarPath(), facts)
		if err != nil {
			rep.Analyses = []string{"sweep"}
			return finishReport(rep, evidence, nil, append(gaps, Gap{Stage: stageClosure, Reason: err.Error()}))
		}
		rep.Analyses = append(rep.Analyses, "jpa-witness")
	}
	sw := an.Sweep()
	rep.Sweep = &sweepNote{AppClasses: sw.Summary.AppClasses, OpenSites: sw.Summary.OpenSites, Claim: "static"}
	evidence.sweep = sw.BodyAttestation()
	gaps = append(gaps, readGaps(sw.Skipped)...)
	for _, problem := range scanProblems {
		gaps = append(gaps, Gap{Stage: stageOwnership, Reason: problem})
	}
	channels, channelProblems, dynamic := ix.AssessChannels(application.start, scan, cat)
	evidence.channels = channels
	rep.ExternalConfiguration = channels.ExternalConfiguration()
	for _, problem := range channelProblems {
		gaps = append(gaps, Gap{Stage: stageOwnership, Reason: problem})
	}
	discovery, discoveryProblems := ix.AssessDiscovery(scan, sw.Missing)
	evidence.discovery = discovery
	for _, problem := range discoveryProblems {
		gaps = append(gaps, Gap{Stage: stageRead, Reason: problem})
	}
	var attestations []operationEvidence
	shared := map[string]*sharedView{}
	var order []string
	for _, checked := range ix.AssessmentOperations(scan) {
		op := checked.Operation
		res := an.Analyze(op)
		view := operationView{
			Name: channels.OperationName(op), Kind: op.Kind, Class: op.Class, Method: op.Method,
			Line: methodLine(app, op.Class, op.Method), Claim: "static",
			Blockers: []blockerView{}, ScopeNotes: res.ScopeNotes, Temporal: op.Temporal,
		}
		for _, problem := range res.Unreadable() {
			gaps = append(gaps, Gap{Stage: stageClosure, Subject: view.Name, Reason: problem})
		}
		if why := conditionWhy(ix, app, op); why != "" {
			view.ConfigurationDependent = true
			rep.Unknowns = append(rep.Unknowns, unknownView{
				Kind: "configuration-dependent", Name: view.Name, Class: op.Class,
				Detail: why + ". Whether this operation is active depends on configuration jago did not boot.",
			})
			rep.UnknownsChecked.ConfigurationDependent++
		}
		// A registered Kafka listener's topic and group placeholders are
		// resolved by the binary at startup, as Spring resolves them;
		// they change no code, so they are a scope note, not an unknown
		// (docs/design/kafka.md section 5).
		kafkaRegistered := spring.IsKafkaOperation(op) && checked.Registration.Covers(app, op)
		if _, ok := placeholderUnknown(op); ok && kafkaRegistered {
			view.ScopeNotes = append(view.ScopeNotes, "Topics and group come from properties the binary resolves at startup, as Spring does.")
		} else if u, ok := placeholderUnknown(op); ok {
			view.ConfigurationDependent = true
			u.Name = view.Name
			rep.Unknowns = append(rep.Unknowns, u)
			rep.UnknownsChecked.ConfigurationDependent++
		}
		switch op.Kind {
		case "listener":
			if kafkaRegistered {
				break
			}
			rep.Unknowns = append(rep.Unknowns, unknownView{
				Kind: "dynamic", Name: op.Name, Class: op.Class,
				Detail: "A message or endpoint listener found from annotations. Whether it is registered depends on configuration. No boot was run.",
			})
			rep.UnknownsChecked.Dynamic++
		case "workflow", "activity":
			if u, ok := temporalUnknown(op); ok {
				view.ConfigurationDependent = true
				rep.Unknowns = append(rep.Unknowns, u)
				rep.UnknownsChecked.ConfigurationDependent++
			}
		}
		blockers := res.Blockers
		// Keep the known primary blockers in their existing order. A
		// controller hook can independently decide the negative verdict
		// when no earlier blocker did.
		if count := len(res.ControllerCallbackBlockers); count > 0 && count < len(blockers) {
			for _, b := range res.ControllerCallbackBlockers {
				view.ControllerCallbackBlockers = append(view.ControllerCallbackBlockers, viewBlocker(b))
			}
			blockers = blockers[:len(blockers)-count]
		}
		for i, b := range blockers {
			bv := viewBlocker(b)
			view.Blockers = append(view.Blockers, bv)
			if i == 0 {
				copy := bv
				view.First = &copy
			}
			key := b.Kind + "\x00" + b.Name
			sh := shared[key]
			if sh == nil {
				sh = &sharedView{Kind: b.Kind, Name: b.Name, Plain: plainShared(b), Names: []string{}}
				shared[key] = sh
				order = append(order, key)
			}
			sh.Operations++
			sh.Names = append(sh.Names, view.Name)
		}
		attestations = append(attestations, operationEvidence{
			op: op, closure: res.Attestation(),
			registration: checked.Registration,
		})
		rep.Operations = append(rep.Operations, view)
	}
	gap, detail := outsideConfigurationGap(ix.OutsideProperties(), ix.OutsideConditions(), rep.Operations)
	if gap = withEntryNote(gap, outsideEntryNote(ix.OutsideEntries())); gap != nil {
		gaps = append(gaps, *gap)
		rep.OutsideConfiguration = detail
	}
	for _, u := range scheduleUnknowns(app, sw.ScheduledMethods) {
		rep.Unknowns = append(rep.Unknowns, u)
		rep.UnknownsChecked.Scheduled++
	}
	for _, u := range dynamic {
		rep.Unknowns = append(rep.Unknowns, unknownView{Kind: "dynamic", Class: u.Class, Name: u.Name, Detail: u.Reason})
		rep.UnknownsChecked.Dynamic++
	}
	for _, key := range order {
		sh := shared[key]
		if sh.Operations < 2 {
			continue
		}
		rep.Shared = append(rep.Shared, *sh)
	}
	sort.Slice(rep.Shared, func(i, j int) bool {
		if rep.Shared[i].Operations != rep.Shared[j].Operations {
			return rep.Shared[i].Operations > rep.Shared[j].Operations
		}
		return rep.Shared[i].Name < rep.Shared[j].Name
	})
	sort.Slice(rep.Unknowns, func(i, j int) bool {
		if rep.Unknowns[i].Kind != rep.Unknowns[j].Kind {
			return rep.Unknowns[i].Kind < rep.Unknowns[j].Kind
		}
		return rep.Unknowns[i].Name < rep.Unknowns[j].Name
	})
	return finishReport(rep, evidence, attestations, gaps)
}

func viewBlocker(b closure.Blocker) blockerView {
	return blockerView{
		Kind: b.Kind, Name: b.Name, Framework: b.Framework,
		Class: b.Where.Class, Member: b.Where.Member, Line: b.Where.Line,
		Plain: plainBlocker(b),
	}
}

func plainBlocker(b closure.Blocker) string {
	if repo, ok := springDataRepository(b); ok {
		return repo + ": not yet supported"
	}
	return fmt.Sprintf("%s %s at %s: not yet supported", b.Kind, strings.ReplaceAll(b.Name, "/", "."), location(b.Where))
}

func plainShared(b closure.Blocker) string {
	name := strings.ReplaceAll(b.Name, "/", ".")
	if strings.Contains(b.Name, "springframework/data/jpa/") {
		return "Spring Data JPA (" + name + "): not yet supported"
	}
	if strings.Contains(b.Name, "springframework/data/") {
		return "Spring Data (" + name + "): not yet supported"
	}
	return b.Kind + " " + name + ": not yet supported"
}

// springDataRepository names the application's repository when the
// blocker is a Spring Data repository type recorded on that type.
// PetClinic's own classes live under org.springframework.samples, so
// the package prefix is not what distinguishes them.
func springDataRepository(b closure.Blocker) (string, bool) {
	if !strings.Contains(b.Name, "springframework/data/") {
		return "", false
	}
	if !strings.Contains(strings.ToLower(b.Name), "repository") {
		return "", false
	}
	where := b.Where.Class
	if !strings.HasSuffix(where, "Repository") || where == b.Name || strings.Contains(where, "springframework/data/") {
		return "", false
	}
	label := "Spring Data repository "
	if strings.Contains(b.Name, "/data/jpa/") || strings.Contains(b.Name, "JpaRepository") {
		label = "Spring Data JPA repository "
	}
	return label + simpleName(where), true
}

func simpleName(internal string) string {
	if i := strings.LastIndex(internal, "/"); i >= 0 {
		internal = internal[i+1:]
	}
	if i := strings.LastIndex(internal, "$"); i >= 0 {
		internal = internal[i+1:]
	}
	return internal
}

func location(w sweep.Where) string {
	s := strings.ReplaceAll(w.Class, "/", ".")
	if w.Member != "" {
		member := w.Member
		if i := strings.IndexByte(member, '('); i >= 0 {
			member = member[:i]
		}
		s += "." + member
	}
	if w.Line > 0 {
		s += fmt.Sprintf(":%d", w.Line)
	}
	if s == "" {
		return "unknown location"
	}
	return s
}

func methodLine(app *appjar.App, class, method string) int {
	m := methodMember(app, class, method)
	if m == nil || m.Code == nil {
		return 0
	}
	return m.Code.FirstLine
}

func splitMethod(method string) (name, desc string) {
	i := strings.IndexByte(method, '(')
	if i < 0 {
		return method, ""
	}
	return method[:i], method[i:]
}

func methodMember(app *appjar.App, class, method string) *classfile.Member {
	e := app.Classes[class]
	if e == nil {
		return nil
	}
	name, desc := splitMethod(method)
	for _, m := range e.Class.Methods {
		if m.Name == name && (desc == "" || m.Descriptor == desc) {
			return m
		}
	}
	return nil
}

const (
	annConditional = "org/springframework/context/annotation/Conditional"
	annProfile     = "org/springframework/context/annotation/Profile"
)

// conditionWhy names what leaves an operation's registration to a boot. A
// class-level condition the wiring table decides true is not named. One it
// cannot decide is named with its annotation, its attributes and its
// condition class, never as the bare word @Conditional. A class-level
// condition decided false drops the operation in the scan; it appears here
// only when the scan is not attested and jago keeps the operation.
func conditionWhy(ix *spring.Index, app *appjar.App, op spring.Operation) string {
	var parts []string
	// A property condition left undecided for want of a reference
	// configuration is stated once for the run, not here.
	if c := ix.ClassCondition(op.Class); c.Outcome != spring.ConditionActive && c.Why != "" {
		parts = append(parts, "class "+c.Why)
	}
	anns := op.HandlerAnnotations()
	if op.Kind != "http" {
		if m := methodMember(app, op.Class, op.Method); m != nil {
			anns = ix.MethodAnnotations(op.Class, m)
		}
	}
	if why := ix.ConditionText(anns); why != "" {
		parts = append(parts, "method "+why)
	}
	return strings.Join(parts, "; ")
}

const minBuildFree = 2 << 30

// runInvokedBuild starts a user-invoked Maven or Gradle build and forwards
// SIGINT and SIGTERM to it. The build is in its own process group, so a
// Ctrl-C that reaches jago does not reach the build unless it is
// forwarded. The build then has shutdownGrace to exit before it is killed.
func runInvokedBuild(cmd *child.Cmd) error {
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case sig := <-sigs:
		if s, ok := sig.(syscall.Signal); ok {
			_ = cmd.Signal(s)
		}
		select {
		case err := <-done:
			return err
		case <-time.After(shutdownGrace):
			_ = cmd.Kill()
			return <-done
		}
	}
}

func assessBuild(dir string, ref *spring.ReferenceConfig) (*tryReport, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		rep := newReport(dir, kindSource)
		rep.Analyses = []string{}
		return rep, finishReport(rep, assessmentEvidence{}, nil, []Gap{{Stage: stageBuild, Reason: err.Error()}})
	}
	dir = abs
	rep := newReport(dir, kindSource)
	rep.Preflight.Required = true
	problems, tool, jdk, free := preflightBuild(dir)
	rep.Preflight.JDK = jdk
	rep.Preflight.BuildTool = tool.name
	rep.Preflight.FreeBytes = free
	rep.Preflight.Problems = problems
	if len(problems) > 0 {
		return rep, incompleteBuild(rep, "Preflight failed. Nothing from the project was run.\n"+strings.Join(problems, "\n"))
	}
	before, err := inventoryJars(dir)
	if err != nil {
		rep.Analyses = []string{}
		return rep, finishReport(rep, assessmentEvidence{}, nil, []Gap{{Stage: stageBuild, Reason: "before-build inventory: " + err.Error()}})
	}
	cmd := execCommand(tool.argv[0], tool.argv[1:]...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	runErr := runInvokedBuild(cmd)
	rep.Build.Command = strings.Join(tool.argv, " ")
	var started *exec.ExitError
	if runErr != nil && !errors.As(runErr, &started) {
		rep.Build.Ran = false
		rep.Network = false
		rep.NetworkPermitted = false
		return rep, incompleteBuild(rep, fmt.Sprintf("Build did not start (%s).\n%s", tool.argv[0], runErr))
	}
	rep.Build.Ran = true
	rep.NetworkPermitted = true
	rep.Network = false
	rep.Build.Note = "Ran because --build was set. jago did not observe a network call. The build was permitted to use the network; the default path is not."
	if runErr != nil {
		return rep, incompleteBuild(rep, fmt.Sprintf("Build failed (%s).\n%s\n%s", tool.argv[0], runErr, tail(buf.String(), 40)))
	}
	after, err := inventoryJars(dir)
	if err != nil {
		rep.Analyses = []string{}
		return rep, finishReport(rep, assessmentEvidence{}, nil, []Gap{{Stage: stageBuild, Reason: "after-build inventory: " + err.Error()}})
	}
	built, produced := after.changedJar(before)
	switch len(produced) {
	case 0:
		return rep, incompleteBuild(rep, "the build finished and no executable jar was new or changed. jago did not pick a pre-existing jar.")
	case 1:
		rep.Build.Jar = produced[0]
	default:
		rep.Build.Also = produced
		return rep, incompleteBuild(rep, "the build changed more than one executable jar; which application to assess is ambiguous:\n"+strings.Join(produced, "\n"))
	}
	rep.Input = rep.Build.Jar
	rep.Kind = kindExecutable
	err = fillReport(rep, jarSource{built: built}, ref, "")
	return rep, err
}

func incompleteBuild(rep *tryReport, reason string) error {
	rep.Analyses = []string{}
	return finishReport(rep, assessmentEvidence{}, nil, []Gap{{Stage: stageBuild, Reason: reason}})
}

type buildTool struct {
	name string
	argv []string
}

func preflightBuild(dir string) (problems []string, tool buildTool, jdk string, free uint64) {
	free, ferr := freeBytes(dir)
	if ferr != nil {
		problems = append(problems, fmt.Sprintf("Could not read free space on %s: %v. Free at least 2 GB, or build the jar yourself and pass it without --build.", dir, ferr))
	} else if free < minBuildFree {
		problems = append(problems, fmt.Sprintf("Free space is %s; building needs at least 2 GB. Free space on this disk, or build the jar yourself and pass the jar without --build.", formatBytes(free)))
	}
	major, detail, jerr := javaMajor()
	if jerr != nil {
		problems = append(problems, "No working java on PATH. Install a JDK 17 or newer and set JAVA_HOME. To assess a jar you already built, pass the jar and omit --build; that needs no JDK. ("+jerr.Error()+")")
	} else {
		jdk = detail
		if major < 17 {
			problems = append(problems, fmt.Sprintf("java is %s (major %d). Spring Boot 3 and newer need JDK 17 or newer. Install one, point JAVA_HOME at it, and retry --build.", detail, major))
		}
	}
	var terr error
	tool, terr = chooseBuild(dir)
	if terr != nil {
		problems = append(problems, terr.Error())
	}
	return problems, tool, jdk, free
}

func javaMajor() (int, string, error) {
	cmd := execCommand("java", "-version")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return 0, "", err
	}
	text := buf.String()
	const marker = `version "`
	i := strings.Index(text, marker)
	if i < 0 {
		return 0, strings.TrimSpace(text), fmt.Errorf("could not parse java -version")
	}
	rest := text[i+len(marker):]
	v, _, _ := strings.Cut(rest, `"`)
	major := 0
	if strings.HasPrefix(v, "1.") {
		fmt.Sscanf(v, "1.%d", &major)
	} else {
		fmt.Sscanf(v, "%d", &major)
	}
	line := strings.TrimSpace(strings.Split(text, "\n")[0])
	return major, line, nil
}

func chooseBuild(dir string) (buildTool, error) {
	gradlew := filepath.Join(dir, "gradlew")
	mvnw := filepath.Join(dir, "mvnw")
	hasGradle := fileExists(filepath.Join(dir, "build.gradle")) || fileExists(filepath.Join(dir, "build.gradle.kts"))
	hasMaven := fileExists(filepath.Join(dir, "pom.xml"))
	switch {
	case fileExists(gradlew):
		return buildTool{"gradlew", []string{gradlew, "--no-daemon", "bootJar"}}, nil
	case fileExists(mvnw):
		return buildTool{"mvnw", []string{mvnw, "-DskipTests", "package"}}, nil
	case hasGradle && hasMaven:
		return buildTool{}, fmt.Errorf("both pom.xml and a Gradle build file are in %s. jago did not choose. Build the executable jar yourself and pass it, or remove one build file", dir)
	case hasGradle:
		g, err := exec.LookPath("gradle")
		if err != nil {
			return buildTool{}, fmt.Errorf("build.gradle is in %s and gradle is not on PATH. Install Gradle, add a gradlew wrapper, or build the jar yourself and pass it", dir)
		}
		return buildTool{"gradle", []string{g, "--no-daemon", "bootJar"}}, nil
	case hasMaven:
		m, err := exec.LookPath("mvn")
		if err != nil {
			return buildTool{}, fmt.Errorf("pom.xml is in %s and mvn is not on PATH. Install Maven, add an mvnw wrapper, or build the jar yourself and pass it. On a Mac with Homebrew: brew install maven", dir)
		}
		return buildTool{"mvn", []string{m, "-DskipTests", "package"}}, nil
	default:
		return buildTool{}, fmt.Errorf("no pom.xml or Gradle build file in %s. Pass the executable jar instead", dir)
	}
}

// jarSource is either the executable the caller named or one selected
// by comparing two successful inventories of a build checkout.
type jarSource struct {
	direct string
	built  builtJar
}

// sourceAttestation ties the verified source to the exact archive read.
type sourceAttestation struct {
	app *appjar.App
}

func (a sourceAttestation) covers(app *appjar.App) bool { return app != nil && a.app == app }

func (s jarSource) jarPath() string {
	if s.direct != "" {
		return s.direct
	}
	return s.built.path
}

func (s jarSource) load() (*appjar.App, sourceAttestation, error) {
	var app *appjar.App
	var err error
	if s.direct != "" {
		app, err = appjar.Load(s.direct, nil)
	} else if s.built.path != "" {
		var data []byte
		data, err = os.ReadFile(s.built.path)
		if err == nil && sha256.Sum256(data) != s.built.digest {
			err = fmt.Errorf("%s changed after the build inventory", s.built.path)
		}
		if err == nil {
			app, err = appjar.LoadArchive(data)
		}
	} else {
		err = fmt.Errorf("no executable jar was selected")
	}
	if err != nil {
		return nil, sourceAttestation{}, err
	}
	return app, sourceAttestation{app: app}, nil
}

type builtJar struct {
	path   string
	digest [sha256.Size]byte
}

type jarInventory struct {
	hashes map[string][sha256.Size]byte
}

func inventoryJars(dir string) (jarInventory, error) {
	hashes := map[string][sha256.Size]byte{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			switch name {
			case ".git", ".gradle", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		slash := "/" + filepath.ToSlash(rel)
		output := strings.Contains(slash, "/target/") || strings.Contains(slash, "/build/libs/")
		candidate := output && strings.HasSuffix(name, ".jar") &&
			!strings.HasSuffix(name, "-sources.jar") && !strings.HasSuffix(name, "-javadoc.jar") &&
			!strings.HasSuffix(name, "-plain.jar")
		if entry.Type()&os.ModeSymlink != 0 {
			// Archive paths and output directories must belong to this
			// inventory. WalkDir does not visit symlinked directories.
			if output || name == "target" || strings.HasSuffix(slash, "/build") || strings.HasSuffix(slash, "/build/libs") {
				return fmt.Errorf("%s: cannot inventory a symlink in a build output", path)
			}
		}
		if !candidate {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s: expected a regular jar file", path)
		}
		ok, sum, err := hashExecutableJar(path)
		if err != nil {
			return err
		}
		if ok {
			hashes[path] = sum
		}
		return nil
	})
	if err != nil {
		return jarInventory{}, err
	}
	return jarInventory{hashes: hashes}, nil
}

func hashExecutableJar(path string) (bool, [sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	f, err := os.Open(path)
	if err != nil {
		return false, sum, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, sum, err
	}
	if !info.Mode().IsRegular() {
		return false, sum, fmt.Errorf("%s: expected a regular jar file", path)
	}
	ok, err := inspectExecutableJar(f, info.Size())
	if err != nil {
		return false, sum, fmt.Errorf("%s: %w", path, err)
	}
	if !ok {
		return false, sum, nil
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return false, sum, err
	}
	after, err := f.Stat()
	if err != nil {
		return false, sum, err
	}
	if info.Size() != n || after.Size() != n || info.ModTime() != after.ModTime() {
		return false, sum, fmt.Errorf("%s changed while being inventoried", path)
	}
	copy(sum[:], h.Sum(nil))
	return true, sum, nil
}

func (after jarInventory) changedJar(before jarInventory) (builtJar, []string) {
	if before.hashes == nil || after.hashes == nil {
		return builtJar{}, nil
	}
	var paths []string
	for path, sum := range after.hashes {
		if old, ok := before.hashes[path]; !ok || old != sum {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if len(paths) != 1 {
		return builtJar{}, paths
	}
	return builtJar{path: paths[0], digest: after.hashes[paths[0]]}, paths
}

func freeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

func formatBytes(n uint64) string {
	const gb = 1 << 30
	return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
}

func tail(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func renderTry(rep *tryReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "jago try version %d\n", rep.Version)
	fmt.Fprintf(&b, "tool: %s\n", rep.Tool)
	fmt.Fprintf(&b, "revision: %s\n", rep.Revision)
	fmt.Fprintf(&b, "input: %s\n", rep.Input)
	fmt.Fprintf(&b, "kind: %s\n", rep.Kind)
	fmt.Fprintf(&b, "status: %s\n", rep.Status)
	fmt.Fprintf(&b, "static: %t\n", rep.Static)
	fmt.Fprintf(&b, "network: %t\n", rep.Network)
	fmt.Fprintf(&b, "build: %s\n", rep.Build.Note)
	if rep.Build.Ran {
		fmt.Fprintf(&b, "build command: %s\n", rep.Build.Command)
		fmt.Fprintf(&b, "built jar: %s\n", rep.Build.Jar)
	}
	if r := rep.ReferenceConfiguration; r != nil {
		fmt.Fprintf(&b, "reference configuration: %s, %s, %s, directory %s\n", counted(r.Args, "argument"), counted(r.Environment, "environment variable"), counted(r.SystemProperties, "system property"), r.Directory)
		fmt.Fprintf(&b, "  assumes %s\n", r.Assumption)
	}
	if rep.Status != "complete" {
		fmt.Fprintf(&b, "\nIncomplete analysis: this is not a service with zero operations.\n%s\n", rep.Diagnostic)
		if rep.Totals.Unconfirmed > 0 {
			fmt.Fprintf(&b, "Unconfirmed operations: %d\n", rep.Totals.Unconfirmed)
			for _, op := range rep.Operations {
				fmt.Fprintf(&b, "  %s — unconfirmed\n", op.Name)
			}
		}
		return b.String()
	}
	fmt.Fprintf(&b, "\nOperations: %d (would convert %d, would not %d)\n", rep.Totals.Operations, rep.Totals.WouldConvert, rep.Totals.WouldNotConvert)
	fmt.Fprintf(&b, "Closure claims are static: they come from the class files in the jar, not from a boot.\n")
	if rep.Totals.Unconfirmed > 0 {
		fmt.Fprintf(&b, "Unconfirmed operations: %d\n", rep.Totals.Unconfirmed)
		for _, reason := range rep.ExternalConfiguration {
			fmt.Fprintf(&b, "  External configuration: %s\n", reason)
		}
		for _, source := range rep.PackagedPropertySources {
			fmt.Fprintf(&b, "  Packaged @PropertySource: %s needs Go configuration binding\n", source)
		}
	}
	if len(rep.Operations) == 0 {
		fmt.Fprintf(&b, "0 operations. The analysis completed; this service declares none that jago recognises.\n")
	}
	for _, op := range rep.Operations {
		verdict := "would not convert"
		switch op.Verdict {
		case verdictConvertible:
			verdict = "would convert"
		case verdictUnconfirmed:
			verdict = "unconfirmed"
		}
		fmt.Fprintf(&b, "\n%s — %s (static)\n", op.Name, verdict)
		fmt.Fprintf(&b, "  %s %s", op.Kind, strings.ReplaceAll(op.Class, "/", "."))
		if op.Line > 0 {
			fmt.Fprintf(&b, ":%d", op.Line)
		}
		b.WriteByte('\n')
		if op.ConfigurationDependent {
			b.WriteString("  configuration-dependent: see unknowns\n")
		}
		for _, note := range op.ScopeNotes {
			fmt.Fprintf(&b, "  scope: %s\n", note)
		}
		if op.First != nil {
			fmt.Fprintf(&b, "  first: %s\n", op.First.Plain)
			fmt.Fprintf(&b, "    at %s\n", location(sweep.Where{Class: op.First.Class, Member: op.First.Member, Line: op.First.Line}))
		}
		if n := len(op.Blockers); n > 1 {
			fmt.Fprintf(&b, "  remaining (%d):\n", n-1)
			for _, bl := range op.Blockers[1:] {
				fmt.Fprintf(&b, "    %s\n      at %s\n", bl.Plain, location(sweep.Where{Class: bl.Class, Member: bl.Member, Line: bl.Line}))
			}
		}
	}
	fmt.Fprintf(&b, "\nShared blockers: %d\n", len(rep.Shared))
	for _, sh := range rep.Shared {
		fmt.Fprintf(&b, "  %d operations: %s\n", sh.Operations, sh.Plain)
	}
	fmt.Fprintf(&b, "\nUnknowns (not closure claims; jago did not boot the application):\n")
	fmt.Fprintf(&b, "  configuration-dependent: %d\n  scheduled: %d\n  dynamic: %d\n",
		rep.UnknownsChecked.ConfigurationDependent, rep.UnknownsChecked.Scheduled, rep.UnknownsChecked.Dynamic)
	if len(rep.Unknowns) == 0 {
		b.WriteString("  none found\n")
	}
	for _, u := range rep.Unknowns {
		fmt.Fprintf(&b, "  %s", u.Kind)
		if u.Name != "" {
			fmt.Fprintf(&b, " %s", u.Name)
		}
		fmt.Fprintf(&b, ": %s\n", u.Detail)
	}
	if rep.Sweep != nil {
		fmt.Fprintf(&b, "\nSweep (static): app classes %d, open sites %d\n", rep.Sweep.AppClasses, rep.Sweep.OpenSites)
	}
	fmt.Fprintf(&b, "\nTotals: operations %d, would convert %d, would not %d, shared blockers %d, unknowns %d\n",
		rep.Totals.Operations, rep.Totals.WouldConvert, rep.Totals.WouldNotConvert, rep.Totals.SharedBlockers, rep.Totals.Unknowns)
	return b.String()
}
