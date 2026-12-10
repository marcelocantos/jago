// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// TestModelProbeEveryMember writes a probe for every member of every
// type packs/models/spring-security.yaml models (each overload of a
// member modelled by its bare name, each lambda entry, each constant),
// compiles it against real Spring Security with javac, runs the real
// translator over it and builds the Go against this pack. A member is
// either clean (it translates and builds), blocked (its signature names
// a type that another pack must model: the servlet API, for instance),
// or a failure of this pack's model. Failures fail the test.
//
// The probe is generated from the class files (javap), so a model entry
// that names no member of the class fails as well.
//
// It also starts from the other side (the review of round 2 found
// eight form-login members the README claimed and the model lacked,
// which a probe of declared entries cannot see): for every configurer
// and DSL type the pack claims (claimedTypes), every public member of
// the real class on each line, its own and inherited, is probed. Each
// must translate and build, or be listed in
// testdata/members/refused.tsv with the outcome the translator gives
// it there (its diagnostic), on exactly the lines the table names. A
// row that no longer holds fails too. JAGO_SECURITY_WRITE_REFUSALS=1
// rewrites the table from what was measured, for review.
func TestModelProbeEveryMember(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the recorder and runs javac")
	}
	if _, err := jdk.Home(); err != nil {
		t.Fatalf("the translator's front end needs a JDK: %v", err)
	}
	// A member may exist on one line only (and() and authorizeRequests()
	// on 6.5; DaoAuthenticationProvider() too): it is probed where it
	// exists, and a model entry that names a member of no line fails.
	missing := map[string]int{}
	measured := map[string]*refusalRow{} // type+"\t"+member -> outcome and lines
	boots := probeBoots
	if only := os.Getenv("JAGO_SECURITY_PROBE_BOOTS"); only != "" {
		// Diagnosis only: the refusal table is checked on every line.
		boots = strings.Split(only, ",")
	}
	for _, boot := range boots {
		t.Run(boot, func(t *testing.T) {
			unmatched, refusals := modelProbe(t, boot)
			for _, u := range unmatched {
				missing[u]++
			}
			for key, outcome := range refusals {
				row := measured[key]
				if row == nil {
					typ, member, _ := strings.Cut(key, "\t")
					row = &refusalRow{typ: typ, member: member, outcome: map[string]string{}}
					measured[key] = row
				}
				row.outcome[lineOf(boot)] = outcome
			}
		})
	}
	var keys []string
	for k := range missing {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if missing[k] == len(probeBoots) {
			t.Errorf("model entry names no member of the class on any line: %s", k)
		} else {
			t.Logf("model entry names a member some lines lack: %s", k)
		}
	}
	if t.Failed() || len(boots) != len(probeBoots) {
		return
	}
	checkRefusalTable(t, measured)
}

// probeBoots are the Spring Boot lines the probe compiles against: one
// for each Spring Security line the pack claims.
var probeBoots = allBoots

func lineOf(boot string) string {
	switch {
	case strings.HasPrefix(boot, "3.5."):
		return "6.5"
	case strings.HasPrefix(boot, "4.0."):
		return "7.0"
	case strings.HasPrefix(boot, "4.1."):
		return "7.1"
	case strings.HasPrefix(boot, "4.2."):
		return "7.2"
	}
	panic("no Spring Security line for Boot " + boot)
}

// claimedTypes are the configurer and DSL types README.md claims: what
// an application's security configuration calls. Every public member
// of each, on each line, is accounted for (TestModelProbeEveryMember).
// Every model type under config/annotation/ must be here
// (TestClaimedTypesCoverModel), so a configurer cannot be added to the
// model without its members being enumerated.
var claimedTypes = []string{
	"org/springframework/security/config/annotation/web/builders/HttpSecurity",
	"org/springframework/security/config/annotation/web/builders/HttpSecurity$RequestMatcherConfigurer",
	"org/springframework/security/config/annotation/web/configurers/AuthorizeHttpRequestsConfigurer$AuthorizationManagerRequestMatcherRegistry",
	"org/springframework/security/config/annotation/web/configurers/AuthorizeHttpRequestsConfigurer$AuthorizedUrl",
	"org/springframework/security/config/annotation/web/configurers/ExpressionUrlAuthorizationConfigurer$ExpressionInterceptUrlRegistry",
	"org/springframework/security/config/annotation/web/configurers/ExpressionUrlAuthorizationConfigurer$AuthorizedUrl",
	"org/springframework/security/config/annotation/web/configurers/AbstractHttpConfigurer",
	"org/springframework/security/config/annotation/web/configurers/CsrfConfigurer",
	"org/springframework/security/config/annotation/web/configurers/CorsConfigurer",
	"org/springframework/security/config/annotation/web/configurers/HttpBasicConfigurer",
	"org/springframework/security/config/annotation/web/configurers/SessionManagementConfigurer",
	"org/springframework/security/config/annotation/web/configurers/ExceptionHandlingConfigurer",
	"org/springframework/security/config/annotation/web/configurers/AnonymousConfigurer",
	"org/springframework/security/config/annotation/web/configurers/LogoutConfigurer",
	"org/springframework/security/config/annotation/web/configurers/RequestCacheConfigurer",
	"org/springframework/security/config/annotation/web/configurers/FormLoginConfigurer",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$ContentTypeOptionsConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$XXssConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$CacheControlConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$HstsConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$FrameOptionsConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$ContentSecurityPolicyConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$ReferrerPolicyConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$PermissionsPolicyConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$CrossOriginOpenerPolicyConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$CrossOriginEmbedderPolicyConfig",
	"org/springframework/security/config/annotation/web/configurers/HeadersConfigurer$CrossOriginResourcePolicyConfig",
	"org/springframework/security/config/annotation/authentication/builders/AuthenticationManagerBuilder",
	"org/springframework/security/config/annotation/authentication/configurers/provisioning/JdbcUserDetailsManagerConfigurer",
	"org/springframework/security/config/annotation/authentication/configurers/userdetails/DaoAuthenticationConfigurer",
	"org/springframework/security/config/annotation/authentication/configuration/AuthenticationConfiguration",
	"org/springframework/security/web/servlet/util/matcher/PathPatternRequestMatcher",
	"org/springframework/security/web/servlet/util/matcher/PathPatternRequestMatcher$Builder",
	"org/springframework/security/web/csrf/CookieCsrfTokenRepository",
	"org/springframework/security/web/csrf/HttpSessionCsrfTokenRepository",
	"org/springframework/security/web/csrf/CsrfTokenRequestAttributeHandler",
	"org/springframework/security/web/csrf/XorCsrfTokenRequestAttributeHandler",
}

// refusalRow is one row of testdata/members/refused.tsv: a public
// member of a claimed type that does not translate, with the outcome
// on each line where it exists.
type refusalRow struct {
	typ, member string
	outcome     map[string]string // line -> outcome
}

var refusalTable = filepath.Join("testdata", "members", "refused.tsv")

// checkRefusalTable compares what was measured with the committed
// table: same rows, same outcome on the same lines.
func checkRefusalTable(t *testing.T, measured map[string]*refusalRow) {
	t.Helper()
	format := func(r *refusalRow) string {
		// Lines sharing an outcome are grouped: "6.5,7.0<TAB>outcome".
		byOutcome := map[string][]string{}
		for line, o := range r.outcome {
			byOutcome[o] = append(byOutcome[o], line)
		}
		var parts []string
		for o, lines := range byOutcome {
			sort.Strings(lines)
			parts = append(parts, strings.Join(lines, ",")+"\t"+r.typ+"\t"+r.member+"\t"+o)
		}
		sort.Strings(parts)
		return strings.Join(parts, "\n")
	}
	var got []string
	for _, r := range measured {
		got = append(got, format(r))
	}
	sort.Strings(got)
	if os.Getenv("JAGO_SECURITY_WRITE_REFUSALS") != "" {
		head := "# The public members of the configurer and DSL types rt/security claims\n" +
			"# (modelprobe_test.go, claimedTypes) that do not translate, measured by\n" +
			"# TestModelProbeEveryMember on each Spring Security line: what the real\n" +
			"# translator does with a call to each. Every other public member of those\n" +
			"# types translates and builds. Do not edit by hand: the test rewrites it\n" +
			"# with JAGO_SECURITY_WRITE_REFUSALS=1 and fails when it differs.\n" +
			"#\n" +
			"# lines\ttype\tmember (name and parameters)\toutcome\n"
		if err := os.MkdirAll(filepath.Dir(refusalTable), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(refusalTable, []byte(head+strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: %d members", refusalTable, len(got))
		return
	}
	data, err := os.ReadFile(refusalTable)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			want[line] = true
		}
	}
	have := map[string]bool{}
	for _, g := range got {
		for _, line := range strings.Split(g, "\n") {
			have[line] = true
			if !want[line] {
				t.Errorf("a public member of a claimed type is neither modelled and built nor in %s as measured:\n\t%s", refusalTable, line)
			}
		}
	}
	for line := range want {
		if !have[line] {
			t.Errorf("%s lists what no longer holds (the member translates now, or its outcome or lines changed):\n\t%s", refusalTable, line)
		}
	}
	t.Logf("%d public members of %d claimed types refused, as %s lists", len(have), len(claimedTypes), refusalTable)
}

func modelProbe(t *testing.T, boot string) (unmatched []string, refusals map[string]string) {
	refusals = map[string]string{}
	lib, err := sectest.RecorderLib(filepath.Join("testdata", "recorder"), boot)
	if err != nil {
		t.Fatal(err)
	}
	jars, err := filepath.Glob(filepath.Join(lib, "*.jar"))
	if err != nil {
		t.Fatal(err)
	}
	var cp []string
	for _, j := range jars {
		if filepath.Base(j) != "recorder.jar" {
			cp = append(cp, j)
		}
	}
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for name, typ := range pm.Types {
		if pm.Pack[name] == "spring-security" && !typ.AllMembers && len(typ.Members) > 0 {
			types = append(types, name)
		}
	}
	sort.Strings(types)

	classes := newClassFiles(t, cp)
	var probes []*probe
	for _, typ := range types {
		keys := make([]string, 0, len(pm.Types[typ].Members))
		for k := range pm.Types[typ].Members {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			ps := classes.probesFor(typ, key)
			if len(ps) == 0 {
				unmatched = append(unmatched, typ+"."+key)
			}
			probes = append(probes, ps...)
		}
	}
	// Every public member of each claimed type, as the line has it.
	claimed := 0
	for _, typ := range claimedTypes {
		if classes.get(typ) == nil {
			continue // a type of another line (authorizeRequests' on 7)
		}
		for _, key := range classes.publicMembers(typ) {
			ps := classes.probesFor(typ, key)
			if len(ps) == 0 {
				t.Errorf("no probe for the public member %s.%s", typ, key)
				continue
			}
			for _, p := range ps {
				p.claimed = typ + "\t" + key
			}
			claimed++
			probes = append(probes, ps...)
		}
	}

	work := t.TempDir()
	if dir := os.Getenv("JAGO_SECURITY_PROBE_OUT"); dir != "" {
		work = filepath.Join(dir, boot)
	}
	src := filepath.Join(work, "src")
	// javac drops a probe it cannot compile (a signature this generator
	// cannot write); each one dropped is reported, not hidden.
	for round := 0; ; round++ {
		if err := writeProbes(src, probes); err != nil {
			t.Fatal(err)
		}
		bad := javacErrors(t, src, cp, filepath.Join(work, "javac-check"))
		if len(bad) == 0 {
			break
		}
		if round > 5 {
			t.Fatalf("javac keeps failing: %v", bad)
		}
		var kept []*probe
		for _, p := range probes {
			if msg, ok := bad[p.id]; ok {
				if strings.Contains(msg, "is not abstract and does not override abstract method") {
					// The constructor of an abstract class whose abstract
					// methods take servlet types: an application subclass
					// can only be written once another pack models them.
					t.Logf("probe for %s %s blocked: %s", p.owner, p.member, msg)
					continue
				}
				if p.claimed != "" {
					// The generator could not write a call javac accepts.
					// Acceptable only for a member the model does not
					// have, which the translator refuses by construction.
					if classes.modelled(pm, p.owner, p.member) {
						t.Errorf("the public member %s %s is modelled and no probe of it compiles: %s\n%s", p.owner, p.member, msg, p.java)
					} else {
						refusals[p.claimed] = "unmodelled (no probe compiles: " + javacReason(msg) + ")"
					}
					continue
				}
				t.Errorf("probe for %s %s could not be compiled: %s\n%s", p.owner, p.member, msg, p.java)
				continue
			}
			kept = append(kept, p)
		}
		probes = kept
	}

	out := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{src}, Classpath: cp, OutDir: out, WorkDir: filepath.Join(work, "javac")})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("javac left %d expressions unresolved: %v", len(sum.Unresolved), sum.Unresolved)
	}
	units, err := frontend.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
	if err != nil {
		t.Fatal(err)
	}
	m := model.Build(app, units)
	var names []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, "mprobe/") && m.Classes[n].Tree != nil {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Package: "app", Classes: names}
	res, err := translate.Translate(args)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]*probe{}
	for _, p := range probes {
		byID[p.id] = p
	}
	blocked := map[string][]string{} // foreign type -> members
	failed := 0
	report := func(d translate.Diagnostic, stage string) {
		p := byID[probeID.FindString(d.Method)]
		if p == nil {
			p = byID[probeID.FindString(strings.TrimPrefix(d.Class, "mprobe/Probe"))]
		}
		if p == nil {
			failed++
			t.Errorf("%s outside any probe: %s %s: %s", stage, d.Class, d.Method, d.Message)
			return
		}
		if p.claimed != "" && stage == "translate" {
			// A public member of a claimed type: its outcome is what the
			// refusal table must list.
			msg := probeID.ReplaceAllString(d.Message, "p")
			if prev := refusals[p.claimed]; prev != "" && !strings.Contains(prev, msg) {
				msg = prev + " | " + d.Kind + ": " + msg
			} else {
				msg = d.Kind + ": " + msg
			}
			refusals[p.claimed] = msg
			p.refused = true
			return
		}
		if foreign := foreignType(d.Message, pm); foreign != "" {
			blocked[foreign] = append(blocked[foreign], p.owner+"."+p.member)
			p.blocked = true
			return
		}
		failed++
		p.failed = true
		t.Errorf("%s: %s %s: %s: %s", stage, p.owner, p.member, d.Kind, d.Message)
	}
	for _, d := range res.Diagnostics {
		report(d, "translate")
	}
	scratch, err := os.MkdirTemp("", "jago-security-modelprobe-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(scratch)
	diags, err := translate.CheckBuild(args, res, filepath.Join("..", ".."), scratch)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		report(d, "go build")
	}
	clean, refused := 0, 0
	for _, p := range probes {
		switch {
		case p.refused:
			refused++
		case !p.blocked && !p.failed:
			clean++
		}
	}
	var foreign []string
	for f := range blocked {
		foreign = append(foreign, f)
	}
	sort.Strings(foreign)
	for _, f := range foreign {
		t.Logf("blocked on %s (another pack's model): %d probes, e.g. %s", f, len(blocked[f]), blocked[f][0])
	}
	t.Logf("Boot %s: %d model members, %d probes: %d translate and build, %d blocked on other packs' types, %d refused (claimed members not modelled), %d failed; %d members absent on this line",
		boot, countMembers(pm, types), len(probes), clean, len(probes)-clean-failed-refused, refused, failed, len(unmatched))
	t.Logf("Boot %s: %d public members of %d claimed types probed; %d refused", boot, claimed, len(claimedTypes), len(refusals))
	return unmatched, refusals
}

var probeID = regexp.MustCompile(`p[0-9]+\b|p[0-9]+$`)

func countMembers(pm *packs.Model, types []string) int {
	n := 0
	for _, t := range types {
		n += len(pm.Types[t].Members)
	}
	return n
}

// foreignType names the type a diagnostic blames when it is not one of
// this pack's (a jakarta.servlet type, a JDK type no pack models): such
// a probe is blocked on another pack, not a defect of this one.
func foreignType(msg string, pm *packs.Model) string {
	for _, f := range regexp.MustCompile(`[a-z][a-z0-9_]*(?:[./][a-z][a-z0-9_]*)+[./][A-Z][A-Za-z0-9_$]*`).FindAllString(msg, -1) {
		name := strings.ReplaceAll(f, ".", "/")
		if pm.Pack[name] == "spring-security" {
			continue
		}
		if strings.HasPrefix(name, "org/springframework/security/") {
			continue
		}
		if strings.HasPrefix(name, "jakarta/") || strings.HasPrefix(name, "java/") || strings.HasPrefix(name, "org/springframework/") {
			return name
		}
	}
	return ""
}

// probe is one generated method exercising one member.
type probe struct {
	id, owner, member string
	java              string // the method's source
	blocked, failed   bool
	// claimed is "type\tmember" for the probe of a public member of a
	// claimed type; refused, that the translator refused it.
	claimed string
	refused bool
}

func writeProbes(dir string, probes []*probe) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	pkg := filepath.Join(dir, "mprobe")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		return err
	}
	// Several classes, so one class's size stays reasonable.
	const per = 60
	for i := 0; i < len(probes); i += per {
		end := min(i+per, len(probes))
		var b strings.Builder
		fmt.Fprintf(&b, "package mprobe;\n\n@SuppressWarnings({\"unchecked\", \"rawtypes\", \"deprecation\", \"removal\"})\npublic class Probe%d {\n", i/per)
		for _, p := range probes[i:end] {
			fmt.Fprintf(&b, "    // %s %s\n%s\n", p.owner, p.member, p.java)
		}
		b.WriteString("}\n")
		if err := os.WriteFile(filepath.Join(pkg, fmt.Sprintf("Probe%d.java", i/per)), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

var javacLine = regexp.MustCompile(`(?m)^(.*Probe\d+\.java):(\d+): error: (.*)$`)

// javacErrors compiles the probe and returns, by probe id, the errors
// javac reports inside each probe.
func javacErrors(t *testing.T, src string, cp []string, outDir string) map[string]string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(src, "mprobe", "*.java"))
	home, err := jdk.Home()
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"-proc:none", "-nowarn", "-Xmaxerrs", "10000", "-d", outDir, "-cp", strings.Join(cp, string(os.PathListSeparator))}, files...)
	out, err := exec.Command(filepath.Join(home, "bin", "javac"), args...).CombinedOutput()
	if err == nil {
		return nil
	}
	bad := map[string]string{}
	for _, m := range javacLine.FindAllStringSubmatch(string(out), -1) {
		data, rerr := os.ReadFile(m[1])
		if rerr != nil {
			t.Fatal(rerr)
		}
		lines := strings.Split(string(data), "\n")
		n, _ := strconv.Atoi(m[2])
		// The probe a line belongs to is the last "static ... pN(" above it.
		for i := n - 1; i >= 0 && i < len(lines); i-- {
			if id := probeDecl.FindStringSubmatch(lines[i]); id != nil {
				p := id[1] + id[2]
				if _, seen := bad[p]; !seen {
					bad[p] = m[3]
				}
				break
			}
		}
	}
	if len(bad) == 0 {
		t.Fatalf("javac failed outside the probes:\n%s", out)
	}
	return bad
}

// probeDecl finds the probe a line belongs to: its method, or the
// class a constructor or protected-member probe declares.
var probeDecl = regexp.MustCompile(`^    (?:static (?:abstract )?class [AS](p\d+) |(?:static |public static ).* (p\d+)\()`)

// classFiles reads class signatures with javap.
type classFiles struct {
	t     *testing.T
	cp    []string
	cache map[string]*classInfo
	next  int
	// inner maps a nested class (a$b) to the source form its uses
	// show, when its outer class is generic: "a<H>.b".
	inner map[string]string
}

type classInfo struct {
	name       string // internal name
	header     string
	typeParams []string // names
	bounds     []string
	supers     []string // source text of extends / implements types, type arguments included
	members    []member
	isAbstract bool
	isIface    bool
}

type member struct {
	static, ctor, field bool
	name, descriptor    string
	decl                string // the javap declaration line, without the trailing ';'
}

func newClassFiles(t *testing.T, cp []string) *classFiles {
	return &classFiles{t: t, cp: cp, cache: map[string]*classInfo{}, inner: map[string]string{}}
}

var innerUse = regexp.MustCompile(`([a-z][\w.]*\.[A-Z][\w$]*)<[^<>]*(?:<[^<>]*>[^<>]*)*>\.([A-Z]\w*)`)

func (c *classFiles) get(internal string) *classInfo {
	if ci, ok := c.cache[internal]; ok {
		return ci
	}
	home, err := jdk.Home()
	if err != nil {
		c.t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(home, "bin", "javap"), "-p", "-s", "-cp", strings.Join(c.cp, string(os.PathListSeparator)),
		strings.ReplaceAll(internal, "/", ".")).CombinedOutput()
	if err != nil {
		c.cache[internal] = nil
		return nil
	}
	ci := &classInfo{name: internal}
	lines := strings.Split(string(out), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		for _, m := range innerUse.FindAllStringSubmatch(line, -1) {
			outer := strings.ReplaceAll(m[1], ".", "/")
			key := outer + "$" + m[2]
			if _, ok := c.inner[key]; !ok {
				c.inner[key] = m[0]
			}
		}
		switch {
		case strings.HasPrefix(line, "Compiled from"), line == "", line == "}":
		case ci.header == "":
			ci.header = strings.TrimSuffix(line, " {")
			ci.isAbstract = strings.Contains(" "+ci.header, " abstract ")
			ci.isIface = strings.Contains(" "+ci.header, " interface ")
			parseHeader(ci)
		case strings.HasPrefix(line, "descriptor:"):
		default:
			decl := strings.TrimSuffix(line, ";")
			if i+1 >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i+1]), "descriptor:") {
				continue
			}
			desc := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i+1]), "descriptor:"))
			i++
			// javap -p lists every member (a package-private class shows
			// nothing otherwise): keep what a subclass or caller can use.
			if !strings.HasPrefix(decl, "public ") && !strings.HasPrefix(decl, "protected ") {
				continue
			}
			mb := member{decl: decl, descriptor: desc, static: strings.Contains(" "+decl, " static ")}
			head, _, isMethod := strings.Cut(decl, "(")
			if !isMethod {
				mb.field = true
				fs := strings.Fields(decl)
				mb.name = fs[len(fs)-1]
			} else {
				fs := strings.Fields(head)
				name := fs[len(fs)-1]
				if strings.ReplaceAll(name, ".", "/") == internal || strings.HasSuffix(strings.ReplaceAll(name, ".", "/"), "/"+lastName(internal)) || name == strings.ReplaceAll(internal, "/", ".") {
					mb.ctor, mb.name = true, "<init>"
				} else {
					mb.name = name
				}
			}
			ci.members = append(ci.members, mb)
		}
	}
	if !strings.Contains(ci.header, strings.ReplaceAll(internal, "/", ".")) {
		// javap found a nested class under another spelling of its name.
		ci = nil
	}
	c.cache[internal] = ci
	return ci
}

func lastName(internal string) string { return internal[strings.LastIndexByte(internal, '/')+1:] }

// parseHeader reads the type parameters and the supertypes of a class
// header ("public class a.B<H extends ...> extends a.C<H> implements a.D").
func parseHeader(ci *classInfo) {
	h := ci.header
	dotted := strings.ReplaceAll(ci.name, "/", ".")
	i := strings.Index(h, dotted)
	if i < 0 {
		return
	}
	rest := h[i+len(dotted):]
	if strings.HasPrefix(rest, "<") {
		end := matchAngle(rest)
		for _, p := range splitTop(rest[1:end]) {
			name, bound, _ := strings.Cut(strings.TrimSpace(p), " extends ")
			ci.typeParams = append(ci.typeParams, name)
			ci.bounds = append(ci.bounds, bound)
		}
		rest = rest[end+1:]
	}
	for _, kw := range []string{" extends ", " implements "} {
		j := strings.Index(rest, kw)
		if j < 0 {
			continue
		}
		part := rest[j+len(kw):]
		if k := strings.Index(part, " implements "); k >= 0 && kw == " extends " {
			part = part[:k]
		}
		for _, s := range splitTop(part) {
			ci.supers = append(ci.supers, strings.TrimSpace(s))
		}
	}
}

func matchAngle(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			depth++
		case '>':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s) - 1
}

func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<', '(':
			depth++
		case '>', ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	if strings.TrimSpace(s[start:]) != "" {
		out = append(out, s[start:])
	}
	return out
}

// concrete is the type argument a probe gives a class type variable:
// HttpSecurity for the builder of a configurer, the bound otherwise.
func concrete(bound, name string) string {
	switch {
	case strings.Contains(bound, "ProviderManagerBuilder"):
		return "org.springframework.security.config.annotation.authentication.builders.AuthenticationManagerBuilder"
	case strings.Contains(bound, "HttpSecurityBuilder"), strings.Contains(bound, "SecurityBuilder"):
		return "org.springframework.security.config.annotation.web.builders.HttpSecurity"
	case name != "" && wordRe(name).MatchString(bound):
		// A self-referential variable (T extends X<T, B>).
		return "?"
	case bound == "":
		return "java.lang.Object"
	}
	if i := strings.IndexByte(bound, '<'); i >= 0 {
		return bound[:i]
	}
	return bound
}

var wordRe = func(w string) *regexp.Regexp { return regexp.MustCompile(`\b` + regexp.QuoteMeta(w) + `\b`) }

func substitute(s string, vars map[string]string) string {
	for k, v := range vars {
		s = wordRe(k).ReplaceAllLiteralString(s, v)
	}
	return s
}

// sourceType is the Java source form of a class with its type
// variables made concrete.
func (c *classFiles) sourceType(internal string) (string, map[string]string) {
	ci := c.get(internal)
	vars := map[string]string{}
	if ci == nil {
		return strings.ReplaceAll(strings.ReplaceAll(internal, "/", "."), "$", "."), vars
	}
	if use, ok := c.inner[internal]; ok {
		// An inner class of a generic outer: Outer<HttpSecurity>.Inner.
		outer := internal[:strings.LastIndexByte(internal, '$')]
		oci := c.get(outer)
		ovars := map[string]string{}
		if oci != nil {
			for i, p := range oci.typeParams {
				ovars[p] = concrete(oci.bounds[i], p)
			}
		}
		_ = use
		ot, _ := c.sourceType(outer)
		name := ot + "." + internal[strings.LastIndexByte(internal, '$')+1:]
		for k, v := range ovars {
			vars[k] = v
		}
		return c.withParams(name, ci, vars), vars
	}
	name := strings.ReplaceAll(strings.ReplaceAll(internal, "/", "."), "$", ".")
	return c.withParams(name, ci, vars), vars
}

func (c *classFiles) withParams(name string, ci *classInfo, vars map[string]string) string {
	if len(ci.typeParams) == 0 {
		return name
	}
	var args []string
	for i, p := range ci.typeParams {
		v := concrete(substitute(ci.bounds[i], vars), p)
		vars[p] = v
		args = append(args, v)
	}
	return name + "<" + strings.Join(args, ", ") + ">"
}

// lookup finds the members of a class and its supertypes with a name,
// each with the substitution that makes its declaration concrete.
func (c *classFiles) lookup(internal string, vars map[string]string, match func(member) bool, seen map[string]bool) []found {
	if seen[internal] {
		return nil
	}
	seen[internal] = true
	ci := c.get(internal)
	if ci == nil {
		return nil
	}
	var out []found
	for _, m := range ci.members {
		if match(m) {
			out = append(out, found{m, vars, ci})
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, s := range ci.supers {
		sup, svars := c.superOf(s, vars)
		if sup == "" {
			continue
		}
		out = append(out, c.lookup(sup, svars, match, seen)...)
	}
	return out
}

// toInternal turns a source class name (a.b.C.D for a nested class)
// into an internal name, trying nested forms.
func toInternal(src string, c *classFiles) string {
	parts := strings.Split(src, ".")
	for i := len(parts) - 1; i > 0; i-- {
		name := strings.Join(parts[:i], "/") + "/" + strings.Join(parts[i:], "$")
		if c.get(name) != nil {
			return name
		}
	}
	return strings.ReplaceAll(src, ".", "/")
}

type found struct {
	m    member
	vars map[string]string
	in   *classInfo
}

// methodParts splits a javap method declaration into its modifiers'
// type parameters, return type, name and parameter types.
func methodParts(decl string) (typeParams, ret, name string, params []string, protected bool) {
	head, rest, _ := strings.Cut(decl, "(")
	paramText, _, _ := strings.Cut(rest, ")")
	for _, p := range splitTop(paramText) {
		params = append(params, strings.TrimSpace(p))
	}
	for {
		trimmed := false
		for _, mod := range []string{"public ", "protected ", "static ", "final ", "default ", "abstract ", "synchronized ", "native "} {
			if strings.HasPrefix(head, mod) {
				protected = protected || mod == "protected "
				head = strings.TrimPrefix(head, mod)
				trimmed = true
			}
		}
		if !trimmed {
			break
		}
	}
	if strings.HasPrefix(head, "<") {
		end := matchAngle(head)
		typeParams, head = head[:end+1], strings.TrimSpace(head[end+1:])
	}
	k := strings.LastIndexByte(head, ' ')
	if k < 0 {
		return typeParams, "", head, params, protected
	}
	return typeParams, strings.TrimSpace(head[:k]), head[k+1:], params, protected
}

func defaultValue(ret string) string {
	switch ret {
	case "void":
		return ""
	case "boolean":
		return "false"
	case "int", "long", "short", "byte", "char", "float", "double":
		return "0"
	}
	return "null"
}

// abstractImpls writes trivial implementations of every abstract method
// a subclass of the class must implement.
func (c *classFiles) abstractImpls(internal string, vars map[string]string) string {
	abstract := map[string]string{}
	concrete := map[string]bool{}
	var walk func(name string, vars map[string]string, seen map[string]bool)
	walk = func(name string, vars map[string]string, seen map[string]bool) {
		if seen[name] {
			return
		}
		seen[name] = true
		ci := c.get(name)
		if ci == nil {
			return
		}
		for _, m := range ci.members {
			if m.field || m.ctor || m.static {
				continue
			}
			key := m.name + m.descriptor
			if strings.Contains(" "+m.decl, " abstract ") {
				if !concrete[key] {
					if _, ok := abstract[key]; !ok {
						abstract[key] = strings.ReplaceAll(substitute(m.decl, vars), "$", ".")
					}
				}
			} else {
				concrete[key] = true
				delete(abstract, key)
			}
		}
		for _, s := range ci.supers {
			sup, svars := c.superOf(s, vars)
			if sup != "" {
				walk(sup, svars, seen)
			}
		}
	}
	walk(internal, vars, map[string]bool{})
	var b strings.Builder
	keys := make([]string, 0, len(abstract))
	for k := range abstract {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		tp, ret, name, params, protected := methodParts(abstract[k])
		var ps []string
		for i, p := range params {
			ps = append(ps, strings.Replace(p, "...", "[]", 1)+" x"+strconv.Itoa(i))
		}
		vis := "public"
		if protected {
			vis = "protected"
		}
		body := "{ }"
		if d := defaultValue(ret); d != "" {
			body = "{ return " + d + "; }"
		}
		fmt.Fprintf(&b, " @Override %s %s %s %s(%s) %s", vis, tp, ret, name, strings.Join(ps, ", "), body)
	}
	return b.String()
}

// superOf resolves one supertype's source text to its internal name and
// the substitution of its type variables.
func (c *classFiles) superOf(s string, vars map[string]string) (string, map[string]string) {
	raw, args := s, ""
	if strings.HasSuffix(s, ">") {
		// The type arguments of the class itself: the last <...> group.
		depth := 0
		for i := len(s) - 1; i >= 0; i-- {
			if s[i] == '>' {
				depth++
			} else if s[i] == '<' {
				depth--
				if depth == 0 {
					raw, args = s[:i], s[i+1:len(s)-1]
					break
				}
			}
		}
	}
	raw = stripGenerics(raw)
	internal := toInternal(strings.ReplaceAll(raw, "$", "."), c)
	sci := c.get(internal)
	if sci == nil {
		return "", nil
	}
	svars := map[string]string{}
	for k, v := range vars {
		svars[k] = v
	}
	if args != "" {
		for i, a := range splitTop(args) {
			if i < len(sci.typeParams) {
				svars[sci.typeParams[i]] = substitute(strings.TrimSpace(a), vars)
			}
		}
	} else {
		for i, p := range sci.typeParams {
			svars[p] = concrete(sci.bounds[i], p)
		}
	}
	return internal, svars
}

// stripGenerics removes every balanced <...> group.
func stripGenerics(s string) string {
	var b strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '<':
			depth++
		case s[i] == '>':
			depth--
		case depth == 0:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// probesFor writes the probes of one model entry.
func (c *classFiles) probesFor(owner, key string) []*probe {
	recv, vars := c.sourceType(owner)
	var out []*probe
	newProbe := func(java string) *probe {
		id := fmt.Sprintf("p%d", c.next)
		c.next++
		return &probe{id: id, owner: owner, member: key, java: strings.ReplaceAll(java, "$ID", id)}
	}
	if fn, ok := strings.CutPrefix(key, "lambda:"); ok {
		_, rest, _ := strings.Cut(fn, "(")
		params, ret, _ := strings.Cut(rest, ")")
		var ps []string
		for i := 0; i < countParams(params); i++ {
			ps = append(ps, "a"+strconv.Itoa(i))
		}
		body := "null"
		switch ret {
		case "V":
			body = "{}"
		case "Z":
			body = "false"
		case "I", "J", "S", "B", "C", "F", "D":
			body = "0"
		}
		return []*probe{newProbe(fmt.Sprintf("    static %s $ID() { return (%s) -> %s; }", recv, strings.Join(ps, ", "), body))}
	}
	name, desc, hasDesc := strings.Cut(key, "(")
	if hasDesc {
		desc = "(" + desc
	}
	// A key that ends at its parameters ("m(I)") names the member by
	// name and parameters, whatever it returns.
	descMatches := func(d string) bool {
		if strings.HasSuffix(desc, ")") {
			return strings.HasPrefix(d, desc)
		}
		return d == desc
	}
	var matches []found
	if name == "<init>" {
		// Constructors are not inherited.
		if ci := c.get(owner); ci != nil {
			for _, m := range ci.members {
				if m.ctor && (!hasDesc || descMatches(m.descriptor)) {
					matches = append(matches, found{m, vars, ci})
				}
			}
		}
	} else {
		matches = c.lookup(owner, vars, func(m member) bool {
			return m.name == name && (!hasDesc || descMatches(m.descriptor))
		}, map[string]bool{})
	}
	matches = dropBridges(matches)
	if strings.HasSuffix(desc, ")") {
		// By name and parameters: javac calls the declaration with the
		// most specific result; the others are bridges.
		matches = c.mostSpecific(matches)
	}
	ownerInfo := c.get(owner)
	for _, f := range matches {
		fvars := f.vars
		if tp, _, _, _, _ := methodParts(f.m.decl); tp != "" || f.m.static {
			fvars = map[string]string{}
			if !f.m.static {
				for k, v := range f.vars {
					fvars[k] = v
				}
			}
			for _, p := range splitTop(strings.Trim(tp, "<>")) {
				name, _, _ := strings.Cut(strings.TrimSpace(p), " ")
				delete(fvars, name)
			}
		}
		decl := strings.ReplaceAll(substitute(f.m.decl, fvars), "$", ".")
		cls := strings.ReplaceAll(strings.ReplaceAll(f.in.name, "/", "."), "$", ".")
		if f.m.field {
			fs := strings.Fields(decl)
			typ := fs[len(fs)-2]
			if f.m.static {
				out = append(out, newProbe(fmt.Sprintf("    static %s $ID() { return %s.%s; }", typ, cls, f.m.name)))
			} else {
				out = append(out, newProbe(fmt.Sprintf("    static %s $ID(%s r) { return r.%s; }", typ, recv, f.m.name)))
			}
			continue
		}
		typeParams, ret, _, params, protected := methodParts(decl)
		var decls, names []string
		for i, p := range params {
			// A Customizer is a lambda in every configuration: pass one,
			// so its type is inferred as an application's would be.
			if strings.HasPrefix(p, "org.springframework.security.config.Customizer") {
				names = append(names, "c -> {}")
				continue
			}
			decls = append(decls, p+" a"+strconv.Itoa(i))
			names = append(names, "a"+strconv.Itoa(i))
		}
		args := strings.Join(names, ", ")
		abstract := ownerInfo != nil && ownerInfo.isAbstract && !ownerInfo.isIface
		switch {
		case f.m.ctor:
			if abstract {
				// An application class extends it: the constructor is
				// probed through an anonymous subclass.
				out = append(out, newProbe(fmt.Sprintf("    static class A$ID extends %s { A$ID(%s) { super(%s); }%s }\n    static Object $ID(%s) { return new A$ID(%s); }",
					recv, strings.Join(decls, ", "), args, c.abstractImpls(owner, vars), strings.Join(decls, ", "), args)))
			} else {
				out = append(out, newProbe(fmt.Sprintf("    static Object $ID(%s) { return new %s(%s); }", strings.Join(decls, ", "), recv, args)))
			}
		case protected:
			// A protected method: called from a subclass, as an
			// application filter calls it.
			call := f.m.name + "(" + args + ")"
			ret2 := ret
			body := "return " + call + ";"
			if ret == "void" {
				body = call + ";"
			}
			outer := append([]string{"S$ID r"}, decls...)
			out = append(out, newProbe(fmt.Sprintf("    static abstract class S$ID extends %s { %s %s call$ID(%s) throws Throwable { %s } }\n    static %s %s $ID(%s) throws Throwable { %sr.call$ID(%s); }",
				recv, typeParams, ret2, strings.Join(decls, ", "), body, typeParams, ret2, strings.Join(outer, ", "), map[bool]string{true: "", false: "return "}[ret == "void"], strings.Join(names, ", "))))
		default:
			call := "r." + f.m.name + "(" + args + ")"
			all := append([]string{recv + " r"}, decls...)
			if f.m.static {
				call = cls + "." + f.m.name + "(" + args + ")"
				all = decls
			}
			if ret == "void" {
				out = append(out, newProbe(fmt.Sprintf("    static %s void $ID(%s) throws Throwable { %s; }", typeParams, strings.Join(all, ", "), call)))
			} else {
				out = append(out, newProbe(fmt.Sprintf("    static %s %s $ID(%s) throws Throwable { return %s; }", typeParams, ret, strings.Join(all, ", "), call)))
			}
		}
	}
	return out
}

// dropBridges drops the public bridge methods javap lists beside a
// generic method's own (buildDetails(Object) beside
// buildDetails(HttpServletRequest)).
func dropBridges(fs []found) []found {
	var out []found
	for _, f := range fs {
		bridge := false
		if strings.Contains(f.m.decl, "(java.lang.Object") {
			for _, g := range fs {
				if g.m.name == f.m.name && g.m.decl != f.m.decl && countParams(paramsOf(g.m.descriptor)) == countParams(paramsOf(f.m.descriptor)) {
					bridge = true
				}
			}
		}
		if !bridge {
			out = append(out, f)
		}
	}
	return out
}

func paramsOf(desc string) string {
	p, _, _ := strings.Cut(strings.TrimPrefix(desc, "("), ")")
	return p
}

// countParams counts the parameters of a method descriptor's parameter list.
func countParams(d string) int {
	n := 0
	for i := 0; i < len(d); i++ {
		switch d[i] {
		case '[':
			continue
		case 'L':
			i = strings.IndexByte(d[i:], ';') + i
		}
		n++
	}
	return n
}

// publicMembers lists every public member a caller can reach on a
// class, its own and inherited (but not java.lang.Object's or a JDK
// interface's), each once by name and parameter list ("m(I)"), and the
// class's own public constructors.
func (c *classFiles) publicMembers(internal string) []string {
	seen := map[string]bool{}
	var out []string
	visited := map[string]bool{}
	var walk func(name string, own bool)
	walk = func(name string, own bool) {
		if visited[name] || strings.HasPrefix(name, "java/") {
			return
		}
		visited[name] = true
		ci := c.get(name)
		if ci == nil {
			return
		}
		for _, m := range ci.members {
			if !strings.HasPrefix(m.decl, "public ") {
				continue
			}
			if !own && (m.ctor || m.static) {
				continue // not reached through the subclass
			}
			key := m.name
			if !m.field {
				key += m.descriptor[:strings.IndexByte(m.descriptor, ')')+1]
			}
			if !seen[key] {
				seen[key] = true
				out = append(out, key)
			}
		}
		for _, s := range ci.supers {
			if sup, _ := c.superOf(s, map[string]string{}); sup != "" {
				walk(sup, false)
			}
		}
	}
	walk(internal, true)
	sort.Strings(out)
	return out
}

// modelled reports whether the translator would find a model entry for
// a member (name and parameters) of a class: on the class or a
// supertype, by full descriptor or by bare name, as lookupMember in
// internal/translate does.
func (c *classFiles) modelled(pm *packs.Model, owner, key string) bool {
	name, params, _ := strings.Cut(key, "(")
	params = "(" + params
	visited := map[string]bool{}
	var walk func(t string) bool
	walk = func(t string) bool {
		if visited[t] {
			return false
		}
		visited[t] = true
		if mt, ok := pm.Types[t]; ok {
			if _, ok := mt.Members[name]; ok {
				return true
			}
			for k := range mt.Members {
				if strings.HasPrefix(k, name+params) {
					return true
				}
			}
		}
		ci := c.get(t)
		if ci == nil {
			return false
		}
		for _, s := range ci.supers {
			if sup, _ := c.superOf(s, map[string]string{}); sup != "" && walk(sup) {
				return true
			}
		}
		return false
	}
	return walk(owner)
}

// javacReason shortens a javac error to its first clause.
func javacReason(msg string) string {
	if i := strings.IndexAny(msg, ";\n"); i >= 0 {
		msg = msg[:i]
	}
	return strings.TrimSpace(msg)
}

// TestClaimedTypesCoverModel: every configurer or builder the model
// gives members (config/annotation/, a matcher builder, a CSRF
// repository or handler) is a claimed type, so its every public member
// is accounted for by TestModelProbeEveryMember.
func TestClaimedTypesCoverModel(t *testing.T) {
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	claimed := map[string]bool{}
	for _, c := range claimedTypes {
		claimed[c] = true
	}
	for name, typ := range pm.Types {
		if pm.Pack[name] != "spring-security" || typ.AllMembers || len(typ.Members) == 0 {
			continue
		}
		dsl := strings.Contains(name, "/config/annotation/") || strings.HasSuffix(name, "$Builder") ||
			strings.HasPrefix(name, "org/springframework/security/web/csrf/") && typ.Go != "" && strings.HasPrefix(typ.Go, "*")
		if dsl && !claimed[name] {
			t.Errorf("%s is a configurer, builder or CSRF class in the model and not in claimedTypes", name)
		}
	}
}

// mostSpecific keeps, of members with the same parameters, those whose
// result is not a proper supertype of another's (a covariant
// override's bridge returns the supertype).
func (c *classFiles) mostSpecific(fs []found) []found {
	result := func(f found) string {
		d := f.m.descriptor
		r := d[strings.IndexByte(d, ')')+1:]
		if strings.HasPrefix(r, "L") && strings.HasSuffix(r, ";") {
			return r[1 : len(r)-1]
		}
		return r
	}
	var out []found
	for i, f := range fs {
		super := false
		for j, g := range fs {
			if i != j && paramsOf(f.m.descriptor) == paramsOf(g.m.descriptor) && result(f) != result(g) && c.isSubtype(result(g), result(f)) {
				super = true
			}
		}
		if !super {
			out = append(out, f)
		}
	}
	return out
}

// isSubtype reports whether class a is b or extends or implements it.
func (c *classFiles) isSubtype(a, b string) bool {
	seen := map[string]bool{}
	var walk func(t string) bool
	walk = func(t string) bool {
		if t == b {
			return true
		}
		if seen[t] {
			return false
		}
		seen[t] = true
		ci := c.get(t)
		if ci == nil {
			return false
		}
		for _, s := range ci.supers {
			if sup, _ := c.superOf(s, map[string]string{}); sup != "" && walk(sup) {
				return true
			}
		}
		return b == "java/lang/Object"
	}
	return walk(a)
}
