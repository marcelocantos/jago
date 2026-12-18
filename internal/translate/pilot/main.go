// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command pilot is the translator's readiness run on a real service:
// it translates the closures of chosen operations of an application
// and writes every diagnostic, grouped and counted, as a Markdown
// report (internal/translate/PILOT-READINESS.md for the pilot
// service).
//
//	GOWORK=off go run ./internal/translate/pilot \
//	    -jar <app.jar> -classpath-file <cp.txt> -release 17 \
//	    -javac-arg=-Amapstruct.defaultComponentModel=spring \
//	    -op 'POST /api/owners' -op 'GET /api/owners' \
//	    -o internal/translate/PILOT-READINESS.md <source root>...
//
// An -op matches an operation whose name ends with it. With no -op
// every operation is taken. The report separates what is the
// translator's to fix (language constructs, JDK members) from
// framework members waiting on their packs, and ends with the errors
// of compiling the emitted Go against this repository's runtime.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pilot:", err)
		os.Exit(1)
	}
}

func run() error {
	var ops, javacArgs multi
	jar := flag.String("jar", "", "the application's built jar")
	cpFile := flag.String("classpath-file", "", "file holding the compile class path")
	release := flag.String("release", "", "javac --release")
	out := flag.String("o", "", "report file (standard output when empty)")
	work := flag.String("work", "", "work directory (a temporary one when empty)")
	title := flag.String("title", "", "what the report calls the application")
	flag.Var(&ops, "op", "operation to include, matched as a suffix of its name (repeatable)")
	flag.Var(&javacArgs, "javac-arg", "extra javac argument (repeatable)")
	flag.Parse()
	if *jar == "" || flag.NArg() == 0 {
		return fmt.Errorf("usage: pilot -jar <app.jar> [-classpath-file f] [-release n] [-javac-arg a] [-op name]... [-o report.md] <source root>...")
	}
	if *work == "" {
		dir, err := os.MkdirTemp("", "jago-pilot-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		*work = dir
	}
	app, err := appjar.Load(*jar, nil)
	if err != nil {
		return err
	}
	var cp []string
	if *cpFile != "" {
		data, err := os.ReadFile(*cpFile)
		if err != nil {
			return err
		}
		for _, p := range strings.FieldsFunc(string(data), func(r rune) bool { return r == os.PathListSeparator || r == '\n' }) {
			if p = strings.TrimSpace(p); p != "" {
				cp = append(cp, p)
			}
		}
	}
	trees := filepath.Join(*work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: flag.Args(), Classpath: cp, OutDir: trees, WorkDir: *work, Release: *release, JavacArgs: javacArgs})
	if err != nil {
		return err
	}
	units, err := frontend.Load(trees)
	if err != nil {
		return err
	}
	m := model.Build(app, units)
	cat, err := packs.LoadCatalog()
	if err != nil {
		return err
	}
	pm, err := packs.LoadModel()
	if err != nil {
		return err
	}

	an := closure.New(app, cat, pm)
	var results []*closure.Result
	for _, op := range an.Ix.Operations() {
		if len(ops) == 0 {
			results = append(results, an.Analyze(op))
			continue
		}
		for _, want := range ops {
			if strings.HasSuffix(op.Name, want) {
				results = append(results, an.Analyze(op))
				break
			}
		}
	}
	if len(results) == 0 {
		return fmt.Errorf("no operation matches %v", []string(ops))
	}
	classSet, methodSet := map[string]bool{}, map[string]bool{}
	for _, r := range results {
		for _, c := range r.Classes {
			classSet[c] = true
		}
		for _, k := range r.Methods {
			methodSet[k] = true
			if i := strings.IndexByte(k, '.'); i > 0 {
				classSet[k[:i]] = true
			}
		}
	}
	// Only classes with source can be translated; the rest of the
	// closure (library classes kept by the analysis) is reported.
	var classes, noSource []string
	for c := range classSet {
		if mc := m.Classes[c]; mc != nil && mc.Tree != nil {
			classes = append(classes, c)
		} else {
			noSource = append(noSource, c)
		}
	}
	sort.Strings(classes)
	sort.Strings(noSource)
	var methods []string
	for k := range methodSet {
		methods = append(methods, k)
	}
	sort.Strings(methods)

	const module = "github.com/marcelocantos/jago"
	args := &translate.Args{Model: m, Packs: pm, Module: module, Classes: classes, Methods: methods}
	res, err := translate.Translate(args)
	if err != nil {
		return err
	}
	// The whole application, for the wider picture.
	var every []string
	for _, n := range m.Names {
		if m.Classes[n].Tree != nil {
			every = append(every, n)
		}
	}
	whole, err := translate.Translate(&translate.Args{Model: m, Packs: pm, Module: module, Classes: every})
	if err != nil {
		return err
	}
	var buildDiags []translate.Diagnostic
	buildNote := ""
	if repo, rerr := repoRoot(); rerr != nil {
		buildNote = "not run: " + rerr.Error()
	} else if buildDiags, err = translate.CheckBuild(args, res, repo, *work); err != nil {
		buildNote = "failed to run: " + err.Error()
	}

	var b strings.Builder
	name := *title
	if name == "" {
		name = filepath.Base(*jar)
	}
	fmt.Fprintf(&b, "# Translator readiness: %s\n\n", name)
	b.WriteString("Generated by `internal/translate/pilot`; do not edit. The command is in [README.md](README.md), \"Readiness run\".\n\n")
	fmt.Fprintf(&b, "Front end: %d units, %d of %d expressions typed, %d of %d calls resolved, %d unresolved.\n\n", sum.Units, sum.ExpressionsTyped, sum.Expressions, sum.CallsResolved, sum.Calls, len(sum.Unresolved))

	b.WriteString("## Operations\n\n| Operation | Handler | Closure methods | Translated | Stubbed | Tainted |\n| --- | --- | --- | --- | --- | --- |\n")
	notEmitted, tainted := set(res.NotEmitted), set(res.Tainted)
	for _, r := range results {
		var ok, stub, taint int
		for _, k := range r.Methods {
			switch {
			case notEmitted[k]:
				stub++
			case tainted[k]:
				taint++
			default:
				if _, emitted := res.Symbols.Methods[k]; emitted {
					ok++
				}
			}
		}
		fmt.Fprintf(&b, "| `%s` | `%s.%s` | %d | %d | %d | %d |\n", r.Operation.Name, dotted(r.Operation.Class), r.Operation.Method, len(r.Methods), ok, stub, taint)
	}
	fmt.Fprintf(&b, "\nUnion of the closures: %d classes with source, %d methods requested; %d translated clean, %d stubbed (a diagnostic in the body), %d tainted (translated, but reaching a stub).\n", len(classes), len(methods), len(methods)-len(res.NotEmitted)-len(res.Tainted), len(res.NotEmitted), len(res.Tainted))
	if len(noSource) > 0 {
		fmt.Fprintf(&b, "\nClosure classes with no source in the given roots (not translated): %s.\n", codeList(noSource))
	}
	b.WriteString("\nA method counts as translated when it has a Go body and nothing it can reach is a stub. Advised methods (transactional, secured) were not marked: the generators pass that list, and it changes only which calls go through `__proxy`.\n")

	isApp := func(name string) bool {
		_, ok := m.Classes[strings.ReplaceAll(name, ".", "/")]
		return ok
	}
	report(&b, "Closures of the operations", res.Diagnostics, pm, isApp)
	b.WriteString("\n## Go build of the emitted closure\n\n")
	switch {
	case buildNote != "":
		b.WriteString(buildNote + "\n")
	case len(buildDiags) == 0:
		b.WriteString("The emitted package compiles against this repository's runtime packages (`go build`, stubs included).\n")
	default:
		fmt.Fprintf(&b, "`go build` rejects the emitted package: %d errors. An error in translated code that calls a pack member is a wrong template in that pack's model, or a gap in the translator; the Java method is named so the member can be found.\n\n", len(buildDiags))
		groups := map[string][]translate.Diagnostic{}
		for _, d := range buildDiags {
			groups[generalise(d.Message)] = append(groups[generalise(d.Message)], d)
		}
		for _, g := range sortedByCount(groups) {
			ds := groups[g]
			fmt.Fprintf(&b, "- %d × `%s`\n", len(ds), g)
			for i, d := range ds {
				if i == 3 {
					fmt.Fprintf(&b, "  - … %d more\n", len(ds)-3)
					break
				}
				fmt.Fprintf(&b, "  - `%s:%d` %s — `%s`\n", d.File, d.Line, where(d), d.Message)
			}
		}
	}
	fmt.Fprintf(&b, "\n# Whole application\n\nEvery class with source (%d classes), every method: %d methods emitted, %d stubbed, %d tainted. This is wider than the pilot needs; it shows what the next operations will meet.\n", len(every), len(whole.Symbols.Methods), len(whole.NotEmitted), len(whole.Tainted))
	report(&b, "Whole application", whole.Diagnostics, pm, isApp)

	if *out == "" {
		fmt.Print(b.String())
		return nil
	}
	return os.WriteFile(*out, []byte(b.String()), 0o644)
}

func repoRoot() (string, error) {
	out, err := child.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/marcelocantos/jago").Output()
	if err != nil {
		return "", fmt.Errorf("go list -m: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func set(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func dotted(s string) string { return strings.ReplaceAll(s, "/", ".") }

func codeList(xs []string) string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = "`" + dotted(x) + "`"
	}
	return strings.Join(out, ", ")
}

func where(d translate.Diagnostic) string {
	if d.Method != "" {
		return "in `" + dotted(d.Method) + "`"
	}
	if d.Class != "" {
		return "in `" + dotted(d.Class) + "`"
	}
	return ""
}

var (
	memberRe = regexp.MustCompile(`^(?:method|constructor|field|member) (\S+) has no pack model entry`)
	typeRe   = regexp.MustCompile(`type (\S+?),? (?:has no pack model entry|which has no pack model entry)`)
	numRe    = regexp.MustCompile(`\b\d+\b`)
)

// generalise drops the parts of a compiler message that differ from
// one site to the next.
func generalise(msg string) string {
	if i := strings.Index(msg, " (in Go func"); i >= 0 {
		msg = msg[:i]
	}
	return numRe.ReplaceAllString(msg, "N")
}

var (
	sigTypeRe    = regexp.MustCompile(`L([A-Za-z_][\w/$]*);?`)
	dottedTypeRe = regexp.MustCompile(`\b((?:[a-z_][\w]*\.)+[A-Z][\w$]*)`)
)

// frameworkType returns a type named in a diagnostic that is neither
// the JDK's nor the application's, or "".
func frameworkType(msg string, isApp func(string) bool) string {
	var names []string
	for _, m := range sigTypeRe.FindAllStringSubmatch(msg, -1) {
		if strings.Contains(m[1], "/") {
			names = append(names, m[1])
		}
	}
	for _, m := range dottedTypeRe.FindAllStringSubmatch(msg, -1) {
		names = append(names, m[1])
	}
	for _, n := range names {
		if !mine(n) && !isApp(n) {
			return n
		}
	}
	return ""
}

// mine reports whether a Java name is the translator's to model: the
// JDK. Everything else belongs to a framework pack.
func mine(name string) bool {
	n := strings.ReplaceAll(name, "/", ".")
	return strings.HasPrefix(n, "java.") || strings.HasPrefix(n, "javax.") && !strings.HasPrefix(n, "javax.sql.") || strings.HasPrefix(n, "jdk.")
}

// packOf names the pack family of a framework name by its package.
func packOf(name string, pm *packs.Model) string {
	n := strings.ReplaceAll(name, ".", "/")
	if i := strings.IndexAny(n, "(:"); i >= 0 {
		n = n[:i]
	}
	// The owner is the name up to its last '/'-separated class part.
	for owner := n; owner != ""; {
		if p, ok := pm.Pack[owner]; ok {
			return p
		}
		i := strings.LastIndexAny(owner, "/.$")
		if i < 0 {
			break
		}
		owner = owner[:i]
	}
	parts := strings.Split(strings.ReplaceAll(name, "/", "."), ".")
	if len(parts) > 3 {
		parts = parts[:3]
	}
	return strings.Join(parts, ".") + ".*"
}

func sortedByCount[T any](groups map[string][]T) []string {
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(groups[keys[i]]) != len(groups[keys[j]]) {
			return len(groups[keys[i]]) > len(groups[keys[j]])
		}
		return keys[i] < keys[j]
	})
	return keys
}

// report writes the diagnostics of one translation, grouped.
func report(b *strings.Builder, scope string, diags []translate.Diagnostic, pm *packs.Model, isApp func(string) bool) {
	constructs := map[string][]translate.Diagnostic{}
	waiting := map[string][]translate.Diagnostic{}
	jdkMembers := map[string][]translate.Diagnostic{}
	fwMembers := map[string]map[string][]translate.Diagnostic{}
	for _, d := range diags {
		switch d.Kind {
		case "unmodelled-member", "unmodelled-type":
			name := ""
			if m := memberRe.FindStringSubmatch(d.Message); m != nil {
				name = m[1]
			} else if m := typeRe.FindStringSubmatch(d.Message); m != nil {
				name = "type " + m[1]
			} else {
				name = d.Message
			}
			bare := strings.TrimPrefix(name, "type ")
			if mine(bare) {
				jdkMembers[name] = append(jdkMembers[name], d)
				continue
			}
			pack := packOf(bare, pm)
			if fwMembers[pack] == nil {
				fwMembers[pack] = map[string][]translate.Diagnostic{}
			}
			fwMembers[pack][name] = append(fwMembers[pack][name], d)
		default:
			key := d.Kind
			if i := strings.Index(d.Message, ":"); i > 0 && i < 40 {
				key += ": " + d.Message[:i]
			}
			// A construct that is refused because of a framework type
			// the packs do not model yet (a lambda for an unmodelled
			// functional interface, a class extending an unmodelled
			// base class, a catch of an unmodelled exception) waits on
			// that pack, not on the translator.
			if fw := frameworkType(d.Message, isApp); fw != "" {
				waiting[packOf(fw, pm)+": "+key] = append(waiting[packOf(fw, pm)+": "+key], d)
				continue
			}
			constructs[key] = append(constructs[key], d)
		}
	}
	fmt.Fprintf(b, "\n## %s: diagnostics\n\n%d diagnostics.\n", scope, len(diags))

	fmt.Fprintf(b, "\n### The translator's: language constructs (%d kinds)\n\n", len(constructs))
	if len(constructs) == 0 {
		b.WriteString("None.\n")
	}
	for _, k := range sortedByCount(constructs) {
		ds := constructs[k]
		fmt.Fprintf(b, "- %d × **%s**\n", len(ds), k)
		seen := map[string]bool{}
		shown := 0
		for _, d := range ds {
			if seen[d.Message] {
				continue
			}
			seen[d.Message] = true
			if shown == 4 {
				b.WriteString("  - …\n")
				break
			}
			shown++
			fmt.Fprintf(b, "  - `%s:%d` %s\n", d.File, d.Line, d.Message)
		}
	}
	fmt.Fprintf(b, "\n### The packs': constructs waiting on a framework type (%d kinds)\n\nThe translator encodes these constructs; each is refused here because the framework type it involves has no model entry yet, or one that does not say how (no `embed` for a base class, no functional method or `lambda:` entry for a callback interface).\n\n", len(waiting))
	if len(waiting) == 0 {
		b.WriteString("None.\n")
	}
	for _, k := range sortedByCount(waiting) {
		ds := waiting[k]
		fmt.Fprintf(b, "- %d × **%s**\n", len(ds), k)
		seen := map[string]bool{}
		for _, d := range ds {
			if seen[d.Message] {
				continue
			}
			seen[d.Message] = true
			fmt.Fprintf(b, "  - `%s:%d` %s\n", d.File, d.Line, d.Message)
		}
	}
	fmt.Fprintf(b, "\n### The translator's: JDK members and types not modelled (%d)\n\n", len(jdkMembers))
	if len(jdkMembers) == 0 {
		b.WriteString("None.\n")
	}
	for _, k := range sortedByCount(jdkMembers) {
		d := jdkMembers[k][0]
		fmt.Fprintf(b, "- %d × `%s` (first at `%s:%d`)\n", len(jdkMembers[k]), dotted(k), d.File, d.Line)
	}
	total := 0
	for _, g := range fwMembers {
		total += len(g)
	}
	fmt.Fprintf(b, "\n### The packs': framework members and types not modelled (%d)\n\n", total)
	if total == 0 {
		b.WriteString("None.\n")
	}
	var packNames []string
	for p := range fwMembers {
		packNames = append(packNames, p)
	}
	sort.Strings(packNames)
	for _, p := range packNames {
		g := fwMembers[p]
		n := 0
		for _, ds := range g {
			n += len(ds)
		}
		fmt.Fprintf(b, "**%s** (%d members, %d uses)\n\n", p, len(g), n)
		for _, k := range sortedByCount(g) {
			d := g[k][0]
			fmt.Fprintf(b, "- %d × `%s` (first at `%s:%d`)\n", len(g[k]), dotted(k), d.File, d.Line)
		}
		b.WriteString("\n")
	}
}
