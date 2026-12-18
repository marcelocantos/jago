// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/internal/witness"
)

// Gap is one fact a stage could not read or decide.
//
// Gaps explain incomplete analysis. Verdicts require the attestations
// from the stages that checked the relevant evidence.
type Gap struct {
	Stage   string `json:"stage"`
	Subject string `json:"subject,omitempty"`
	Reason  string `json:"reason"`
}

func (g Gap) String() string {
	if g.Subject == "" {
		return g.Stage + ": " + g.Reason
	}
	return g.Stage + ": " + g.Subject + ": " + g.Reason
}

func gapsText(gaps []Gap) string {
	var b strings.Builder
	b.WriteString("Incomplete analysis: a stage could not read or decide something, so this is not a verdict.")
	for _, g := range gaps {
		b.WriteByte('\n')
		b.WriteString(g.String())
	}
	return b.String()
}

const (
	stageLoad      = "load"
	stageRead      = "read"
	stageApp       = "application"
	stageSweep     = "sweep"
	stageOwnership = "ownership"
	stageClosure   = "closure"
	stageBuild     = "build"
	stageConfig    = "configuration"
)

// readGaps are class files and method bodies the sweep could not read.
// Any of them bears on the whole inventory: a missing class may have
// been a route, and an unreadable method may have been the handler.
func readGaps(skipped []string) []Gap {
	var out []Gap
	for _, s := range skipped {
		out = append(out, Gap{Stage: stageRead, Subject: s, Reason: "could not read this class or method body"})
	}
	return out
}

const (
	annSpringBoot     = "org/springframework/boot/autoconfigure/SpringBootApplication"
	annEnableAuto     = "org/springframework/boot/autoconfigure/EnableAutoConfiguration"
	annSchedules      = "org/springframework/scheduling/annotation/Schedules"
	annScheduledNamed = "org/springframework/scheduling/annotation/Scheduled"
)

// applicationAttestation identifies the selected Spring application in a
// successfully loaded archive. A zero value cannot identify an app.
type applicationAttestation struct {
	app   *appjar.App
	start string
}

func identifyApplication(app *appjar.App) (applicationAttestation, []Gap) {
	main, err := manifestStart(app)
	if err != nil {
		return applicationAttestation{}, []Gap{{Stage: stageApp, Reason: err.Error()}}
	}
	entry := app.Classes[main]
	if entry == nil || entry.Origin != appjar.OriginApp {
		return applicationAttestation{}, []Gap{{Stage: stageApp, Subject: main, Reason: "Start-Class could not be read as an application class"}}
	}
	if !isBootClass(app, main) {
		return applicationAttestation{}, []Gap{{Stage: stageApp, Subject: main, Reason: "start class is not a Spring Boot application"}}
	}
	return applicationAttestation{app: app, start: main}, nil
}

func manifestStart(app *appjar.App) (string, error) {
	// Only the manifest's main section selects the application.
	// Start-Class is case-insensitive, including for duplicate checks.
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(app.Resources["META-INF/MANIFEST.MF"]))
	main, _, _ := strings.Cut(text, "\n\n")
	main = strings.ReplaceAll(main, "\n ", "")
	var start, launcher string
	starts, launchers := 0, 0
	for _, line := range strings.Split(main, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch {
		case strings.EqualFold(key, "Start-Class"):
			start, starts = strings.TrimSpace(value), starts+1
		case strings.EqualFold(key, "Main-Class"):
			launcher, launchers = strings.TrimSpace(value), launchers+1
		case strings.EqualFold(key, "Class-Path"), strings.EqualFold(key, "Launcher-Agent-Class"):
			if strings.TrimSpace(value) != "" {
				return "", fmt.Errorf("%s can load code outside the supported Boot entry path", key)
			}
		}
	}
	if starts != 1 || start == "" {
		return "", fmt.Errorf("the main manifest must name exactly one non-empty Start-Class")
	}
	switch launcher {
	case "org.springframework.boot.loader.JarLauncher", "org.springframework.boot.loader.WarLauncher",
		"org.springframework.boot.loader.launch.JarLauncher", "org.springframework.boot.loader.launch.WarLauncher":
		if launchers == 1 {
			return strings.ReplaceAll(start, ".", "/"), nil
		}
	}
	return "", fmt.Errorf("Main-Class %q does not uniquely identify the Spring Boot JarLauncher or WarLauncher", launcher)

}

func isBootClass(app *appjar.App, name string) bool {
	e := app.Classes[name]
	if e == nil || e.Class == nil {
		return false
	}
	for _, an := range e.Class.Annotations {
		if an.Visible && (an.TypeName() == annSpringBoot || an.TypeName() == annEnableAuto) {
			return true
		}
	}
	return false
}

// scheduleUnknowns surfaces every method the sweep found annotated
// @Scheduled, including several triggers on one method. The operation
// list keeps one row per method; the unknown says how many triggers
// the class file declares.
func scheduleUnknowns(app *appjar.App, methods []witness.ScheduledMethod) []unknownView {
	var out []unknownView
	for _, m := range methods {
		n := scheduleTriggers(app, m)
		if n < 1 {
			n = 1
		}
		detail := fmt.Sprintf("%d @Scheduled trigger(s) on %s.%s. Whether they are registered depends on scheduling configuration. No boot was run.", n, strings.ReplaceAll(m.Class, "/", "."), m.Method)
		out = append(out, unknownView{Kind: "scheduled", Name: m.Class + "." + m.Method, Class: m.Class, Detail: detail})
	}
	return out
}

func scheduleTriggers(app *appjar.App, m witness.ScheduledMethod) int {
	e := app.Classes[m.Class]
	if e == nil || e.Class == nil {
		return 0
	}
	for _, method := range e.Class.Methods {
		if method.Name == m.Method && method.Descriptor == m.Descriptor {
			return countScheduled(method.Annotations)
		}
	}
	return 0
}

func countScheduled(anns []*classfile.Annotation) int {
	n := 0
	for _, an := range anns {
		switch an.TypeName() {
		case annScheduledNamed:
			n++
		case annSchedules:
			for _, el := range an.Elements {
				if el.Name != "value" {
					continue
				}
				for _, x := range el.Value.Array {
					if x.Annotation != nil && x.Annotation.TypeName() == annScheduledNamed {
						n++
					}
				}
			}
		}
	}
	return n
}

func placeholderUnknown(op spring.Operation) (unknownView, bool) {
	if !strings.Contains(op.Name, "${") && !strings.Contains(op.Name, "#{") {
		return unknownView{}, false
	}
	return unknownView{
		Kind: "configuration-dependent", Name: op.Name, Class: op.Class,
		Detail: "The mapping contains a property placeholder or expression. The path depends on configuration. No boot was run, so this is not a conversion claim.",
	}, true
}

// temporalUnknown is the runtime-evidence unknown for a Temporal
// declaration. It is absent when the namespace, task queue and worker
// package are all literal, and otherwise names each one that is not.
func temporalUnknown(op spring.Operation) (unknownView, bool) {
	detail := "Temporal starter declaration. Active namespace, task queue and worker registration need runtime evidence."
	if f := op.Temporal; f != nil {
		if len(f.Unresolved) == 0 {
			return unknownView{}, false
		}
		var parts []string
		for _, gap := range f.Unresolved {
			parts = append(parts, gap.Fact+" ("+gap.Reason+")")
		}
		detail = "Temporal starter declaration. Unresolved: " + strings.Join(parts, "; ") +
			". Where this declaration is registered needs runtime evidence."
	}
	return unknownView{Kind: "configuration-dependent", Name: op.Name, Class: op.Class, Detail: detail}, true
}

const (
	verdictConvertible = "would_convert"
	verdictBlocked     = "would_not_convert"
	verdictUnconfirmed = "unconfirmed"
)

type assessmentEvidence struct {
	source      sourceAttestation
	application applicationAttestation
	sweep       sweep.BodyAttestation
	discovery   spring.DiscoveryAttestation
	scan        spring.ScanAttestation
	channels    spring.ChannelAttestation
}

func (e assessmentEvidence) missingStages() []string {
	var missing []string
	app := e.application.app
	if !e.source.covers(app) {
		missing = append(missing, stageBuild)
	}
	if app == nil || e.application.start == "" {
		missing = append(missing, stageApp)
	}
	if !e.sweep.Covers(app) {
		missing = append(missing, stageSweep)
	}
	if !e.discovery.Covers(app) {
		missing = append(missing, stageRead)
	}
	if !e.scan.Covers(app, "") || !e.channels.Covers(app) {
		missing = append(missing, stageOwnership)
	}
	return missing
}

type operationEvidence struct {
	op           spring.Operation
	closure      closure.Attestation
	registration spring.RegistrationAttestation
}

// operationVerdict can neither infer success from zero blockers nor
// assume that a missing stage ran. Closure evidence is for this operation
// and this archive only.
func operationVerdict(e assessmentEvidence, op operationEvidence) string {
	// The starter finds a workflow class by its own class path scan
	// over the workflow packages, not the component scan; the
	// registration attestation holds that (spring.temporalFacts).
	componentScanned := op.op.Kind == "workflow" || e.scan.Covers(e.application.app, op.op.Class)
	if len(e.missingStages()) != 0 || !op.registration.Covers(e.application.app, op.op) || !componentScanned {
		return verdictUnconfirmed
	}
	closes, covered := op.closure.Covers(e.application.app, op.op)
	switch {
	case !covered:
		return verdictUnconfirmed
	case closes && e.channels.ExternalConfiguration() != nil:
		return verdictUnconfirmed
	case closes && len(e.scan.PropertySources()) != 0:
		return verdictUnconfirmed
	case closes:
		return verdictConvertible
	default:
		return verdictBlocked
	}
}

func addMissingEvidence(gaps []Gap, stage string) []Gap {
	for _, gap := range gaps {
		if gap.Stage == stage {
			return gaps
		}
	}
	return append(gaps, Gap{Stage: stage, Reason: "no attestation was issued"})
}

func finishReport(rep *tryReport, e assessmentEvidence, operations []operationEvidence, gaps []Gap) error {
	rep.Totals = tryTotals{Operations: len(rep.Operations), SharedBlockers: len(rep.Shared), Unknowns: len(rep.Unknowns)}
	missing := e.missingStages()
	if len(rep.Analyses) != 0 || len(gaps) == 0 {
		for _, stage := range missing {
			gaps = addMissingEvidence(gaps, stage)
		}
	}
	if len(operations) != len(rep.Operations) {
		gaps = append(gaps, Gap{Stage: stageClosure, Reason: "operation evidence does not cover the report inventory"})
	}
	for i, op := range operations {
		if i >= len(rep.Operations) {
			break
		}
		view := rep.Operations[i]
		_, checked := op.closure.Covers(e.application.app, op.op)
		if !checked || view.Name != e.channels.OperationName(op.op) || view.Kind != op.op.Kind ||
			view.Class != op.op.Class || view.Method != op.op.Method {
			gaps = addMissingEvidence(gaps, stageClosure)
		}
	}
	incomplete := len(missing) != 0 || len(gaps) != 0
	for i := range rep.Operations {
		op := &rep.Operations[i]
		op.Verdict = verdictUnconfirmed
		if !incomplete {
			op.Verdict = operationVerdict(e, operations[i])
		}
	}
	temporalQueues(rep)
	rep.Totals.SharedBlockers = len(rep.Shared)
	for i := range rep.Operations {
		op := &rep.Operations[i]
		op.Closes = op.Verdict == verdictConvertible
		op.WouldConvert = op.Closes
		switch op.Verdict {
		case verdictConvertible:
			rep.Totals.WouldConvert++
		case verdictBlocked:
			rep.Totals.WouldNotConvert++
		case verdictUnconfirmed:
			rep.Totals.Unconfirmed++
		}
	}
	rep.Gaps = gaps
	if incomplete {
		rep.Status = "incomplete"
		rep.Diagnostic = gapsText(gaps)
		return fmt.Errorf("incomplete analysis")
	}
	rep.Status = "complete"
	rep.Diagnostic = ""
	return nil
}

// temporalQueues applies the starter's unit of registration to the
// verdicts (🎯T40): a task queue's worker moves to Go only whole, so an
// activity that would convert stays on Java, blocked and named, while
// any other type registered on one of its queues does not convert. A
// workflow never converts until 🎯T39 models the workflow side.
func temporalQueues(rep *tryReport) {
	for changed := true; changed; {
		changed = false
		for i := range rep.Operations {
			op := &rep.Operations[i]
			if op.Kind != "activity" || op.Verdict != verdictConvertible || op.Temporal == nil {
				continue
			}
			for _, q := range op.Temporal.TaskQueues {
				for j := range rep.Operations {
					other := &rep.Operations[j]
					if j == i || other.Temporal == nil || other.Verdict == verdictConvertible || !slices.Contains(other.Temporal.TaskQueues, q) {
						continue
					}
					name := fmt.Sprintf("task queue %s: %s stays on Java, and a queue's worker moves to Go only whole", q, other.Name)
					b := blockerView{Kind: "unmodelled-feature", Name: name, Framework: "temporal", Class: op.Class, Member: op.Method,
						Plain: name + " (" + other.Name + " is " + other.Verdict + ")"}
					op.Blockers = append(op.Blockers, b)
					if op.First == nil {
						first := b
						op.First = &first
					}
					op.Verdict = verdictBlocked
					changed = true
					sharedBlocker(rep, b, op.Name)
				}
			}
		}
	}
}

// sharedBlocker counts a blocker added after the report's tally.
func sharedBlocker(rep *tryReport, b blockerView, op string) {
	for i := range rep.Shared {
		if rep.Shared[i].Kind == b.Kind && rep.Shared[i].Name == b.Name {
			rep.Shared[i].Operations++
			rep.Shared[i].Names = append(rep.Shared[i].Names, op)
			return
		}
	}
	rep.Shared = append(rep.Shared, sharedView{Kind: b.Kind, Name: b.Name, Plain: b.Plain, Operations: 1, Names: []string{op}})
}

// outsideConfigurationGap is the one run-level statement that some
// operations depend on Spring properties that outside configuration can
// override, and that no reference configuration was given. Each such
// operation stays unconfirmed; the properties are not repeated on every
// operation, whose own detail (Temporal facts) already names what it lacks.
func outsideConfigurationGap(properties []string, conditions map[string][]string, operations []operationView) (*Gap, []outsideProperty) {
	var http, temporal int
	for _, op := range operations {
		switch {
		case op.Temporal != nil:
			temporal++
		case op.Kind == "http":
			http++
		}
	}
	var detail []outsideProperty
	var routes, workers []string
	for _, p := range properties {
		if strings.HasPrefix(p, "spring.temporal.") {
			if temporal != 0 {
				workers = append(workers, p)
				detail = append(detail, outsideProperty{Name: p, Operations: temporal})
			}
		} else if http != 0 {
			routes = append(routes, p)
			detail = append(detail, outsideProperty{Name: p, Operations: http})
		}
	}
	// Class-level conditions that read a property: an operation depends on
	// the properties its class (or the class it is nested in) asked for.
	dependent := func(op operationView, classes []string) bool {
		for _, class := range classes {
			if op.Class == class || strings.HasPrefix(op.Class, class+"$") {
				return true
			}
		}
		return false
	}
	var guarded []string
	for p := range conditions {
		guarded = append(guarded, p)
	}
	sort.Strings(guarded)
	classes := map[string]bool{}
	for _, p := range guarded {
		n := 0
		for _, op := range operations {
			if dependent(op, conditions[p]) {
				n++
			}
		}
		for _, c := range conditions[p] {
			classes[c] = true
		}
		detail = append(detail, outsideProperty{Name: p, Operations: n})
	}
	if len(detail) == 0 {
		return nil, nil
	}
	var parts []string
	depends := 0
	for _, op := range operations {
		on := op.Temporal != nil && len(workers) != 0 || op.Temporal == nil && op.Kind == "http" && len(routes) != 0
		for _, p := range guarded {
			on = on || dependent(op, conditions[p])
		}
		if on {
			depends++
		}
	}
	if len(routes) != 0 {
		parts = append(parts, fmt.Sprintf("%s depend on %s", counted(http, "HTTP operation"), strings.Join(routes, ", ")))
	}
	if len(workers) != 0 {
		parts = append(parts, fmt.Sprintf("%s depend on %s", counted(temporal, "Temporal declaration"), strings.Join(workers, ", ")))
	}
	if len(guarded) != 0 {
		parts = append(parts, fmt.Sprintf("%s have conditions on %s", counted(len(classes), "class"), strings.Join(guarded, ", ")))
	}
	return &Gap{Stage: stageConfig, Reason: fmt.Sprintf(
		"%s depend on Spring properties that the environment, command-line arguments, SPRING_APPLICATION_JSON, system properties and files outside the jar can override, and no reference configuration was given: %s. They stay unconfirmed. "+
			"Give the configuration the application starts with: --config-dir DIR (required; an empty directory means no other files), --config-arg ARG, --config-env KEY=VALUE and --config-sysprop KEY=VALUE for java -D (each repeatable).",
		counted(depends, "operation"), strings.Join(parts, "; "))}, detail
}

// outsideEntryNote names, for the run's one configuration gap, the
// properties that can register a family's entry points by name
// (spring.temporal.workers) when no reference configuration was given.
// Such an entry point runs application code no operation accounts for,
// so the note does not depend on the operations the run found.
func outsideEntryNote(entries map[string]string) string {
	if len(entries) == 0 {
		return ""
	}
	var names []string
	for prefix, family := range entries {
		names = append(names, prefix+" ("+family+")")
	}
	sort.Strings(names)
	return "Entry points registered by name through " + strings.Join(names, ", ") +
		" run application code no operation accounts for, and the environment, command-line arguments, SPRING_APPLICATION_JSON, system properties and files outside the jar can set them."
}

// withEntryNote adds the entry-point note to the run's one
// configuration gap, making that gap when there is none.
func withEntryNote(gap *Gap, note string) *Gap {
	switch {
	case note == "":
		return gap
	case gap == nil:
		return &Gap{Stage: stageConfig, Reason: note + " No reference configuration was given. " + configurationFlags}
	}
	gap.Reason += " " + note
	return gap
}

// configurationFlags says how to give the reference configuration.
const configurationFlags = "Give the configuration the application starts with: --config-dir DIR (required; an empty directory means no other files), --config-arg ARG, --config-env KEY=VALUE and --config-sysprop KEY=VALUE for java -D (each repeatable)."

func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if stem, ok := strings.CutSuffix(noun, "y"); ok {
		return fmt.Sprintf("%d %sies", n, stem)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
