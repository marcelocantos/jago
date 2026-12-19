// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/packs"
)

// javacPath returns the Java compiler: the application under test is
// compiled from source so that what the census reads is real javac
// output. The JDK is found as the other tests find it.
func javacPath(t *testing.T) string {
	t.Helper()
	if home := os.Getenv("JAVA_HOME"); home != "" {
		return filepath.Join(home, "bin", "javac")
	}
	if out, err := child.Command("/usr/libexec/java_home", "-v", "21").Output(); err == nil {
		return filepath.Join(strings.TrimSpace(string(out)), "bin", "javac")
	}
	p, err := exec.LookPath("javac")
	if err != nil {
		t.Fatal("javac not found: set JAVA_HOME")
	}
	return p
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func compileTree(t *testing.T, srcDir, outDir, classpath string) {
	t.Helper()
	var srcs []string
	filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".java") {
			srcs = append(srcs, p)
		}
		return err
	})
	args := []string{"-d", outDir, "-g", "--release", "17", "-proc:none"}
	if classpath != "" {
		args = append(args, "-cp", classpath)
	}
	if out, err := child.Command(javacPath(t), append(args, srcs...)...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
}

func zipTree(t *testing.T, w *zip.Writer, dir, prefix string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		f, err := w.Create(prefix + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The Spring annotations the application uses, as sources: enough for
// javac to produce the class files the census reads.
var springStubs = map[string]string{
	"org/springframework/stereotype/Component.java": `package org.springframework.stereotype;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface Component { String value() default ""; }`,
	"org/springframework/stereotype/Service.java": `package org.springframework.stereotype;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @Component public @interface Service { String value() default ""; }`,
	"org/springframework/stereotype/Controller.java": `package org.springframework.stereotype;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @Component public @interface Controller { String value() default ""; }`,
	"org/springframework/web/bind/annotation/ResponseBody.java": `package org.springframework.web.bind.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface ResponseBody {}`,
	"org/springframework/web/bind/annotation/RestController.java": `package org.springframework.web.bind.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @org.springframework.stereotype.Controller @ResponseBody public @interface RestController { String value() default ""; }`,
	"org/springframework/web/bind/annotation/RequestMethod.java": `package org.springframework.web.bind.annotation;
public enum RequestMethod { GET, POST }`,
	"org/springframework/web/bind/annotation/RequestMapping.java": `package org.springframework.web.bind.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface RequestMapping { String[] value() default {}; String[] path() default {}; RequestMethod[] method() default {}; }`,
	"org/springframework/web/bind/annotation/GetMapping.java": `package org.springframework.web.bind.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @RequestMapping(method = RequestMethod.GET) public @interface GetMapping { String[] value() default {}; }`,
	"org/springframework/context/annotation/Condition.java": `package org.springframework.context.annotation;
public interface Condition { boolean matches(Object context, Object metadata); }`,
	"org/springframework/context/annotation/Conditional.java": `package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface Conditional { Class<? extends Condition>[] value(); }`,
	"org/springframework/context/annotation/Profile.java": `package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface Profile { String[] value(); }`,
	"org/springframework/context/annotation/Bean.java": `package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface Bean { String[] value() default {}; String[] name() default {}; }`,
	"org/springframework/context/annotation/Configuration.java": `package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @org.springframework.stereotype.Component public @interface Configuration { String value() default ""; }`,
	"org/springframework/boot/autoconfigure/EnableAutoConfiguration.java": `package org.springframework.boot.autoconfigure;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface EnableAutoConfiguration { Class<?>[] exclude() default {}; String[] excludeName() default {}; }`,
	"org/springframework/boot/autoconfigure/AutoConfiguration.java": `package org.springframework.boot.autoconfigure;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @org.springframework.context.annotation.Configuration public @interface AutoConfiguration {}`,
	"org/springframework/boot/autoconfigure/SpringBootApplication.java": `package org.springframework.boot.autoconfigure;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) @EnableAutoConfiguration @org.springframework.context.annotation.ComponentScan public @interface SpringBootApplication {}`,
	"org/springframework/context/annotation/ComponentScan.java": `package org.springframework.context.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface ComponentScan { String[] basePackages() default {}; String[] value() default {}; }`,
	"org/springframework/boot/autoconfigure/condition/ConditionalOnProperty.java": `package org.springframework.boot.autoconfigure.condition;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME) public @interface ConditionalOnProperty {
  String prefix() default ""; String[] name() default {}; String[] value() default {}; String havingValue() default ""; boolean matchIfMissing() default false; }`,
}

// A library: one auto-configuration whose bean a property turns on.
var libraryFiles = map[string]string{
	"lib/LibAutoConfiguration.java": `package lib;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
@AutoConfiguration
public class LibAutoConfiguration {
  @Bean @ConditionalOnProperty(name = "lib.on", havingValue = "true") public LibThing libThing() { return new LibThing(); }
  @Bean @ConditionalOnProperty(name = "lib.always", havingValue = "yes") public LibAlways libAlways() { return new LibAlways(); }
}`,
	"lib/LibThing.java":  `package lib; public class LibThing {}`,
	"lib/LibAlways.java": `package lib; public class LibAlways {}`,
	"META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports": "lib.LibAutoConfiguration\n",
}

// The application: beans selected by a profile, by a property whose
// value differs between the two environments and by one whose value
// does not, one behind a configuration class gate, one behind a
// condition class nothing implements, and operations that use them.
var appFiles = map[string]string{
	"demo/App.java": `package demo;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {}`,
	"demo/DevGreeter.java": `package demo;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Service;
@Service @Profile("dev") public class DevGreeter { public String hi() { return "dev"; } }`,
	"demo/ProdGreeter.java": `package demo;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Service;
@Service @Profile("prod") public class ProdGreeter { public String hi() { return "prod"; } }`,
	"demo/Cache.java": `package demo;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Service;
@Service @ConditionalOnProperty(name = "cache.enabled", havingValue = "on") public class Cache { public String get() { return "c"; } }`,
	"demo/Stable.java": `package demo;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Service;
@Service @ConditionalOnProperty(name = "stable", havingValue = "yes") public class Stable { public String get() { return "s"; } }`,
	"demo/Plain.java": `package demo;
import org.springframework.stereotype.Service;
@Service public class Plain { public String get() { return "p"; } }`,
	"demo/GateConfig.java": `package demo;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
@Configuration @ConditionalOnProperty(name = "gate.open", havingValue = "true")
public class GateConfig { @Bean public GatedBean gatedBean() { return new GatedBean(); } }`,
	"demo/GatedBean.java": `package demo; public class GatedBean { public String get() { return "g"; } }`,
	"demo/OnWeird.java": `package demo;
import org.springframework.context.annotation.Condition;
public class OnWeird implements Condition { public boolean matches(Object c, Object m) { return System.getenv("WEIRD") != null; } }`,
	"demo/Weird.java": `package demo;
import org.springframework.context.annotation.Conditional;
import org.springframework.stereotype.Service;
@Service @Conditional(OnWeird.class) public class Weird { public String get() { return "w"; } }`,
	"demo/Api.java": `package demo;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@RestController
public class Api {
  @GetMapping("/greet") public String greet() { return new DevGreeter().hi(); }
  @GetMapping("/cache") public String cache() { return new Cache().get(); }
  @GetMapping("/gated") public String gated() { return new GatedBean().get(); }
  @GetMapping("/weird") public String weird() { return new Weird().get(); }
  @GetMapping("/stable") public String stable() { return new Stable().get(); }
  @GetMapping("/plain") public String plain() { return new Plain().get(); }
  @GetMapping("/lib") public String lib() { return new lib.LibThing().toString(); }
}`,
}

// The application's packaged configuration.
var appResources = map[string]string{
	"application.properties":      "spring.profiles.active=dev\nstable=yes\nlib.always=yes\n",
	"application-dev.properties":  "cache.enabled=on\ngate.open=true\nlib.on=true\n",
	"application-prod.properties": "cache.enabled=off\ngate.open=false\n",
	// A placeholder nothing defines: reading cache.enabled fails.
	"application-ph.properties":         "cache.enabled=${no.such.key}\ngate.open=true\nlib.on=true\n",
	"application-bad.yml":               "a: [unclosed\n",
	"config/application-cfg.properties": "stable=yes\n",
	"other/application.properties":      "stable=yes\n",
	"commons.properties":                "stable=yes\n",
}

// testJar builds a Boot-layout jar of the application, with the
// library as a nested jar.
func testJar(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	stubSrc, stubOut := filepath.Join(tmp, "stubsrc"), filepath.Join(tmp, "stubs")
	libSrc, libOut := filepath.Join(tmp, "libsrc"), filepath.Join(tmp, "lib")
	appSrc, appOut := filepath.Join(tmp, "appsrc"), filepath.Join(tmp, "app")
	for _, d := range []string{stubOut, libOut, appOut} {
		os.MkdirAll(d, 0o755)
	}
	writeTree(t, stubSrc, springStubs)
	writeTree(t, libSrc, libraryFiles)
	writeTree(t, appSrc, appFiles)
	compileTree(t, stubSrc, stubOut, "")
	compileTree(t, libSrc, libOut, stubOut)
	compileTree(t, appSrc, appOut, stubOut+string(os.PathListSeparator)+libOut)

	var stubsJar bytes.Buffer
	sw := zip.NewWriter(&stubsJar)
	zipTree(t, sw, stubOut, "")
	sw.Close()
	var libJar bytes.Buffer
	lw := zip.NewWriter(&libJar)
	zipTree(t, lw, libOut, "")
	meta := filepath.Join(libSrc, "META-INF")
	zipTree(t, lw, meta, "META-INF/")
	lw.Close()

	var jar bytes.Buffer
	jw := zip.NewWriter(&jar)
	zipTree(t, jw, appOut, "BOOT-INF/classes/")
	for name, content := range appResources {
		f, _ := jw.Create("BOOT-INF/classes/" + name)
		f.Write([]byte(content))
	}
	for name, data := range map[string][]byte{"BOOT-INF/lib/spring-stubs.jar": stubsJar.Bytes(), "BOOT-INF/lib/lib.jar": libJar.Bytes()} {
		f, err := jw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		f.Write(data)
	}
	jw.Close()
	path := filepath.Join(tmp, "app.jar")
	if err := os.WriteFile(path, jar.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func measureTestApp(t *testing.T, refs []ReferenceConfig) *Service {
	t.Helper()
	app, err := appjar.Load(testJar(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	return Measure("demo", app, cat, model, refs)
}

func pairOf(t *testing.T, e *Environments, a, b string) EnvPair {
	t.Helper()
	for _, p := range e.Pairs {
		if p.A == a && p.B == b {
			return p
		}
	}
	t.Fatalf("no pair %s / %s in %+v", a, b, e.Pairs)
	return EnvPair{}
}

func differing(p EnvPair) map[string]EnvDifference {
	out := map[string]EnvDifference{}
	for _, d := range p.Differences {
		out[d.Bean] = d
	}
	return out
}

func TestEnvironments(t *testing.T) {
	const res = "src/main/resources/"
	s := measureTestApp(t, []ReferenceConfig{
		{Name: "dev", Files: []string{res + "application.properties", res + "application-dev.properties"}},
		{Name: "prod", Files: []string{res + "application-prod.properties"}},
		{Name: "ph", Files: []string{res + "application-ph.properties"}},
		{Name: "nofiles"},
		{Name: "sql", Files: []string{"db/schema.sql"}},
		{Name: "missing", Files: []string{res + "application-nothere.properties"}},
		{Name: "bad", Files: []string{res + "application-bad.yml"}},
		{Name: "elsewhere", Files: []string{res + "other/application.properties"}},
		{Name: "misnamed", Files: []string{res + "commons.properties"}},
		{Name: "cfgdir", Files: []string{res + "config/application-cfg.properties"}},
	})
	e := s.Environments
	if e == nil {
		t.Fatal("no environments")
	}
	if len(s.Operations) != 7 {
		t.Fatalf("operations %d, want 7", len(s.Operations))
	}

	// How each configuration was read.
	cfg := map[string]EnvConfig{}
	for _, c := range e.Configurations {
		cfg[c.Name] = c
	}
	if c := cfg["dev"]; strings.Join(c.ProfilesFromFiles, ",") != "dev" || strings.Join(c.ActiveProfiles, ",") != "dev" || !strings.Contains(c.Activation, "already activates") {
		t.Errorf("dev: %+v", c)
	}
	if c := cfg["prod"]; strings.Join(c.ActiveProfiles, ",") != "prod" || !strings.Contains(c.Activation, "replacing dev") {
		t.Errorf("prod: %+v", c)
	}
	if c := cfg["cfgdir"]; c.NotMeasured != "" || strings.Join(c.ProfilesFromFiles, ",") != "cfg" {
		t.Errorf("cfgdir (a file in the config directory): %+v", c)
	}
	for name, want := range map[string]string{
		"nofiles":   "lists no configuration file",
		"sql":       "is not under src/main/resources",
		"missing":   "absent from the jar",
		"bad":       "rt/config refuses",
		"elsewhere": "which Spring Boot does not search",
		"misnamed":  "is not named application.*",
	} {
		if got := cfg[name].NotMeasured; !strings.Contains(got, want) {
			t.Errorf("%s: not measured %q, want it to say %q", name, got, want)
		}
	}

	// dev against prod.
	p := pairOf(t, e, "dev", "prod")
	if p.NotMeasured != "" {
		t.Fatalf("dev / prod: %s", p.NotMeasured)
	}
	diff := differing(p)
	want := map[string]struct {
		in      string
		app     bool
		because string
	}{
		"devGreeter":  {"dev", true, "profile dev"},
		"prodGreeter": {"prod", true, "profile prod"},
		"cache":       {"dev", true, "cache.enabled"},
		"gateConfig":  {"dev", true, "gate.open"},
		"gatedBean":   {"dev", true, "gate.open"},
		"libThing":    {"dev", false, "lib.on"},
	}
	for bean, w := range want {
		d, ok := diff[bean]
		if !ok {
			t.Errorf("%s does not differ; differences: %v", bean, keys(diff))
			continue
		}
		if d.RegisteredIn != w.in || d.Application != w.app || strings.Join(d.Because, ",") != w.because {
			t.Errorf("%s: %+v, want registered in %s, application %v, because %s", bean, d, w.in, w.app, w.because)
		}
	}
	for bean := range diff {
		if _, ok := want[bean]; !ok {
			t.Errorf("%s differs and should not (equal property values, or the same profile outcome)", bean)
		}
	}
	if p.Different.Application != 5 || p.Different.Library != 1 {
		t.Errorf("different %+v, want 5 application and 1 library", p.Different)
	}
	// The condition class nothing implements is undecided; Stable, Plain
	// and the library bean the property keeps on in both are not.
	if p.Undecided.Application != 1 {
		t.Errorf("undecided %+v, want only the application bean behind OnWeird", p.Undecided)
	}
	if p.UndecidedBecause["condition demo.OnWeird has no implementation"] != 1 {
		t.Errorf("undecided because %v", p.UndecidedBecause)
	}
	for _, k := range []string{"profile dev", "profile prod", "cache.enabled", "gate.open", "lib.on"} {
		if p.Causes[k] == 0 {
			t.Errorf("cause %q missing from %v", k, p.Causes)
		}
	}
	if p.Candidates != p.Same.Total()+p.Different.Total()+p.Undecided.Total() {
		t.Errorf("candidates %d != same %d + different %d + undecided %d", p.Candidates, p.Same.Total(), p.Different.Total(), p.Undecided.Total())
	}
	if p.Same.Application < 3 { // App, Stable, Plain at least
		t.Errorf("same application candidates %d", p.Same.Application)
	}

	// Operations: /greet, /cache and /gated reach a candidate that
	// differs; /weird reaches the undecided one; /stable and /plain
	// neither. /lib reaches the library class, which is kept, so its
	// bean is reached too.
	if p.Operations != 7 {
		t.Errorf("operations %d", p.Operations)
	}
	if p.OperationsDifferentApplication != 3 {
		t.Errorf("operations reaching a different application bean %d, want 3 (/greet, /cache, /gated)", p.OperationsDifferentApplication)
	}
	if p.OperationsDifferent != 4 {
		t.Errorf("operations reaching a different bean %d, want 4 (those and /lib)", p.OperationsDifferent)
	}
	if p.OperationsUndecided != 1 {
		t.Errorf("operations reaching an undecided bean %d, want 1 (/weird)", p.OperationsUndecided)
	}
	if d := diff["devGreeter"]; d.Operations != 1 {
		t.Errorf("devGreeter reached by %d operations, want 1", d.Operations)
	}

	// A property that cannot be read leaves the bean undecided, not
	// different.
	ph := pairOf(t, e, "dev", "ph")
	if ph.NotMeasured != "" {
		t.Fatalf("dev / ph: %s", ph.NotMeasured)
	}
	if _, ok := differing(ph)["cache"]; ok {
		t.Error("cache differs between dev and ph, but ph cannot read cache.enabled")
	}
	if ph.UndecidedBecause["a guard could not be answered: cannot resolve placeholder 'no.such.key' in value \"${no.such.key}\""] == 0 {
		// The text is rt/config's; only its presence matters.
		found := false
		for k := range ph.UndecidedBecause {
			found = found || strings.Contains(k, "no.such.key")
		}
		if !found {
			t.Errorf("dev / ph: undecided because %v, want an unresolved placeholder", ph.UndecidedBecause)
		}
	}
	if ph.Undecided.Application < 2 {
		t.Errorf("dev / ph undecided %+v, want OnWeird's bean and Cache", ph.Undecided)
	}

	// Pairs with a configuration that cannot be built are not measured,
	// and say which and why.
	for _, other := range []string{"nofiles", "sql", "missing", "bad", "elsewhere", "misnamed"} {
		q := pairOf(t, e, "dev", other)
		if q.NotMeasured == "" || !strings.Contains(q.NotMeasured, "configuration "+other+": ") || q.Candidates != 0 {
			t.Errorf("dev / %s: %+v", other, q)
		}
	}
	// 10 configurations make 45 pairs.
	if len(e.Pairs) != 45 {
		t.Errorf("pairs %d, want 45", len(e.Pairs))
	}
}

func keys(m map[string]EnvDifference) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// A service with fewer than two reference configurations has nothing to
// compare.
func TestEnvironmentsNeedTwo(t *testing.T) {
	s := measureTestApp(t, []ReferenceConfig{{Name: "dev", Files: []string{"src/main/resources/application-dev.properties"}}})
	if s.Environments != nil {
		t.Errorf("one configuration: %+v", s.Environments)
	}
}

func TestSpread(t *testing.T) {
	for _, c := range []struct {
		in   []float64
		want Spread
	}{
		{nil, Spread{}},
		{[]float64{7}, Spread{7, 7, 7}},
		{[]float64{50, 0, 10}, Spread{10, 0, 50}},
		{[]float64{0, 1, 2.5, 100}, Spread{1.8, 0, 100}},
	} {
		if got := spread(c.in); got != c.want {
			t.Errorf("spread(%v) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

// The corpus-wide counts and sentence come from the measured pairs
// only.
func TestAggregateEnvironments(t *testing.T) {
	pair := func(a, b string, appDiff, ops, reach int, not string, causes map[string]int) EnvPair {
		return EnvPair{A: a, B: b, NotMeasured: not, Different: Split{Application: appDiff}, Operations: ops, OperationsDifferent: reach, OperationsDifferentApplication: reach, Causes: causes}
	}
	r := &Report{Services: []*Service{
		{Name: "a", Environments: &Environments{Pairs: []EnvPair{
			pair("x", "y", 2, 100, 40, "", map[string]int{"profile dev": 2}),
			pair("x", "z", 0, 100, 0, "", nil),
			pair("y", "z", 0, 0, 0, "configuration z: lists no configuration file", nil),
		}}},
		{Name: "b", Environments: &Environments{Pairs: []EnvPair{pair("p", "q", 1, 10, 10, "", map[string]int{"profile dev": 1, "k.on": 1})}}},
		{Name: "c"},
	}}
	aggregateEnvironments(r)
	e := r.Environments
	if e.ServicesWithPairs != 2 || e.PairsMeasured != 3 || e.PairsNotMeasured != 1 || e.PairsWithApplicationDifference != 2 {
		t.Errorf("%+v", e)
	}
	if e.OperationsReachingDifferent != (Spread{Median: 40, Min: 0, Max: 100}) {
		t.Errorf("spread %+v", e.OperationsReachingDifferent)
	}
	if len(e.Causes) != 2 || e.Causes[0] != (Ranked{"profile dev", 2}) {
		t.Errorf("causes %+v", e.Causes)
	}
	for _, want := range []string{"Of the 3 measured pairs", "in 2 of the 0 services", "in 2 of them", "40.0% at the median", "from 0.0% to 100.0%", "1 further pairs could not be measured"} {
		if !strings.Contains(r.Verdict.EnvironmentsStatement, want) {
			t.Errorf("statement %q lacks %q", r.Verdict.EnvironmentsStatement, want)
		}
	}
}
