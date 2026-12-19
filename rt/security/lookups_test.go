// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/wiring"
)

// servletConfiguration are the classes of Spring Security that build
// the servlet filter chains and the global AuthenticationManager: the
// part of the scan (testdata/lookups) this pack answers for. OAuth2,
// SAML, one-time tokens and WebAuthn are refused by name where the
// application reaches them; the reactive and messaging configurations
// are not reached by the servlet DSL.
var servletConfiguration = regexp.MustCompile(`^org\.springframework\.security\.config\.annotation\.(web\.(configuration|builders|configurers)\.|authentication\.|configuration\.)`)
var notServlet = regexp.MustCompile(`\.(oauth2|saml2|ott)\.|OAuth2|WebAuthn|Saml2|OneTimeToken|Reactor|Reactive|X509|RememberMe|Jee|ServerHttpSecurity`)

// lookedUpTypes reads one line's scan and returns the types its
// servlet configuration sites ask the application context for, each
// with one site that does.
func lookedUpTypes(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	classOf := regexp.MustCompile(`L([\w/$]+)[<;]`)
	types := map[string]string{}
	rows := bufio.NewScanner(f)
	rows.Buffer(make([]byte, 1<<20), 1<<20)
	for rows.Scan() {
		cols := strings.Split(rows.Text(), "\t")
		if len(cols) != 3 {
			t.Fatalf("%s: %q is not a row", path, rows.Text())
		}
		site, how, what := cols[0], cols[1], cols[2]
		if !servletConfiguration.MatchString(site) || notServlet.MatchString(site) {
			continue
		}
		var asked []string
		if how == "autowired" || how == "bean-parameter" {
			// The parameters' types, with their type arguments.
			params, _, _ := strings.Cut(what, ")")
			for _, m := range classOf.FindAllStringSubmatch(params, -1) {
				asked = append(asked, strings.ReplaceAll(m[1], "/", "."))
			}
		} else {
			for _, c := range strings.Fields(what) {
				if c != "?" && !strings.HasPrefix(c, `"`) {
					asked = append(asked, c)
				}
			}
		}
		for _, a := range asked {
			if _, seen := types[a]; !seen {
				types[a] = site
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return types
}

// TestEveryContextLookupIsClassified: every type Spring Security's
// servlet configuration looks up in the application context, on every
// recorded line, is one this pack implements, one of the context's own,
// or one whose bean it refuses (S33). A type a new line starts to look
// up fails here until it is classified.
func TestEveryContextLookupIsClassified(t *testing.T) {
	seen := map[string]bool{}
	for _, line := range bootLines {
		types := lookedUpTypes(t, filepath.Join("testdata", "lookups", "boot-"+line.boot+".tsv"))
		if len(types) < 30 {
			t.Fatalf("boot-%s: %d types looked up: the scan or its filter is wrong", line.boot, len(types))
		}
		names := make([]string, 0, len(types))
		for typ := range types {
			names = append(names, typ)
		}
		sort.Strings(names)
		for _, typ := range names {
			seen[typ] = true
			if !security.ContextLookupClassified(typ) {
				t.Errorf("boot-%s: %s is looked up (%s) and not classified in contextLookups", line.boot, typ, types[typ])
			}
		}
		t.Logf("boot-%s: %d types looked up, all classified", line.boot, len(types))
	}
	for _, typ := range security.ContextLookupTypes() {
		if !seen[typ] {
			t.Errorf("%s is classified and no recorded line looks it up", typ)
		}
	}
}

// TestLookupScanIsCurrent runs the scan again over each line's jars
// and compares it with the committed one.
func TestLookupScanIsCurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the recorder and runs the JVM")
	}
	home, err := jdk.Home()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bootLines {
		t.Run(line.boot, func(t *testing.T) {
			var jars []string
			for _, jar := range recorderClasspath(t, fullBoot(line)) {
				base := filepath.Base(jar)
				if strings.HasPrefix(base, "spring-security-config-") || strings.HasPrefix(base, "spring-security-web-") || strings.HasPrefix(base, "spring-security-core-") {
					jars = append(jars, jar)
				}
			}
			if len(jars) != 3 {
				t.Fatalf("the jars to scan: %v", jars)
			}
			sort.Strings(jars)
			cp := filepath.Join(filepath.Dir(jars[0]), "*")
			cmd := child.Command(filepath.Join(home, "bin", "java"), append([]string{"-XX:TieredStopAtLevel=1", "-cp", cp, filepath.Join("testdata", "lookups", "LookupScan.java")}, jars...)...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			got, err := cmd.Output()
			if err != nil {
				t.Fatalf("%v: %s", err, stderr.String())
			}
			want, err := os.ReadFile(filepath.Join("testdata", "lookups", "boot-"+line.boot+".tsv"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("the scan of %v differs from testdata/lookups/boot-%s.tsv: run it again (testdata/lookups/LookupScan.java says how) and classify what is new", jars, line.boot)
			}
		})
	}
}

// TestUnmodelledLookupIsRefused: a bean of a type Spring Security
// looks up and this pack does not implement is refused by name when
// the application or a library declares it, and not when it is
// Spring's own.
func TestUnmodelledLookupIsRefused(t *testing.T) {
	if err := security.UseVersion("7.2.0"); err != nil {
		t.Fatal(err)
	}
	const (
		hierarchy   = "org/springframework/security/access/hierarchicalroles/RoleHierarchy"
		negotiation = "org/springframework/web/accept/ContentNegotiationStrategy"
		firewall    = "org/springframework/security/web/firewall/HttpFirewall"
	)
	build := func(beans ...*wiring.Candidate) error {
		ctx := &wiring.Context{Env: noProperties{}}
		if _, err := ctx.Evaluate(beans); err != nil {
			t.Fatal(err)
		}
		_, err := security.NewConfigurationFromContext(nil, wiring.NewContainer(ctx, nil))
		return err
	}
	bean := func(name, typ, source string) *wiring.Candidate {
		return &wiring.Candidate{Name: name, Type: typ, Types: []string{typ}, Source: source}
	}
	springs := bean("mvcContentNegotiationManager", negotiation, "org/springframework/boot/webmvc/autoconfigure/WebMvcAutoConfiguration$EnableWebMvcConfiguration#mvcContentNegotiationManager")
	if err := build(springs); err != nil {
		t.Errorf("Spring's own ContentNegotiationStrategy bean: %v", err)
	}
	for _, c := range []struct {
		name  string
		beans []*wiring.Candidate
		want  string
	}{
		{"the application's RoleHierarchy", []*wiring.Candidate{bean("roleHierarchy", hierarchy, "app/SecurityConfig#roleHierarchy")},
			"the bean roleHierarchy of type org.springframework.security.access.hierarchicalroles.RoleHierarchy, declared by app.SecurityConfig#roleHierarchy"},
		{"a library's HttpFirewall", []*wiring.Candidate{bean("looseFirewall", firewall, "com/vendor/WebDefaults#looseFirewall")},
			"the bean looseFirewall of type org.springframework.security.web.firewall.HttpFirewall"},
		{"the application's ContentNegotiationStrategy beside Spring's", []*wiring.Candidate{springs, bean("custom", negotiation, "app/WebConfig#custom")},
			"beans of type org.springframework.web.accept.ContentNegotiationStrategy"},
	} {
		err := build(c.beans...)
		if _, ok := err.(*security.NotImplementedError); !ok || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want a refusal by name containing %q, got %v", c.name, c.want, err)
		}
	}
}
