// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"os"
	"path/filepath"
	"sort"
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

// allBoots are the Spring Boot lines the pack is recorded on, one per
// Spring Security line it claims (6.5, 7.0, 7.1, 7.2).
var allBoots = []string{"3.5.16", "4.0.2", "4.1.2", "4.2.0"}

// recorderClasspath is the class path of the recorder built for a Boot
// line, without the recorder's own jar: real Spring.
func recorderClasspath(t *testing.T, boot string) []string {
	t.Helper()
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
