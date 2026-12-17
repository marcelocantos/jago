// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnreadableHandlerIsNotConvertible(t *testing.T) {
	jar := springJar(t, map[string]string{
		"example/Ok.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@SpringBootApplication
public class Ok {
  public static void main(String[] args) {}
  @RestController
  public static class Api {
    @GetMapping("/ok")
    public String get() { return "hello"; }
  }
}
`,
	}, "example.Ok")
	corruptHandler(t, jar, "example/Ok$Api.class")
	rep, err := assess(tryOptions{Path: jar})
	if err == nil || rep == nil || rep.Status != "incomplete" {
		t.Fatalf("err=%v status=%v", err, statusOf(rep))
	}
	text := renderTry(rep)
	if strings.Contains(text, "would convert") {
		t.Fatalf("unreadable handler claimed conversion:\n%s", text)
	}
	if !strings.Contains(rep.Diagnostic, "opcode") && !strings.Contains(rep.Diagnostic, "could not read") && !strings.Contains(strings.ToLower(rep.Diagnostic), "unreadable") {
		t.Fatal(rep.Diagnostic)
	}
}

func TestTruncatedControllerIsIncomplete(t *testing.T) {
	src := petclinicJar(t)
	jar := filepath.Join(t.TempDir(), "truncated.jar")
	if err := truncateEntry(src, jar, "BOOT-INF/classes/org/springframework/samples/petclinic/owner/OwnerController.class", 60); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	if err == nil || rep.Status != "incomplete" {
		t.Fatalf("err=%v status=%s diag=%s", err, rep.Status, rep.Diagnostic)
	}
	if !strings.Contains(rep.Diagnostic, "OwnerController") {
		t.Fatal(rep.Diagnostic)
	}
	for _, op := range rep.Operations {
		if op.WouldConvert {
			t.Fatalf("convertible after a truncated class: %s", op.Name)
		}
	}
}

func TestMissingStartClassDoesNotPanic(t *testing.T) {
	jar := filepath.Join(t.TempDir(), "missing.jar")
	manifest := "Manifest-Version: 1.0\nStart-Class: missing.App\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\n"
	if err := writeZip(jar, map[string]string{
		"META-INF/MANIFEST.MF":               manifest,
		"BOOT-INF/classes/missing/App.class": "not-a-class",
	}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("panic: %v", rec)
		}
	}()
	rep, err := assess(tryOptions{Path: jar})
	if rep == nil {
		t.Fatal(err)
	}
	if err == nil || rep.Status != "incomplete" {
		t.Fatalf("err=%v status=%s", err, rep.Status)
	}
	raw, merr := jsonMarshal(rep)
	if merr != nil || !bytes.Contains(raw, []byte(`"status"`)) {
		t.Fatalf("no structured report: %v %s", merr, raw)
	}
	if !strings.Contains(rep.Diagnostic, "missing/App") && !strings.Contains(rep.Diagnostic, "missing.App") && !strings.Contains(rep.Diagnostic, "start class") {
		t.Fatal(rep.Diagnostic)
	}
}

func TestArchiveIsNotASilentEmptySuccess(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{"boot dir only", map[string]string{"BOOT-INF/": ""}},
		{"garbage class", map[string]string{"BOOT-INF/classes/A.class": "not-a-class"}},
		{"plain class", map[string]string{"BOOT-INF/classes/example/Plain.class": string(plainClass(t))}},
		{"plain war", map[string]string{"WEB-INF/classes/example/Plain.class": string(plainClass(t))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jar := filepath.Join(t.TempDir(), "app.jar")
			if err := writeZip(jar, tc.files); err != nil {
				t.Fatal(err)
			}
			rep, err := assess(tryOptions{Path: jar})
			if err == nil || rep.Status != "incomplete" {
				t.Fatalf("err=%v status=%s\n%s", err, rep.Status, renderTry(rep))
			}
			if strings.Contains(renderTry(rep), "would convert") {
				t.Fatal(renderTry(rep))
			}
		})
	}
}

func TestInvalidNestedJarDoesNotClaimAnalyses(t *testing.T) {
	jar := filepath.Join(t.TempDir(), "app.jar")
	if err := writeZip(jar, map[string]string{
		"BOOT-INF/classes/example/A.class": string(plainClass(t)),
		"BOOT-INF/lib/bad.jar":             "not-a-zip",
	}); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	if err == nil || rep.Status != "incomplete" {
		t.Fatalf("err=%v status=%s", err, rep.Status)
	}
	if len(rep.Analyses) == 3 {
		t.Fatalf("analyses listed as run: %v", rep.Analyses)
	}
}

func TestSpringAppWithNoRoutesIsComplete(t *testing.T) {
	jar := springJar(t, map[string]string{
		"example/Quiet.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class Quiet {
  public static void main(String[] args) {}
}
`,
	}, "example.Quiet")
	rep, err := assess(tryOptions{Path: jar})
	if err != nil || rep.Status != "complete" || rep.Totals.Operations != 0 {
		t.Fatalf("err=%v status=%s ops=%d diag=%s", err, statusOf(rep), opsOf(rep), diagOf(rep))
	}
	if strings.Contains(renderTry(rep), "Incomplete analysis") {
		t.Fatal(renderTry(rep))
	}
}

func TestUnknownsMatchTheJVM(t *testing.T) {
	jar := springJar(t, map[string]string{
		"example/App.java": `package example;
import java.lang.reflect.Method;
import org.springframework.boot.CommandLineRunner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.ApplicationContext;
import org.springframework.context.annotation.Bean;
import org.springframework.scheduling.annotation.EnableScheduling;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.scheduling.config.ScheduledTaskHolder;
import org.springframework.stereotype.Component;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.handler.AbstractHandlerMethodMapping;
import org.springframework.web.servlet.mvc.method.RequestMappingInfo;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
@SpringBootApplication
@EnableScheduling
public class App {
  public static void main(String[] args) {
    SpringApplication app = new SpringApplication(App.class);
    app.setDefaultProperties(java.util.Map.of("api.path", "orders", "server.port", "0", "spring.autoconfigure.exclude",
      "org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration,org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration,org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration,org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration"));
    app.run(args);
  }
  @Bean CommandLineRunner dump(ApplicationContext ctx) {
    return args -> {
      RequestMappingHandlerMapping mappings = ctx.getBean("requestMappingHandlerMapping", RequestMappingHandlerMapping.class);
      ctx.getBean(Jobs.class).add(mappings);
      mappings.getHandlerMethods().keySet().forEach(k -> System.out.println("MAP " + k));
      int tasks = 0;
      for (ScheduledTaskHolder holder : ctx.getBeansOfType(ScheduledTaskHolder.class).values()) {
        tasks += holder.getScheduledTasks().size();
      }
      System.out.println("TASKS " + tasks);
      System.exit(0);
    };
  }
}
@Component
class Jobs {
  @Scheduled(fixedRate = 1000)
  @Scheduled(cron = "0 * * * * *")
  public void tick() {}
  public String runtime() { return "runtime"; }
  public void add(AbstractHandlerMethodMapping<RequestMappingInfo> mappings) throws Exception {
    Method m = getClass().getMethod("runtime");
    mappings.registerMapping(RequestMappingInfo.paths("/runtime").methods(org.springframework.web.bind.annotation.RequestMethod.GET).build(), this, m);
  }
}
@RestController
class Api {
  @GetMapping("/${api.path:configured}")
  public String get() { return "ok"; }
}
`,
	}, "example.App")
	jvm := bootSpring(t, jar)
	if !strings.Contains(jvm, "GET [/orders]") || !strings.Contains(jvm, "GET [/runtime]") {
		t.Fatalf("JVM mappings:\n%s", jvm)
	}
	if !strings.Contains(jvm, "TASKS 2") {
		t.Fatalf("JVM tasks:\n%s", jvm)
	}
	rep, err := assess(tryOptions{Path: jar})
	if rep == nil {
		t.Fatal(err)
	}
	if rep.UnknownsChecked.Scheduled < 1 {
		t.Fatalf("scheduled unknowns %d; JVM registered 2 triggers\n%s", rep.UnknownsChecked.Scheduled, renderTry(rep))
	}
	if rep.UnknownsChecked.Dynamic < 1 {
		t.Fatalf("dynamic unknowns %d; bytecode calls registerMapping\n%s", rep.UnknownsChecked.Dynamic, renderTry(rep))
	}
	if rep.UnknownsChecked.ConfigurationDependent < 1 {
		t.Fatalf("configuration-dependent unknowns %d; JVM registered /orders from a placeholder\n%s", rep.UnknownsChecked.ConfigurationDependent, renderTry(rep))
	}
	for _, op := range rep.Operations {
		if strings.Contains(op.Name, "${") && op.WouldConvert {
			t.Fatalf("placeholder route claimed conversion: %s", op.Name)
		}
	}
}

func TestTwoBootClassesWithoutStartClassAreUncertain(t *testing.T) {
	dir := t.TempDir()
	classes := filepath.Join(dir, "classes")
	compileSources(t, classes, map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App { public static void main(String[] args) { org.springframework.boot.SpringApplication.run(App.class, args); } }
`,
		"other/Other.java": `package other;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class Other { public static void main(String[] args) {} }
`,
	})
	files := map[string]string{}
	filepath.WalkDir(classes, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".class") {
			return nil
		}
		rel, _ := filepath.Rel(classes, p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files["BOOT-INF/classes/"+filepath.ToSlash(rel)] = string(data)
		return nil
	})
	jar := filepath.Join(dir, "app.jar")
	if err := writeZip(jar, files); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	if err == nil || rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, "ownership") {
		t.Fatalf("err=%v status=%s diag=%s", err, statusOf(rep), diagOf(rep))
	}
}

func TestLibControllerOwnershipIsUncertain(t *testing.T) {
	dir := t.TempDir()
	classes := filepath.Join(dir, "classes")
	compileSources(t, classes, map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App { public static void main(String[] args) { org.springframework.boot.SpringApplication.run(App.class, args); } }
`,
		"example/Extra.java": `package example;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@RestController
public class Extra {
  @GetMapping("/from-lib") public String get() { return "x"; }
}
`,
	})
	lib := filepath.Join(dir, "mod.jar")
	if err := zipDir(lib, classes, map[string]string{"example/Extra.class": "example/Extra.class"}); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(dir, "app.jar")
	extra := annotationLibs(t)
	extra["BOOT-INF/lib/mod.jar"] = lib
	if err := bootJar(jar, "example.App", classes, map[string]string{"BOOT-INF/classes/example/App.class": filepath.Join(classes, "example", "App.class")}, extra); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	if err == nil || rep.Status != "incomplete" {
		t.Fatalf("err=%v status=%s\n%s", err, statusOf(rep), renderTry(rep))
	}
	if !strings.Contains(strings.ToLower(rep.Diagnostic), "ownership") && !strings.Contains(rep.Diagnostic, "Extra") {
		t.Fatal(rep.Diagnostic)
	}
	for _, op := range rep.Operations {
		if op.WouldConvert {
			t.Fatalf("convertible while ownership is uncertain: %s", op.Name)
		}
	}
}

func TestSecondApplicationIsNotConvertible(t *testing.T) {
	jar := springJar(t, map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@SpringBootApplication
public class App { public static void main(String[] args) { org.springframework.boot.SpringApplication.run(App.class, args); } }
@RestController
class Mine { @GetMapping("/mine") public String get() { return "ok"; } }
`,
		"other/OtherApp.java": `package other;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@SpringBootApplication
public class OtherApp { public static void main(String[] args) { org.springframework.boot.SpringApplication.run(OtherApp.class, args); } }
@RestController
class Theirs { @GetMapping("/other") public String get() { return "ok"; } }
`,
	}, "example.App")
	rep, err := assess(tryOptions{Path: jar})
	if rep == nil {
		t.Fatal(err)
	}
	for _, op := range rep.Operations {
		if op.Name == "GET /other" {
			t.Fatalf("unselected application route in the report (status=%s convert=%v)", rep.Status, op.WouldConvert)
		}
	}
}

func TestBuildUsesTheProducedJar(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(target, "stale.jar")
	if err := writeStoredZip(stale, map[string]string{"BOOT-INF/classes/stale/A.class": string(plainClass(t)), "pad.bin": strings.Repeat("x", 200000)}); err != nil {
		t.Fatal(err)
	}
	produced := filepath.Join(target, "app.jar")
	fresh := springJar(t, map[string]string{
		"example/Quiet.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class Quiet { public static void main(String[] args) {} }
`,
	}, "example.Quiet")
	script := filepath.Join(root, "mvnw")
	body := "#!/bin/sh\ncp " + fresh + " " + produced + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: root, Build: true})
	if rep == nil {
		t.Fatal(err)
	}
	got := rep.Build.Jar
	if got == "" {
		got = rep.Input
	}
	if strings.Contains(got, "stale") {
		t.Fatalf("assessed the stale jar %s\n%s", got, rep.Diagnostic)
	}
	if err != nil && !strings.Contains(strings.ToLower(rep.Diagnostic), "ambigu") {
		t.Fatalf("err=%v jar=%s diag=%s", err, got, rep.Diagnostic)
	}
	if err == nil && !strings.Contains(got, "app.jar") {
		t.Fatalf("jar %s", got)
	}
}

func TestRelativeBuildPath(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "source")
	if err := os.MkdirAll(filepath.Join(root, "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "ran")
	script := filepath.Join(root, "mvnw")
	jar := filepath.Join(root, "target", "current.jar")
	quiet := springJar(t, map[string]string{
		"example/Quiet.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class Quiet { public static void main(String[] args) {} }
`,
	}, "example.Quiet")
	body := "#!/bin/sh\necho ran > " + marker + "\ncp " + quiet + " " + jar + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	rep, err := assess(tryOptions{Path: "source", Build: true})
	if _, statErr := os.Stat(marker); statErr != nil {
		t.Fatalf("wrapper did not run: %v diag=%s", statErr, diagOf(rep))
	}
	if err != nil || !strings.Contains(rep.Build.Jar, "current.jar") {
		t.Fatalf("err=%v jar=%s diag=%s", err, rep.Build.Jar, diagOf(rep))
	}
	if rep.Network {
		t.Fatal("network observed without a network call from jago")
	}
}

func TestBuildDotFindsWrapperAndRelativeJar(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	quiet := springJar(t, map[string]string{
		"example/Quiet.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class Quiet { public static void main(String[] args) {} }
`,
	}, "example.Quiet")
	jar := filepath.Join(root, "target", "current.jar")
	script := filepath.Join(root, "mvnw")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncp "+quiet+" "+jar+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	rep, err := assess(tryOptions{Path: ".", Build: true})
	if err != nil || !strings.Contains(rep.Build.Jar, "current.jar") {
		t.Fatalf("err=%v jar=%s diag=%s", err, jarOf(rep), diagOf(rep))
	}
}

func TestBuildThatDoesNotStartIsNotARun(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mvnw"), []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: root, Build: true})
	if err == nil {
		t.Fatal("expected failure")
	}
	if rep.Build.Ran || rep.Network {
		t.Fatalf("ran=%v network=%v", rep.Build.Ran, rep.Network)
	}
}

func TestInstallGuideStopsAfterChecksumFailure(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "install.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "shasum -a 256 -c jago.sha256 &&") {
		t.Fatal("checksum is not chained with &&")
	}
	if !strings.Contains(text, "jago.rev") {
		t.Fatal("guide does not check the expected revision")
	}
	if !strings.Contains(text, "docs/try/petclinic.txt") || !strings.Contains(text, "copy") && !strings.Contains(text, "Copy") {
		t.Fatal("guide does not tell the reader to bring the reference reports")
	}
}

func springJar(t *testing.T, sources map[string]string, start string) string {
	t.Helper()
	dir := t.TempDir()
	classes := filepath.Join(dir, "classes")
	file := strings.ReplaceAll(start, ".", "/") + ".java"
	if source, ok := sources[file]; ok {
		_, simple, _ := strings.Cut(file, "/")
		for strings.Contains(simple, "/") {
			_, simple, _ = strings.Cut(simple, "/")
		}
		simple = strings.TrimSuffix(simple, ".java")
		sources[file] = installFixtureMain(source, simple)
	}
	compileSources(t, classes, sources)
	jar := filepath.Join(dir, "app.jar")
	rel := map[string]string{}
	filepath.WalkDir(classes, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".class") {
			return nil
		}
		rel[p], _ = filepath.Rel(classes, p)
		return nil
	})
	files := map[string]string{}
	for abs, r := range rel {
		files["BOOT-INF/classes/"+filepath.ToSlash(r)] = abs
	}
	if err := bootJar(jar, start, classes, files, annotationLibs(t)); err != nil {
		t.Fatal(err)
	}
	return jar
}

func installFixtureMain(source, name string) string {
	launch := "public static void main(String[] args) { org.springframework.boot.SpringApplication.run(" + name + ".class, args); }"
	const empty = "public static void main(String[] args) {}"
	if strings.Contains(source, empty) {
		return strings.Replace(source, empty, launch, 1)
	}
	if strings.Contains(source, " void main(") {
		return source
	}
	class := "class " + name + " {"
	return strings.Replace(source, class, class+"\n"+launch, 1)
}

func compileSources(t *testing.T, dest string, sources map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	var files []string
	for name, body := range sources {
		path := filepath.Join(dest, "..", "src", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}
	args := append([]string{"--release", "17", "-cp", springClasspath(t), "-d", dest}, files...)
	cmd := exec.Command("javac", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
}

func springClasspath(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "libs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(petclinicJar(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var paths []string
	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, "BOOT-INF/lib/") || !strings.HasSuffix(f.Name, ".jar") {
			continue
		}
		base := filepath.Base(f.Name)
		if strings.Contains(base, "thymeleaf") || strings.Contains(base, "h2-") || strings.Contains(base, "mysql") || strings.Contains(base, "postgresql") {
			continue
		}
		dest := filepath.Join(dir, base)
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf, err := readAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, buf, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, dest)
	}
	if len(paths) == 0 {
		t.Fatal("no spring jars in petclinic")
	}
	return strings.Join(paths, string(os.PathListSeparator))
}

func annotationLibs(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, path := range strings.Split(springClasspath(t), string(os.PathListSeparator)) {
		base := filepath.Base(path)
		if (strings.HasPrefix(base, "spring-boot-") && base[len("spring-boot-")] >= '0' && base[len("spring-boot-")] <= '9') || strings.HasPrefix(base, "spring-web-") || strings.HasPrefix(base, "spring-context-") || strings.HasPrefix(base, "spring-core-") || strings.HasPrefix(base, "spring-beans-") || strings.HasPrefix(base, "spring-aop-") || strings.HasPrefix(base, "spring-boot-autoconfigure-") {
			out["BOOT-INF/lib/"+base] = path
		}
	}
	if len(out) == 0 {
		t.Fatal("annotation jars not found")
	}
	return out
}

func petclinicJar(t *testing.T) string {
	t.Helper()
	jar := os.Getenv("JAGO_PETCLINIC_JAR")
	if jar == "" {
		jar = "/Volumes/Storage/worktrees/jago-census/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
	}
	if _, err := os.Stat(jar); err != nil {
		t.Skip(err)
	}
	return jar
}

func bootJar(dest, start, classes string, classFiles map[string]string, extra map[string]string) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	mf, err := w.Create("META-INF/MANIFEST.MF")
	if err != nil {
		return err
	}
	fmt.Fprintf(mf, "Manifest-Version: 1.0\nStart-Class: %s\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\n", start)
	for name, src := range classFiles {
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	for name, src := range extra {
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	return w.Close()
}

func bootSpring(t *testing.T, jar string) string {
	t.Helper()
	dir := t.TempDir()
	r, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	classes := filepath.Join(dir, "classes")
	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, "BOOT-INF/classes/") || strings.HasSuffix(f.Name, "/") {
			continue
		}
		rel := strings.TrimPrefix(f.Name, "BOOT-INF/classes/")
		dest := filepath.Join(classes, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			t.Fatal(err)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := readAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("java", "-Dserver.address=127.0.0.1", "-cp", classes+string(os.PathListSeparator)+springClasspath(t), "example.App")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil && !strings.Contains(string(out), "MAP ") {
		t.Fatalf("boot: %v\n%s", err, out)
	}
	return string(out)
}

func corruptHandler(t *testing.T, jar, class string) {
	t.Helper()
	data := readZipEntry(t, jar, "BOOT-INF/classes/"+class)
	broken, err := corruptFirstOpcode(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := replaceZipEntry(jar, "BOOT-INF/classes/"+class, broken); err != nil {
		t.Fatal(err)
	}
}

func corruptFirstOpcode(data []byte) ([]byte, error) {
	if len(data) < 10 || binary.BigEndian.Uint32(data) != 0xCAFEBABE {
		return nil, fmt.Errorf("not a class file")
	}
	i := 8
	cp := int(binary.BigEndian.Uint16(data[i:]))
	i += 2
	utf := map[int]string{}
	for n := 1; n < cp; n++ {
		tag := data[i]
		i++
		switch tag {
		case 1:
			nlen := int(binary.BigEndian.Uint16(data[i:]))
			i += 2
			utf[n] = string(data[i : i+nlen])
			i += nlen
		case 7, 8, 16, 19, 20:
			i += 2
		case 15:
			i += 3
		case 3, 4, 9, 10, 11, 12, 17, 18:
			i += 4
		case 5, 6:
			i += 8
			n++
		default:
			return nil, fmt.Errorf("cp tag %d", tag)
		}
	}
	i += 2 + 2 + 2
	ic := int(binary.BigEndian.Uint16(data[i:]))
	i += 2 + ic*2
	fc := int(binary.BigEndian.Uint16(data[i:]))
	i += 2
	for n := 0; n < fc; n++ {
		i += 6
		ac := int(binary.BigEndian.Uint16(data[i:]))
		i += 2
		for a := 0; a < ac; a++ {
			i += 2
			al := int(binary.BigEndian.Uint32(data[i:]))
			i += 4 + al
		}
	}
	mc := int(binary.BigEndian.Uint16(data[i:]))
	i += 2
	for n := 0; n < mc; n++ {
		i += 6
		ac := int(binary.BigEndian.Uint16(data[i:]))
		i += 2
		for a := 0; a < ac; a++ {
			nameIdx := int(binary.BigEndian.Uint16(data[i:]))
			i += 2
			al := int(binary.BigEndian.Uint32(data[i:]))
			i += 4
			if utf[nameIdx] == "Code" && al >= 8 {
				codeLen := int(binary.BigEndian.Uint32(data[i+4:]))
				if codeLen > 0 {
					out := append([]byte(nil), data...)
					out[i+8] = 0xff
					return out, nil
				}
			}
			i += al
		}
	}
	return nil, fmt.Errorf("no code")
}

func plainClass(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "Plain.java")
	if err := os.WriteFile(src, []byte("package example; public class Plain {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("javac", "--release", "17", "-d", dir, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("javac plain: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "example", "Plain.class"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func truncateEntry(src, dest, name string, keep int) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	found := false
	for _, zf := range r.File {
		if strings.HasSuffix(zf.Name, "/") {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		data, err := readAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if zf.Name == name {
			found = true
			if len(data) > keep {
				data = data[:keep]
			}
		}
		fw, err := w.Create(zf.Name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("entry %s not in %s", name, src)
	}
	return w.Close()
}

func replaceZipEntry(path, name string, data []byte) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer r.Close()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, zf := range r.File {
		if strings.HasSuffix(zf.Name, "/") {
			continue
		}
		body := data
		if zf.Name != name {
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			body, err = readAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
		}
		fw, err := w.Create(zf.Name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(body); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readZipEntry(t *testing.T, jar, name string) []byte {
	t.Helper()
	r, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			data, err := readAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
	}
	t.Fatalf("missing %s", name)
	return nil
}

func zipDir(dest, root string, rels map[string]string) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for name, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			return err
		}
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	return w.Close()
}

func writeStoredZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for name, body := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		fw, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, body); err != nil {
			return err
		}
	}
	return w.Close()
}

func readAll(r io.Reader) ([]byte, error) { return io.ReadAll(r) }

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func statusOf(rep *tryReport) string {
	if rep == nil {
		return ""
	}
	return rep.Status
}
func opsOf(rep *tryReport) int {
	if rep == nil {
		return -1
	}
	return rep.Totals.Operations
}
func diagOf(rep *tryReport) string {
	if rep == nil {
		return ""
	}
	return rep.Diagnostic
}
func jarOf(rep *tryReport) string {
	if rep == nil {
		return ""
	}
	return rep.Build.Jar
}
