// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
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
	main, inManifest := manifestStart(app)
	if !inManifest {
		boots := bootClasses(app)
		if len(boots) != 1 {
			return applicationAttestation{}, []Gap{{Stage: stageApp, Reason: fmt.Sprintf("expected one @SpringBootApplication or a Start-Class, found %d Spring Boot application classes", len(boots))}}
		}
		main = boots[0]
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

func manifestStart(app *appjar.App) (string, bool) {
	mf, ok := app.Resources["META-INF/MANIFEST.MF"]
	if !ok {
		return "", false
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(mf), "\r\n", "\n"), "\n ", "")
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(line, "Start-Class:"); ok {
			return strings.ReplaceAll(strings.TrimSpace(v), ".", "/"), true
		}
	}
	return "", false
}

func bootClasses(app *appjar.App) []string {
	var out []string
	for _, n := range app.AppClasses() {
		if isBootClass(app, n) {
			out = append(out, n)
		}
	}
	return out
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
	if !strings.Contains(op.Path, "${") && !strings.Contains(op.Name, "${") {
		return unknownView{}, false
	}
	return unknownView{
		Kind: "configuration-dependent", Name: op.Name, Class: op.Class,
		Detail: "The mapping contains a ${…} placeholder. The path depends on configuration. No boot was run, so this is not a conversion claim.",
	}, true
}

func dynamicRefUnknowns(app *appjar.App) []unknownView {
	var out []unknownView
	seen := map[string]bool{}
	for _, name := range app.AppClasses() {
		e := app.Classes[name]
		if e == nil || e.Class == nil {
			continue
		}
		for _, m := range e.Class.Methods {
			if m.Code == nil {
				continue
			}
			for _, r := range m.Code.Refs {
				owner := r.Member.Owner
				if r.Member.Name != "registerMapping" {
					continue
				}
				if !strings.Contains(owner, "HandlerMapping") && !strings.Contains(owner, "HandlerMethodMapping") {
					continue
				}
				key := name + "." + m.Name
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, unknownView{
					Kind: "dynamic", Name: key, Class: name,
					Detail: "Calls " + strings.ReplaceAll(owner, "/", ".") + ".registerMapping. Routes registered that way are not in the static list. No boot was run.",
				})
			}
		}
	}
	return out
}

const (
	verdictConvertible = "would_convert"
	verdictBlocked     = "would_not_convert"
	verdictUnconfirmed = "unconfirmed"
)

type assessmentEvidence struct {
	source      jarSource
	application applicationAttestation
	sweep       sweep.BodyAttestation
	discovery   spring.DiscoveryAttestation
	scan        spring.ScanAttestation
}

func (e assessmentEvidence) missingStages() []string {
	var missing []string
	app := e.application.app
	if !e.source.checked() {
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
	if !e.scan.Covers(app, "") {
		missing = append(missing, stageOwnership)
	}
	return missing
}

type operationEvidence struct {
	op           spring.Operation
	closure      closure.Attestation
	registration bool
}

// operationVerdict can neither infer success from zero blockers nor
// assume that a missing stage ran. Closure evidence is for this operation
// and this archive only.
func operationVerdict(e assessmentEvidence, op operationEvidence) string {
	if len(e.missingStages()) != 0 || !op.registration ||
		!e.scan.Covers(e.application.app, op.op.Class) {
		return verdictUnconfirmed
	}
	closes, covered := op.closure.Covers(e.application.app, op.op)
	switch {
	case !covered:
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
		if !checked || view.Name != op.op.Name || view.Kind != op.op.Kind ||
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
	return nil
}
