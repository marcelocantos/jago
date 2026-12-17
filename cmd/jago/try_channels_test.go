// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

type springFixture struct {
	cp      string
	libs    map[string]string
	witness string
}

func (f springFixture) classpath() (string, map[string]string) { return f.cp, f.libs }

func newSpringFixture(t *testing.T) springFixture {
	t.Helper()
	cp := springClasspath(t)
	libs := map[string]string{}
	for _, file := range strings.Split(cp, string(os.PathListSeparator)) {
		name := filepath.Base(file)
		stem := strings.TrimPrefix(name, "spring-boot-")
		boot := stem != name && len(stem) > 0 && stem[0] >= '0' && stem[0] <= '9'
		if boot || strings.HasPrefix(name, "spring-boot-autoconfigure-") ||
			strings.HasPrefix(name, "spring-web-") || strings.HasPrefix(name, "spring-webmvc-") ||
			strings.HasPrefix(name, "spring-aop-") || strings.HasPrefix(name, "spring-core-") ||
			strings.HasPrefix(name, "spring-context-") || strings.HasPrefix(name, "spring-beans-") {
			libs["BOOT-INF/lib/"+name] = file
		}
	}
	witness := t.TempDir()
	const runner = `public class AssessmentWitness {
  public static void main(String[] args) throws Exception {
    Class<?> entry = Class.forName(args[0]);
    java.lang.reflect.Method main;
    try { main = entry.getMethod("witnessMain", String[].class); }
    catch (NoSuchMethodException absent) { main = entry.getMethod("main", String[].class); }
    main.invoke(null, (Object) new String[0]);
  }
}`
	source := filepath.Join(witness, "AssessmentWitness.java")
	if err := os.WriteFile(source, []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("javac", "--release", "17", "-d", witness, source)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile JVM witness: %v\n%s", err, out)
	}
	return springFixture{cp: cp, libs: libs, witness: witness}
}
func (fixture springFixture) compile(t *testing.T, dest string, sources map[string]string) {
	t.Helper()
	cp, _ := fixture.classpath()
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
	args := append([]string{"--release", "17", "-cp", cp, "-d", dest}, files...)
	cmd := exec.Command("javac", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
}

func (fixture springFixture) jar(t *testing.T, start string, sources map[string]string, extraResources map[string][]byte, extraLibs map[string]string) string {
	t.Helper()
	_, annLibs := fixture.classpath()
	dir := t.TempDir()
	classes := filepath.Join(dir, "classes")
	file := strings.ReplaceAll(start, ".", "/") + ".java"
	if source, ok := sources[file]; ok {
		if !strings.Contains(source, "new SpringApplication(App.class, remote.RemoteApi.class)") {
			sources[file] = installFixtureMain(strings.Replace(source, "public static void main(", "public static void witnessMain(", 1), path.Base(strings.TrimSuffix(file, ".java")))
		}
	}
	fixture.compile(t, classes, sources)

	jar := filepath.Join(dir, "app.jar")
	f, err := os.Create(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	mf, err := w.Create("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(mf, "Manifest-Version: 1.0\nStart-Class: %s\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\n", start)

	filepath.WalkDir(classes, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".class") {
			return nil
		}
		rel, _ := filepath.Rel(classes, p)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fw, err := w.Create("BOOT-INF/classes/" + filepath.ToSlash(rel))
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(data)
		return nil
	})
	for name, data := range extraResources {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(data)
	}
	libs := map[string]string{}
	for k, v := range annLibs {
		libs[k] = v
	}
	for k, v := range extraLibs {
		libs[k] = v
	}
	for name, src := range libs {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write(data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return jar
}

func (fixture springFixture) boot(t *testing.T, jar string, mainClass string, extraCP []string) (string, error) {
	t.Helper()
	cp, _ := fixture.classpath()
	dir := t.TempDir()
	r, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	classes := filepath.Join(dir, "classes")
	os.MkdirAll(classes, 0o755)
	var libCP []string
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if strings.HasPrefix(f.Name, "BOOT-INF/classes/") {
			rel := strings.TrimPrefix(f.Name, "BOOT-INF/classes/")
			dest := filepath.Join(classes, rel)
			os.MkdirAll(filepath.Dir(dest), 0o755)
			rc, _ := f.Open()
			data, _ := readAll(rc)
			rc.Close()
			os.WriteFile(dest, data, 0o644)
		}
	}
	libCP = append(libCP, classes)
	libCP = append(libCP, extraCP...)
	libCP = append(libCP, cp)
	libCP = append(libCP, fixture.witness)
	cmd := exec.Command("java", "-cp", strings.Join(libCP, string(os.PathListSeparator)), "AssessmentWitness", mainClass)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const bootDumpMain = `
  public static void main(String[] args) throws Exception {
    try (var ctx = org.springframework.boot.SpringApplication.run(App.class,
        "--server.port=0", "--server.shutdown=immediate", "--spring.autoconfigure.exclude=" +
        "org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration," +
        "org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration," +
        "org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration," +
        "org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration")) {
      var mappings = ctx.getBean("requestMappingHandlerMapping", org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping.class);
      mappings.getHandlerMethods().forEach((k, v) -> System.out.println("MAP " + k + " -> " + v.getBeanType().getName() + "#" + v.getMethod().getName()));
      try {
        var rfm = ctx.getBean("routerFunctionMapping", org.springframework.web.servlet.function.support.RouterFunctionMapping.class);
        System.out.println("ROUTER " + rfm.getRouterFunction());
      } catch (Exception ignored) {}
      try {
        var bnm = ctx.getBean("beanNameHandlerMapping", org.springframework.web.servlet.handler.BeanNameUrlHandlerMapping.class);
        System.out.println("BEANNAME " + bnm.getHandlerMap().keySet());
      } catch (Exception ignored) {}
      System.out.println("CONTEXT=" + ((org.springframework.web.context.WebApplicationContext) ctx).getServletContext().getContextPath());
      System.out.println("MAP done");
    }
  }
`

func TestTryChannelsAgainstJVM(t *testing.T) {
	fixture := newSpringFixture(t)
	t.Run("AutoConfigImportsInApp", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "local"; } }`,
			"remote/ExtraAutoConfig.java": `package remote;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.context.annotation.Bean;
@AutoConfiguration
public class ExtraAutoConfig {
  @Bean public RemoteApi remoteApi() { return new RemoteApi(); }
}`,
			"remote/RemoteApi.java": `package remote;
import org.springframework.web.bind.annotation.*;
@RestController public class RemoteApi { @GetMapping("/remote") public String get() { return "remote"; } }`,
		}, map[string][]byte{
			"BOOT-INF/classes/META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports": []byte("remote.ExtraAutoConfig\n"),
		}, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/remote]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "AutoConfiguration.imports")
	})
	t.Run("AutoConfigImportsInLib", func(t *testing.T) {
		t.Parallel()
		libDir := t.TempDir()
		libClasses := filepath.Join(libDir, "classes")
		fixture.compile(t, libClasses, map[string]string{
			"remote/ExtraAutoConfig.java": `package remote;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.context.annotation.Bean;
@AutoConfiguration
public class ExtraAutoConfig {
  @Bean public RemoteApi remoteApi() { return new RemoteApi(); }
}`,
			"remote/RemoteApi.java": `package remote;
import org.springframework.web.bind.annotation.*;
@RestController public class RemoteApi { @GetMapping("/remote-lib") public String get() { return "remote"; } }`,
		})
		starterJar := filepath.Join(libDir, "my-starter.jar")
		f, _ := os.Create(starterJar)
		zw := zip.NewWriter(f)
		for _, rel := range []string{"remote/ExtraAutoConfig.class", "remote/RemoteApi.class"} {
			b, _ := os.ReadFile(filepath.Join(libClasses, rel))
			w, _ := zw.Create(rel)
			w.Write(b)
		}
		w, _ := zw.Create("META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports")
		w.Write([]byte("remote.ExtraAutoConfig\n"))
		zw.Close()
		f.Close()

		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "local"; } }`,
		}, nil, map[string]string{"BOOT-INF/lib/my-starter.jar": starterJar})
		jvm, jerr := fixture.boot(t, jar, "example.App", []string{starterJar})
		if jerr != nil || !strings.Contains(jvm, "GET [/remote-lib]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "AutoConfiguration.imports")
	})
	t.Run("SpringFactoriesInitializer", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "local"; } }`,
			"remote/Init.java": `package remote;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.support.GenericApplicationContext;
public class Init implements ApplicationContextInitializer<GenericApplicationContext> {
  @Override public void initialize(GenericApplicationContext ctx) {
    ctx.registerBean(RemoteApi.class);
  }
}`,
			"remote/RemoteApi.java": `package remote;
import org.springframework.web.bind.annotation.*;
@RestController public class RemoteApi { @GetMapping("/factory-remote") public String get() { return "r"; } }`,
		}, map[string][]byte{
			"BOOT-INF/classes/META-INF/spring.factories": []byte("org.springframework.context.ApplicationContextInitializer=remote.Init\n"),
		}, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/factory-remote]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "spring.factories")
	})
	t.Run("SpringComponentsIndex", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/UnindexedApi.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class UnindexedApi { @GetMapping("/unindexed") public String get() { return "no"; } }`,
			"example/IndexedApi.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class IndexedApi { @GetMapping("/indexed") public String get() { return "yes"; } }`,
		}, map[string][]byte{
			"BOOT-INF/classes/META-INF/spring.components": []byte("example.IndexedApi=org.springframework.stereotype.Component\n"),
		}, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/indexed]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "spring.components")
	})
	t.Run("BeanReturningRemoteController", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
@SpringBootApplication
public class App {
  @Bean public remote.RemoteApi remoteApi() { return new remote.RemoteApi(); }
` + bootDumpMain + `}`,
			"remote/RemoteApi.java": `package remote;
import org.springframework.web.bind.annotation.*;
@RestController public class RemoteApi { @GetMapping("/bean-remote") public String get() { return "r"; } }`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/bean-remote]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "remote/RemoteApi")
	})
	t.Run("BeanRemoteControllerAdviceJVM", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.web.method.ControllerAdviceBean;
@SpringBootApplication
public class App {
  @Bean public remote.GlobalAdvice globalAdvice() { return new remote.GlobalAdvice(); }
  public static void main(String[] args) {
    try (var ctx = org.springframework.boot.SpringApplication.run(App.class,
        "--server.port=0", "--server.shutdown=immediate", "--spring.autoconfigure.exclude=" +
        "org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration," +
        "org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration," +
        "org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration," +
        "org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration")) {
      var beans = ControllerAdviceBean.findAnnotatedBeans(ctx);
      beans.forEach(b -> System.out.println("ADVICE=" + b.getBeanType().getName()));
    }
  }
}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "ok"; } }`,
			"remote/GlobalAdvice.java": `package remote;
import org.springframework.web.bind.annotation.*;
@RestControllerAdvice
public class GlobalAdvice {
  @ExceptionHandler(Exception.class)
  public String handle(Exception e) {
    if (Boolean.getBoolean("never")) System.loadLibrary("jago_assessment_fixture");
    return "err";
  }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "ADVICE=remote.GlobalAdvice") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "remote/GlobalAdvice")
	})
	t.Run("MainPassesExtraSource", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {
  public static void main(String[] args) {
    try (var ctx = new SpringApplication(App.class, remote.RemoteApi.class).run(
        "--server.port=0", "--server.shutdown=immediate", "--spring.autoconfigure.exclude=" +
        "org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration," +
        "org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration," +
        "org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration," +
        "org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration")) {
      var mappings = ctx.getBean("requestMappingHandlerMapping", org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping.class);
      mappings.getHandlerMethods().keySet().forEach(k -> System.out.println("MAP " + k));
      System.out.println("MAP done");
    }
  }
}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "l"; } }`,
			"remote/RemoteApi.java": `package remote;
import org.springframework.web.bind.annotation.*;
@RestController public class RemoteApi { @GetMapping("/main-extra") public String get() { return "r"; } }`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/main-extra]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "main")
	})
	t.Run("BeanRouterFunction", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.web.servlet.function.*;
@SpringBootApplication
public class App {
  @Bean public RouterFunction<ServerResponse> routes() {
    return RouterFunctions.route().GET("/fn", req -> ServerResponse.ok().body("hi")).build();
  }
` + bootDumpMain + `}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "ROUTER ") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "routes")
		if rep.UnknownsChecked.Dynamic != 1 {
			t.Fatalf("expected one dynamic registration, got %v", rep.Unknowns)
		}
	})
	t.Run("ComponentRouterFunctionWithWebMvc", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/MyRouter.java": `package example;
import java.util.Optional;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.function.*;
@Component
public class MyRouter implements RouterFunction<ServerResponse> {
  @Override public Optional<HandlerFunction<ServerResponse>> route(ServerRequest req) {
    if ("/comp-fn".equals(req.path())) return Optional.of(r -> ServerResponse.ok().body("hi"));
    return Optional.empty();
  }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "MyRouter") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "MyRouter")
		if rep.UnknownsChecked.Dynamic != 1 {
			t.Fatalf("expected one dynamic registration, got %v", rep.Unknowns)
		}
	})
	t.Run("BeanNameHttpRequestHandler", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Legacy.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.HttpRequestHandler;
import jakarta.servlet.http.*;
@Component("/legacy")
public class Legacy implements HttpRequestHandler {
  @Override public void handleRequest(HttpServletRequest req, HttpServletResponse res) {}
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "/legacy") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "HttpRequestHandler")
		if rep.UnknownsChecked.Dynamic != 1 {
			t.Fatalf("expected one dynamic registration, got %v", rep.Unknowns)
		}
	})
	t.Run("BeanNameMvcController", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Legacy.java": `package example;
import org.springframework.stereotype.Component;
import org.springframework.web.servlet.mvc.Controller;
import jakarta.servlet.http.*;
@Component("/legacy")
public class Legacy implements org.springframework.web.servlet.mvc.Controller {
  @Override public org.springframework.web.servlet.ModelAndView handleRequest(HttpServletRequest req, HttpServletResponse res) { return null; }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "/legacy") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "Controller")
		if rep.UnknownsChecked.Dynamic != 1 {
			t.Fatalf("expected one dynamic registration, got %v", rep.Unknowns)
		}
	})
	t.Run("CustomMainClass", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "l"; } }`,
			"other/RealMain.java": `package other;
public class RealMain { public static void main(String[] args) { System.out.println("REAL_MAIN"); } }`,
		}, nil, nil)
		if err := replaceZipEntry(jar, "META-INF/MANIFEST.MF", []byte("Manifest-Version: 1.0\nStart-Class: example.App\nMain-Class: other.RealMain\n")); err != nil {
			t.Fatal(err)
		}
		jvm, jerr := fixture.boot(t, jar, "other.RealMain", nil)
		if jerr != nil || !strings.Contains(jvm, "REAL_MAIN") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "Main-Class")
	})
	t.Run("ContextPathProperty", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "l"; } }`,
		}, map[string][]byte{
			"BOOT-INF/classes/application.properties": []byte("server.servlet.context-path=/v2\n"),
		}, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "CONTEXT=/v2") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "context-path")
	})
	t.Run("ContextPathYAML", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/local") public String get() { return "l"; } }`,
		}, map[string][]byte{
			"BOOT-INF/classes/application.yaml": []byte("server:\n  servlet:\n    context-path: /v2\n"),
		}, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "CONTEXT=/v2") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "context-path")
	})
	t.Run("MultiReleaseLibHelperBlocker", func(t *testing.T) {
		t.Parallel()
		libDir := t.TempDir()
		baseClasses := filepath.Join(libDir, "base")
		v17Classes := filepath.Join(libDir, "v17")
		fixture.compile(t, baseClasses, map[string]string{
			"acme/Helper.java": `package acme; public class Helper { public static String value() { return "v8"; } }`,
		})
		fixture.compile(t, v17Classes, map[string]string{
			"acme/Helper.java":   `package acme; public class Helper { public static String value() { return Helper17.boom(); } }`,
			"acme/Helper17.java": `package acme; public class Helper17 { public static String boom() { if (Boolean.getBoolean("never")) System.loadLibrary("jago_assessment_fixture"); return "v17"; } }`,
		})
		mrJar := filepath.Join(libDir, "mr-helper.jar")
		f, _ := os.Create(mrJar)
		zw := zip.NewWriter(f)
		mw, _ := zw.Create("META-INF/MANIFEST.MF")
		mw.Write([]byte("Manifest-Version: 1.0\nMulti-Release: true\n"))
		for _, pair := range [][2]string{
			{"acme/Helper.class", filepath.Join(baseClasses, "acme/Helper.class")},
			{"META-INF/versions/17/acme/Helper.class", filepath.Join(v17Classes, "acme/Helper.class")},
			{"META-INF/versions/17/acme/Helper17.class", filepath.Join(v17Classes, "acme/Helper17.class")},
		} {
			b, _ := os.ReadFile(pair[1])
			w, _ := zw.Create(pair[0])
			w.Write(b)
		}
		zw.Close()
		f.Close()

		// Compile App against baseClasses
		cp, annLibs := fixture.classpath()
		appDir := t.TempDir()
		appClasses := filepath.Join(appDir, "classes")
		os.MkdirAll(appClasses, 0o755)
		srcDir := filepath.Join(appDir, "src", "example")
		os.MkdirAll(srcDir, 0o755)
		os.WriteFile(filepath.Join(srcDir, "App.java"), []byte(`package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App { public static void main(String[] args) { System.out.println("VAL=" + acme.Helper.value()); } }`), 0o644)
		os.WriteFile(filepath.Join(srcDir, "Api.java"), []byte(`package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/mr-helper") public String get() { return acme.Helper.value(); } }`), 0o644)
		cmd := exec.Command("javac", "--release", "17", "-cp", baseClasses+string(os.PathListSeparator)+cp, "-d", appClasses,
			filepath.Join(srcDir, "App.java"), filepath.Join(srcDir, "Api.java"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("javac: %v\n%s", err, out)
		}
		jar := filepath.Join(appDir, "app.jar")
		jf, _ := os.Create(jar)
		jw := zip.NewWriter(jf)
		jmw, _ := jw.Create("META-INF/MANIFEST.MF")
		jmw.Write([]byte("Manifest-Version: 1.0\nStart-Class: example.App\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\n"))
		for _, rel := range []string{"example/App.class", "example/Api.class"} {
			b, _ := os.ReadFile(filepath.Join(appClasses, rel))
			w, _ := jw.Create("BOOT-INF/classes/" + rel)
			w.Write(b)
		}
		for k, v := range annLibs {
			b, _ := os.ReadFile(v)
			w, _ := jw.Create(k)
			w.Write(b)
		}
		mrb, _ := os.ReadFile(mrJar)
		w, _ := jw.Create("BOOT-INF/lib/mr-helper.jar")
		w.Write(mrb)
		jw.Close()
		jf.Close()

		jvm, jerr := fixture.boot(t, jar, "example.App", []string{mrJar})
		if jerr != nil || !strings.Contains(jvm, "VAL=v17") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "acme/Helper")
	})
	t.Run("DuplicateHelperAcrossTwoLibJars", func(t *testing.T) {
		t.Parallel()
		libDir := t.TempDir()
		c1 := filepath.Join(libDir, "c1")
		c2 := filepath.Join(libDir, "c2")
		fixture.compile(t, c1, map[string]string{
			"acme/Helper.java": `package acme; public class Helper { public static String value() { return "good"; } }`,
		})
		fixture.compile(t, c2, map[string]string{
			"acme/Helper.java":    `package acme; public class Helper { public static String value() { return HelperBad.boom(); } }`,
			"acme/HelperBad.java": `package acme; public class HelperBad { public static String boom() { if (Boolean.getBoolean("never")) System.loadLibrary("jago_assessment_fixture"); return "bad"; } }`,
		})
		mkJar := func(name, root string, rels []string) string {
			p := filepath.Join(libDir, name)
			f, _ := os.Create(p)
			zw := zip.NewWriter(f)
			for _, r := range rels {
				b, _ := os.ReadFile(filepath.Join(root, r))
				w, _ := zw.Create(r)
				w.Write(b)
			}
			zw.Close()
			f.Close()
			return p
		}
		j1 := mkJar("a-good.jar", c1, []string{"acme/Helper.class"})
		j2 := mkJar("b-bad.jar", c2, []string{"acme/Helper.class", "acme/HelperBad.class"})

		cp, annLibs := fixture.classpath()
		appDir := t.TempDir()
		appClasses := filepath.Join(appDir, "classes")
		os.MkdirAll(appClasses, 0o755)
		srcDir := filepath.Join(appDir, "src", "example")
		os.MkdirAll(srcDir, 0o755)
		os.WriteFile(filepath.Join(srcDir, "App.java"), []byte(`package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App { public static void main(String[] a) { System.out.println("VAL=" + acme.Helper.value()); } }`), 0o644)
		os.WriteFile(filepath.Join(srcDir, "Api.java"), []byte(`package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api { @GetMapping("/dup-lib") public String get() { return acme.Helper.value(); } }`), 0o644)
		cmd := exec.Command("javac", "--release", "17", "-cp", c1+string(os.PathListSeparator)+cp, "-d", appClasses,
			filepath.Join(srcDir, "App.java"), filepath.Join(srcDir, "Api.java"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("javac: %v\n%s", err, out)
		}
		jar := filepath.Join(appDir, "app.jar")
		jf, _ := os.Create(jar)
		jw := zip.NewWriter(jf)
		mw, _ := jw.Create("META-INF/MANIFEST.MF")
		mw.Write([]byte("Manifest-Version: 1.0\nStart-Class: example.App\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\n"))
		for _, rel := range []string{"example/App.class", "example/Api.class"} {
			b, _ := os.ReadFile(filepath.Join(appClasses, rel))
			w, _ := jw.Create("BOOT-INF/classes/" + rel)
			w.Write(b)
		}
		for k, v := range annLibs {
			b, _ := os.ReadFile(v)
			w, _ := jw.Create(k)
			w.Write(b)
		}
		for _, p := range []string{j1, j2} {
			b, _ := os.ReadFile(p)
			w, _ := jw.Create("BOOT-INF/lib/" + filepath.Base(p))
			w.Write(b)
		}
		jw.Close()
		jf.Close()
		jvm, jerr := fixture.boot(t, jar, "example.App", []string{j2, j1})
		if jerr != nil || !strings.Contains(jvm, "VAL=bad") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "acme/Helper")
	})
	t.Run("InheritedHandlerConcreteInitBlocker", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/BaseApi.java": `package example;
import org.springframework.web.bind.annotation.*;
public abstract class BaseApi {
  @GetMapping("/inherited")
  public String get() { return "ok"; }
}`,
			"example/ConcreteApi.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController
public class ConcreteApi extends BaseApi {
  public ConcreteApi() {
    if (Boolean.getBoolean("trigger.native")) {
      System.loadLibrary("nonexistent_native_lib");
    }
  }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/inherited]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || len(rep.Operations) != 1 || !hasBlockerAt(rep.Operations[0], "example/ConcreteApi") {
			t.Fatalf("expected a blocker from example/ConcreteApi, got %v\n%s", err, renderTry(rep))
		}
	})
	t.Run("VirtualDispatchInheritedFromBase", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {
  public static void main(String[] args) {
    Service s = new Impl();
    System.out.println("RESULT=" + s.work());
  }
}`,
			"example/Service.java": `package example;
public interface Service { default String work() { return "default"; } }`,
			"example/Base.java": `package example;
public class Base {
  public String work() {
    if (Boolean.getBoolean("never")) System.loadLibrary("jago_assessment_fixture");
    return "from-base";
  }
}`,
			"example/Impl.java": `package example;
public class Impl extends Base implements Service {}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController
public class Api {
  @GetMapping("/vdisp")
  public String get() {
    Service s = new Impl();
    return s.work();
  }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "RESULT=from-base") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || len(rep.Operations) != 1 || !hasBlockerAt(rep.Operations[0], "example/Base") {
			t.Fatalf("expected a blocker from example/Base, got %v\n%s", err, renderTry(rep))
		}
	})
	t.Run("PrivateSuperSpringInvoke", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {
  public static void main(String[] args) throws Exception {
    try (var ctx = org.springframework.boot.SpringApplication.run(App.class,
        "--server.port=0", "--server.shutdown=immediate", "--spring.autoconfigure.exclude=" +
        "org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration," +
        "org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration," +
        "org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration," +
        "org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration")) {
      var mappings = ctx.getBean("requestMappingHandlerMapping", org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping.class);
      mappings.getHandlerMethods().forEach((k, v) -> {
        if (k.toString().contains("/privshadow")) {
          try {
            Object bean = ctx.getBean(v.getBean().toString());
            Object res = v.getMethod().invoke(bean);
            System.out.println("BOUND=" + v.getMethod().getDeclaringClass().getName() + " RESULT=" + res);
          } catch (Exception e) {
            System.out.println("INVOKE_ERR=" + e);
          }
        }
      });
    }
  }
}`,
			"example/Base.java": `package example;
public class Base {
  private String get() { return "harmless"; }
}`,
			"example/DefaultApi.java": `package example;
import org.springframework.web.bind.annotation.*;
public interface DefaultApi {
  @GetMapping("/privshadow")
  default String get() {
    if (Boolean.getBoolean("never")) System.loadLibrary("jago_assessment_fixture");
    return "from-default";
  }
}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController
public class Api extends Base implements DefaultApi {}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "BOUND=example.DefaultApi RESULT=from-default") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || len(rep.Operations) != 1 || !hasBlockerAt(rep.Operations[0], "example/DefaultApi") {
			t.Fatalf("expected a blocker from example/DefaultApi, got %v\n%s", err, renderTry(rep))
		}
	})
	for _, callback := range []struct{ name, declaration, handler string }{
		{"InitBinder", "@InitBinder void hook(WebDataBinder b)", `return "ok";`},
		{"ModelAttribute", "@ModelAttribute void hook()", `return "ok";`},
		{"ExceptionHandler", "@ExceptionHandler(IllegalArgumentException.class) void hook(IllegalArgumentException e)", `throw new IllegalArgumentException();`},
	} {
		t.Run(callback.name, func(t *testing.T) {
			t.Parallel()
			witness := strings.Replace(bootDumpMain, "      System.out.println(\"MAP done\");", `
      String port = ctx.getEnvironment().getProperty("local.server.port");
      var request = java.net.http.HttpRequest.newBuilder(java.net.URI.create("http://127.0.0.1:" + port + "/callback?q=1")).build();
      java.net.http.HttpClient.newHttpClient().send(request, java.net.http.HttpResponse.BodyHandlers.discarding());
`, 1)
			jar := fixture.jar(t, "example.App", map[string]string{
				"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {` + witness + `}`,
				"example/Api.java": `package example;
import org.springframework.web.bind.WebDataBinder;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  ` + callback.declaration + ` {
    System.out.println("INVOKED=" + "` + callback.name + `");
    if (Boolean.getBoolean("jago.fixture.load")) System.loadLibrary("jago_assessment_fixture");
  }
  @GetMapping("/callback") public String get(@RequestParam("q") String q) { ` + callback.handler + ` }
}`,
			}, nil, nil)
			jvm, jerr := fixture.boot(t, jar, "example.App", nil)
			if jerr != nil || !strings.Contains(jvm, "INVOKED="+callback.name) {
				t.Fatalf("JVM: %v\n%s", jerr, jvm)
			}
			rep, err := assess(tryOptions{Path: jar})
			if err != nil || len(rep.Operations) != 1 || !hasBlockerAt(rep.Operations[0], "example/Api") {
				t.Fatalf("expected callback blocker, got %v\n%s", err, renderTry(rep))
			}
		})
	}
	t.Run("InvisibleMethodMetaAnnotation", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/GhostMapping.java": `package example;
import java.lang.annotation.*;
import org.springframework.web.bind.annotation.*;
@Retention(RetentionPolicy.CLASS)
@Target({ElementType.METHOD, ElementType.TYPE})
@RequestMapping(path = "/ghost", method = RequestMethod.GET)
public @interface GhostMapping {}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController
public class Api {
  @GhostMapping
  public String ghost() { return "boo"; }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || strings.Contains(jvm, "/ghost") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || len(rep.Operations) != 0 {
			t.Fatalf("phantom route or incomplete analysis: %v\n%s", err, renderTry(rep))
		}
	})
	t.Run("InvisibleIntermediateControllerMeta", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/HiddenCtrl.java": `package example;
import java.lang.annotation.*;
import org.springframework.web.bind.annotation.RestController;
@Retention(RetentionPolicy.CLASS)
@Target(ElementType.TYPE)
@RestController
public @interface HiddenCtrl {}`,
			"example/VisibleWrapper.java": `package example;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME)
@Target(ElementType.TYPE)
@HiddenCtrl
public @interface VisibleWrapper {}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@VisibleWrapper
public class Api {
  @GetMapping("/ghost-ctrl")
  public String get() { return "boo"; }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || strings.Contains(jvm, "/ghost-ctrl") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || len(rep.Operations) != 0 {
			t.Fatalf("phantom route or incomplete analysis: %v\n%s", err, renderTry(rep))
		}
	})
	t.Run("PlatformTypeInControllerSignature", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {` + bootDumpMain + `}`,
			"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @GetMapping("/jdk") public javax.sql.DataSource get() { return null; }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/jdk]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if err != nil || len(rep.Operations) != 1 {
			t.Fatalf("platform signature: %v\n%s", err, renderTry(rep))
		}
	})
	t.Run("EnumControllerDetail", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/EnumApi.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController
public enum EnumApi {
  INSTANCE;
  @GetMapping("/enum") public String get() { return "ok"; }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr == nil || !strings.Contains(jvm, "Error creating bean with name") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		checkUnconfirmed(t, rep, err, "enum")
	})
	t.Run("ConditionalOuterConfigNestedController", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", map[string]string{
			"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {` + bootDumpMain + `}`,
			"example/Outer.java": `package example;
import org.springframework.context.annotation.*;
import org.springframework.web.bind.annotation.*;
@Configuration
@Profile("never")
public class Outer {
  @RestController
  public static class Inner {
    @GetMapping("/nested-cond")
    public String get() { return "hi"; }
  }
}`,
		}, nil, nil)
		jvm, jerr := fixture.boot(t, jar, "example.App", nil)
		if jerr != nil || !strings.Contains(jvm, "GET [/nested-cond]") {
			t.Fatalf("JVM: %v\n%s", jerr, jvm)
		}
		rep, err := assess(tryOptions{Path: jar})
		if rep.Totals.WouldConvert != 0 || rep.Totals.Unconfirmed != 1 {
			t.Fatalf("nested conditional registration claimed conversion: %v\n%s", err, renderTry(rep))
		}
	})
}

func hasBlockerAt(op operationView, class string) bool {
	for _, group := range [][]blockerView{op.Blockers, op.ControllerCallbackBlockers} {
		for _, blocker := range group {
			if blocker.Class == class && strings.Contains(blocker.Name, "loadLibrary") {
				return true
			}
		}
	}
	return false
}
