// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// allBoots are the Spring Boot lines the pack is recorded on, one per
// Spring Security line it claims (6.5, 7.0, 7.1, 7.2).
var allBoots = []string{"3.5.16", "4.0.2", "4.1.2", "4.2.0"}

// Share only the installed paths for one test process. Every JVM still
// reads the actual jars. The gate starts a new process on every run.
var recorderPaths = struct {
	sync.Mutex
	byVersion map[string][]string
}{byVersion: make(map[string][]string)}

// recorderClasspath is the class path of the recorder built for a Boot
// line, without the recorder's own jar: real Spring.
func recorderClasspath(t *testing.T, boot string) []string {
	t.Helper()
	recorderPaths.Lock()
	defer recorderPaths.Unlock()
	if cp, ok := recorderPaths.byVersion[boot]; ok {
		return slices.Clone(cp)
	}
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
	if len(cp) == 0 {
		t.Fatalf("no Spring jars for Boot %s in %s", boot, lib)
	}
	t.Logf("installed recorder for Boot %s (%d jars)", boot, len(cp))
	recorderPaths.byVersion[boot] = slices.Clone(cp)
	return cp
}

// translateJava compiles the Java under srcRoot against real Spring of
// a Boot line, runs the real translator over the classes whose
// internal name starts with prefix, and returns its arguments and
// result.
func translateJava(t *testing.T, boot, srcRoot, prefix string) (*translate.Args, *translate.Result) {
	t.Helper()
	if _, err := jdk.Home(); err != nil {
		t.Fatalf("the translator's front end needs a JDK: %v", err)
	}
	cp := recorderClasspath(t, boot)
	work := t.TempDir()
	out := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{srcRoot}, Classpath: cp, OutDir: out, WorkDir: filepath.Join(work, "javac")})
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
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, prefix) && m.Classes[n].Tree != nil {
			classes = append(classes, n)
		}
	}
	sort.Strings(classes)
	if len(classes) == 0 {
		t.Fatalf("no classes under %s", prefix)
	}
	args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Package: "app", Classes: classes}
	res, err := translate.Translate(args)
	if err != nil {
		t.Fatal(err)
	}
	return args, res
}

// checkBuild builds what the translator emitted against this module
// and returns the diagnostics of both stages.
func checkBuild(t *testing.T, args *translate.Args, res *translate.Result) []translate.Diagnostic {
	t.Helper()
	diags := append([]translate.Diagnostic(nil), res.Diagnostics...)
	scratch, err := os.MkdirTemp("", "jago-security-translated-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(scratch)
	built, err := translate.CheckBuild(args, res, filepath.Join("..", ".."), scratch)
	if err != nil {
		t.Fatal(err)
	}
	return append(diags, built...)
}

// reviewRound2 is the second independent review's material
// (docs/reviews/rt-security-round2), read and never edited.
var reviewRound2 = filepath.Join("..", "..", "docs", "reviews", "rt-security-round2")

// TestReviewSourcesTranslate runs the real translator over the second
// review's Java (its form-login chain, the 25-chain matrix and the
// controller that uses 72 model members) on every line, and builds
// the Go: zero diagnostics at either stage. The review found the form
// chain refused for want of eight FormLoginConfigurer members.
func TestReviewSourcesTranslate(t *testing.T) {
	// Translation, javac and go build only: no UseVersion, so it can
	// share the end of the run with the other translation tests.
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the recorder and runs javac")
	}
	for _, boot := range allBoots {
		t.Run(boot, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src")
			if err := os.MkdirAll(filepath.Join(src, "probe"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"ReviewLogin.java", "ReviewChains.java", "ReviewController.java"} {
				data, err := os.ReadFile(filepath.Join(reviewRound2, f))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(src, "probe", f), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			args, res := translateJava(t, boot, src, "probe/")
			for _, d := range checkBuild(t, args, res) {
				t.Errorf("%s:%d %s.%s: %s: %s", d.File, d.Line, d.Class, d.Method, d.Kind, d.Message)
			}
			t.Logf("Boot %s: %d classes translated to %d files", boot, len(args.Classes), len(res.Files))
		})
	}
}

// TestRefusedAtTranslation: what the pack does not implement is refused
// by name when the Java is translated, on every line: the second
// review's unsupported members (remember-me, OAuth2, SAML, X.509,
// container pre-authentication, LDAP, concurrent sessions) and the
// application's listeners for authentication events. The eight
// form-login members the review found refused now translate.
func TestRefusedAtTranslation(t *testing.T) {
	// Translation, javac and go build only: no UseVersion, so it can
	// share the end of the run with the other translation tests.
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the recorder and runs javac")
	}
	refusedMethods := map[string]string{
		"remember": "rememberMe", "oidc": "oauth2Login", "client": "oauth2Client", "bearer": "oauth2ResourceServer",
		"saml": "saml2Login", "samlLogout": "saml2Logout", "certificate": "x509", "containerPrincipal": "jee",
		"ldap": "ldapAuthentication", "concurrent": "maximumSessions",
	}
	translated := []string{"loginPage", "loginProcessingUrl", "usernameParameter", "passwordParameter", "defaultUrl", "alwaysDefault", "failureUrl", "permit"}
	for _, boot := range allBoots {
		t.Run(boot, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src")
			for _, dir := range []string{"probe", "refused"} {
				if err := os.MkdirAll(filepath.Join(src, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			data, err := os.ReadFile(filepath.Join(reviewRound2, "ReviewUnsupported.java"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "probe", "ReviewUnsupported.java"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			listeners, err := os.ReadFile(filepath.Join("testdata", "refused", "src", "refused", "EventListeners.java"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "refused", "EventListeners.java"), listeners, 0o644); err != nil {
				t.Fatal(err)
			}
			_, res := translateJava(t, boot, src, "")
			byMethod := map[string][]string{}
			for _, d := range res.Diagnostics {
				name := d.Method
				if i := strings.IndexByte(name, '('); i >= 0 {
					name = name[:i]
				}
				name = name[strings.LastIndexAny(name, "./")+1:]
				byMethod[d.Class+"."+name] = append(byMethod[d.Class+"."+name], d.Kind+": "+d.Message)
			}
			for method, member := range refusedMethods {
				diags := byMethod["probe/ReviewUnsupported."+method]
				if len(diags) == 0 || !strings.Contains(strings.Join(diags, "\n"), member) {
					t.Errorf("ReviewUnsupported.%s: want a diagnostic naming %s, got %v", method, member, diags)
				}
			}
			for _, method := range translated {
				if diags := byMethod["probe/ReviewUnsupported."+method]; len(diags) > 0 {
					t.Errorf("ReviewUnsupported.%s: %v", method, diags)
				}
			}
			var listenerDiags []string
			for key, diags := range byMethod {
				if strings.HasPrefix(key, "refused/EventListeners") {
					listenerDiags = append(listenerDiags, diags...)
				}
			}
			all := strings.Join(listenerDiags, "\n")
			for _, event := range []string{"AuthenticationSuccessEvent", "AuthenticationFailureBadCredentialsEvent", "AbstractAuthenticationEvent"} {
				if !strings.Contains(all, event) {
					t.Errorf("the listener for %s was not refused by name: %v", event, listenerDiags)
				}
			}
			t.Logf("Boot %s: %d diagnostics, every unsupported member and listener named", boot, len(res.Diagnostics))
		})
	}
}

// TestTranslatedFormReplay translates the second review's form-login
// chain (probe.ReviewLogin, held to the review's original) and the
// reitti-shaped form login (probe.PilotForm) with the real translator
// on each line, builds the Go it emits in a module of its own with a
// harness that runs it on the shipping container (rt/web, the security
// filter installed with its registration), and compares every exchange
// with what real Spring answered to the same Java (the review-login and
// pilot-form recordings). PilotForm's success handler is the
// application's bean: a redirect to "/", written here by hand, since a
// lambda over the servlet response cannot be translated until the web
// pack models HttpServletResponse.
func TestTranslatedFormReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the recorder, runs javac and builds a module")
	}
	original, err := os.ReadFile(filepath.Join(reviewRound2, "ReviewLogin.java"))
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join("testdata", "recorder", "src", "shared", "java", "probe", "ReviewLogin.java"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(copied), string(original)) {
		t.Fatal("testdata/recorder/src/shared/java/probe/ReviewLogin.java is not the review's ReviewLogin.java under its header")
	}
	for _, line := range bootLines {
		t.Run(line.boot, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src")
			if err := os.MkdirAll(filepath.Join(src, "probe"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"ReviewLogin.java", "PilotForm.java"} {
				data, err := os.ReadFile(filepath.Join("testdata", "recorder", "src", "shared", "java", "probe", f))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(src, "probe", f), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			args, res := translateJava(t, fullBoot(line), src, "probe/")
			for _, d := range checkBuild(t, args, res) {
				t.Fatalf("%s:%d %s.%s: %s: %s", d.File, d.Line, d.Class, d.Method, d.Kind, d.Message)
			}
			out := runTranslatedHarness(t, line, res.Files)
			for _, name := range []string{"review-login", "pilot-form"} {
				fixture, err := sectest.Load(filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".json"))
				if err != nil {
					t.Fatal(err)
				}
				list, err := sectest.ReadList(filepath.Join("testdata", "requests", name+".txt"))
				if err != nil {
					t.Fatal(err)
				}
				got, err := sectest.Load(filepath.Join(out, name+".json"))
				if err != nil {
					t.Fatal(err)
				}
				requests := list.For(line.major)
				if len(got.Exchange) != len(fixture.Exchange) || len(requests) != len(got.Exchange) {
					t.Fatalf("%s: %d requests, %d recorded, %d answered", name, len(requests), len(fixture.Exchange), len(got.Exchange))
				}
				wantChain, err := os.ReadFile(filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".chains.txt"))
				if err != nil {
					t.Fatal(err)
				}
				gotChain, err := os.ReadFile(filepath.Join(out, name+".chains.txt"))
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(string(wantChain)) != strings.TrimSpace(string(gotChain)) {
					t.Errorf("%s: the translated chain's filters differ from Spring's:\n  spring %s\n  go     %s", name, wantChain, gotChain)
				}
				n, waiting := compareOnWeb(t, line, requests, fixture.Exchange, got.Exchange)
				t.Logf("%s: %d exchanges of the translated chain compared on rt/web; waiting on rt/web: %v", name, n, waiting)
			}
		})
	}
}

// runTranslatedHarness builds the translated files with harness.go in a
// module of their own and runs it: the responses of each recorded
// configuration, in the directory it returns.
func runTranslatedHarness(t *testing.T, line bootLine, files map[string][]byte) string {
	t.Helper()
	root := t.TempDir()
	pkg := filepath.Join(root, "app")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(pkg, name), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	harness, err := os.ReadFile(filepath.Join("testdata", "translated", "harness_test.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "harness_test.go"), harness, 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile(filepath.Join(repo, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	// The module borrows the runtime module's requirements, as
	// translate.CheckBuild's does.
	var mod strings.Builder
	mod.WriteString("module jagoreplay\n\n")
	inRequire := false
	for _, l := range strings.Split(string(gomod), "\n") {
		tl := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(tl, "go "):
			mod.WriteString(l + "\n\nrequire github.com/marcelocantos/jago v0.0.0\n\nreplace github.com/marcelocantos/jago => " + repo + "\n\n")
		case strings.HasPrefix(tl, "require ("):
			inRequire = true
			mod.WriteString(l + "\n")
		case inRequire:
			mod.WriteString(l + "\n")
			if tl == ")" {
				inRequire = false
			}
		case strings.HasPrefix(tl, "require "):
			mod.WriteString(l + "\n")
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if sum, err := os.ReadFile(filepath.Join(repo, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(root, "go.sum"), sum, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(root, "out")
	abs, _ := filepath.Abs("testdata")
	cmd := child.Command("go", "test", "-count=1", "-run", "TestHarness", "./app")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod",
		"H_TESTDATA="+abs, "H_OUT="+out, "H_BOOT="+line.boot, "H_MAJOR="+line.major,
		"H_SECURITY="+line.security, "H_FRAMEWORK="+line.framework)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the harness over the translated Go failed: %v\n%s", err, b)
	}
	return out
}
