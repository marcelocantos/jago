// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/internal/witness"
)

// Gap is one fact a stage could not read or decide.
//
// The rule: "would convert" and "complete" are produced only when every
// stage that bears on that claim returned no gaps. A gap is a named
// reason and a nonzero exit, never a confident verdict. That is what
// makes the whole class impossible: unreadable bytecode, a missing
// class, an archive that is not an application, an unknown that was
// dropped, an application boundary that was not determined, a build
// that did not say which jar it produced.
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

// stage is one analysis step and the gaps it returned. A later stage
// does not erase an earlier gap.
type stage struct {
	name string
	gaps []Gap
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

func loadGaps(err error) []Gap {
	if err == nil {
		return nil
	}
	return []Gap{{Stage: stageLoad, Reason: err.Error()}}
}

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
	annComponentScan  = "org/springframework/context/annotation/ComponentScan"
	annSchedules      = "org/springframework/scheduling/annotation/Schedules"
	annScheduledNamed = "org/springframework/scheduling/annotation/Scheduled"
)

// applicationGaps reports that the archive is not a Spring Boot
// application whose start class was read. Zero operations is a
// complete result only when this stage returns nothing.
func applicationGaps(app *appjar.App) []Gap {
	if _, hasManifest := manifestStart(app); !hasManifest && len(bootClasses(app)) > 1 {
		return []Gap{{Stage: stageApp, Reason: "more than one @SpringBootApplication and no Start-Class; application ownership was not determined"}}
	}
	main, ok := startClass(app)
	if !ok {
		return []Gap{{Stage: stageApp, Reason: "not a Spring Boot application (no @SpringBootApplication class and no readable Start-Class). Zero operations would not be an analysis."}}
	}
	if _, loaded := app.Classes[main]; !loaded {
		return []Gap{{Stage: stageApp, Subject: main, Reason: "Start-Class could not be read"}}
	}
	if !isBootClass(app, main) {
		return []Gap{{Stage: stageApp, Subject: main, Reason: "start class is not a Spring Boot application"}}
	}
	return nil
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

func startClass(app *appjar.App) (string, bool) {
	if main, ok := manifestStart(app); ok {
		return main, true
	}
	boots := bootClasses(app)
	if len(boots) == 1 {
		return boots[0], true
	}
	return "", false
}

func isBootClass(app *appjar.App, name string) bool {
	e := app.Classes[name]
	if e == nil || e.Class == nil {
		return false
	}
	for _, an := range e.Class.Annotations {
		switch an.TypeName() {
		case annSpringBoot, annEnableAuto:
			return true
		}
	}
	return false
}

// ownership is the set of packages the start class's component scan
// covers, or gaps when that set cannot be determined. Controllers
// outside the application archive but inside the scan are a gap: they
// may be routes, and this stage does not decide that they are not.
func ownership(app *appjar.App, ix *spring.Index) (pkgs []string, gaps []Gap) {
	if _, hasManifest := manifestStart(app); !hasManifest && len(bootClasses(app)) > 1 {
		return nil, []Gap{{Stage: stageOwnership, Reason: "more than one @SpringBootApplication and no Start-Class; application ownership was not determined"}}
	}
	main, ok := startClass(app)
	if !ok || app.Classes[main] == nil {
		return nil, []Gap{{Stage: stageOwnership, Subject: main, Reason: "application ownership was not determined: the start class was not read"}}
	}
	pkgs = scanPackages(app, main)
	for _, name := range controllerClasses(app, ix) {
		e := app.Classes[name]
		if e == nil || e.Origin == appjar.OriginApp || !inPackages(name, pkgs) {
			continue
		}
		gaps = append(gaps, Gap{Stage: stageOwnership, Subject: name, Reason: "this controller is in " + e.Origin + ", inside the start class's scan, and not in the application archive. Ownership was not determined, so it was not counted and nothing is claimed to convert."})
	}
	return pkgs, gaps
}

func scanPackages(app *appjar.App, main string) []string {
	e := app.Classes[main]
	var pkgs []string
	if e != nil {
		for _, an := range e.Class.Annotations {
			switch an.TypeName() {
			case annSpringBoot, annComponentScan:
				for _, el := range an.Elements {
					switch el.Name {
					case "scanBasePackages", "scanBasePackageClasses", "basePackages", "basePackageClasses", "value":
						pkgs = append(pkgs, elementPackages(el.Value)...)
					}
				}
			}
		}
	}
	if len(pkgs) == 0 {
		pkgs = []string{pkgOf(main)}
	}
	return pkgs
}

func elementPackages(v classfile.ElementValue) []string {
	switch v.Tag {
	case 's':
		if s, ok := v.Const.(string); ok && s != "" {
			return []string{strings.ReplaceAll(s, ".", "/")}
		}
	case 'c':
		return []string{pkgOf(strings.TrimSuffix(strings.TrimPrefix(v.Class, "L"), ";"))}
	case '[':
		var out []string
		for _, x := range v.Array {
			out = append(out, elementPackages(x)...)
		}
		return out
	}
	return nil
}

func pkgOf(internal string) string {
	if i := strings.LastIndex(internal, "/"); i >= 0 {
		return internal[:i]
	}
	return ""
}

func inPackages(name string, pkgs []string) bool {
	for _, p := range pkgs {
		if p == "" {
			continue
		}
		if name == p || strings.HasPrefix(name, p+"/") {
			return true
		}
	}
	return false
}

func isControllerAnn(ix *spring.Index, anns []*classfile.Annotation) bool {
	if ix.Has(anns, spring.AnnController) || ix.Has(anns, spring.AnnRestController) {
		return true
	}
	for _, an := range anns {
		switch an.TypeName() {
		case spring.AnnController, spring.AnnRestController:
			return true
		}
	}
	return false
}

func controllerClasses(app *appjar.App, ix *spring.Index) []string {
	var out []string
	for name, e := range app.Classes {
		if e == nil || e.Class == nil {
			continue
		}
		if isControllerAnn(ix, e.Class.Annotations) {
			out = append(out, name)
		}
	}
	return out
}

func ownedOperation(class string, pkgs []string) bool {
	return inPackages(class, pkgs)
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

func sweepGaps(rep *sweep.Report) []Gap {
	if rep == nil {
		return nil
	}
	return readGaps(rep.Skipped)
}

// denyConversion clears a positive verdict when any gap bears on the
// report. Other operations stay listed so the reader can see what was
// read, each of them unconfirmed.
func recount(rep *tryReport) {
	rep.Totals.WouldConvert = 0
	rep.Totals.WouldNotConvert = 0
	for _, op := range rep.Operations {
		switch {
		case op.WouldConvert:
			rep.Totals.WouldConvert++
		case op.Verdict == "":
			rep.Totals.WouldNotConvert++
		}
	}
}

func finishReport(rep *tryReport, gaps []Gap) error {
	rep.Gaps = append([]Gap{}, gaps...)
	if len(gaps) > 0 {
		for i := range rep.Operations {
			rep.Operations[i].WouldConvert = false
			rep.Operations[i].Verdict = "unconfirmed"
		}
		rep.Status = "incomplete"
		rep.Diagnostic = gapsText(gaps)
		recount(rep)
		return fmt.Errorf("incomplete analysis")
	}
	recount(rep)
	rep.Status = "complete"
	return nil
}
