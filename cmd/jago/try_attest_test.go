// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

const attestController = `package %s;
import org.springframework.web.bind.annotation.*;
@RestController("%sApi")
public class Api {
  @GetMapping("%s")
  public String get() { return "hello"; }
}
`

func attestJar(t *testing.T, route string) string {
	return springJar(t, map[string]string{
		"example/Api.java": fmt.Sprintf(attestController, "example", "example", route),
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication
public class App {}`,
	}, "example.App")
}

func TestTryRequiresEachAttestation(t *testing.T) {
	t.Parallel()
	jar := attestJar(t, "/local")
	source := jarSource{direct: jar}
	app, origin, err := source.load()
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
	an := closure.New(app, cat, model)
	application, _ := identifyApplication(app)
	scan, _ := an.Ix.AssessScan(application.start)
	discovery, _ := an.Ix.AssessDiscovery(scan, an.Sweep().Missing)
	channels, _, _ := an.Ix.AssessChannels(application.start, scan, cat)
	items := an.Ix.AssessmentOperations(scan)
	if len(items) != 1 {
		t.Fatalf("operations: %v", items)
	}
	op := items[0].Operation
	checked := assessmentEvidence{
		source: origin, application: application, sweep: an.Sweep().BodyAttestation(),
		discovery: discovery, scan: scan, channels: channels,
	}
	operation := operationEvidence{op: op, closure: an.Analyze(op).Attestation(), registration: items[0].Registration}
	report, err := assess(tryOptions{Path: jar})
	if err != nil || len(report.Operations) != 1 || report.Operations[0].Verdict != verdictConvertible {
		t.Fatalf("positive control: err=%v report=%+v", err, report)
	}
	for _, stage := range []string{stageBuild, stageApp, stageSweep, stageRead, stageOwnership, stageClosure} {
		t.Run(stage, func(t *testing.T) {
			e, o := checked, operation
			switch stage {
			case stageBuild:
				e.source = sourceAttestation{}
			case stageApp:
				e.application = applicationAttestation{}
			case stageSweep:
				e.sweep = sweep.BodyAttestation{}
			case stageRead:
				e.discovery = spring.DiscoveryAttestation{}
			case stageOwnership:
				e.scan = spring.ScanAttestation{}
			case stageClosure:
				o.closure = closure.Attestation{}
			}
			rep := newReport(jar, kindExecutable)
			rep.Operations = []operationView{{Name: op.Name, Kind: op.Kind, Class: op.Class, Method: op.Method}}
			err := finishReport(rep, e, []operationEvidence{o}, nil)
			checkUnconfirmed(t, rep, err, stage)
			if rep.Totals.Unconfirmed != 1 || rep.Totals.WouldConvert != 0 || rep.Totals.WouldNotConvert != 0 {
				t.Fatalf("totals: %+v", rep.Totals)
			}
		})
	}
}

func TestTryRequiresReachableCallTarget(t *testing.T) {
	t.Parallel()
	jar := springJar(t, map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.*;
@SpringBootApplication
public class App {
    @RestController
    public static class Api {
        @GetMapping("/local") public String get() { return Helper.value(); }
    }
}
class Helper { static String value() { return "ok"; } }
`,
	}, "example.App")
	const entry = "BOOT-INF/classes/example/Helper.class"
	// Leave the controller's bytecode readable but change the method
	// declaration it invokes to a different name of the same length.
	helper := readZipEntry(t, jar, entry)
	changed := bytes.Replace(helper, []byte{1, 0, 5, 'v', 'a', 'l', 'u', 'e'}, []byte{1, 0, 5, 'o', 't', 'h', 'e', 'r'}, 1)
	if bytes.Equal(helper, changed) {
		t.Fatal("fixture did not have Helper.value")
	}
	if err := replaceZipEntry(jar, entry, changed); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	checkUnconfirmed(t, rep, err, "no concrete declaration")
}

func TestTryChecksTheMostSpecificDefaultHandler(t *testing.T) {
	t.Parallel()
	jar := springJar(t, map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.*;
@SpringBootApplication public class App {}
interface Base { @GetMapping("/default") String get(); }
interface Actual extends Base {
    default String get() {
        System.loadLibrary("unavailable");
        return "ok";
    }
}
@RestController class Api implements Base, Actual {}
`,
	}, "example.App")
	rep, err := assess(tryOptions{Path: jar})
	if err != nil || len(rep.Operations) != 1 {
		t.Fatalf("err=%v report=%+v", err, rep)
	}
	op := rep.Operations[0]
	if op.Verdict != verdictBlocked || op.First == nil || op.First.Class != "example/Actual" ||
		!strings.Contains(op.First.Name, "loadLibrary") {
		t.Fatalf("default handler was not inspected: %+v", op)
	}
}

func TestTryRequiresUnambiguousExecutableStart(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, manifest string }{
		{"missing", "Manifest-Version: 1.0\n"},
		{"duplicate", "Manifest-Version: 1.0\nStart-Class: example.App\nstart-class: other.App\n"},
		{"named section", "Manifest-Version: 1.0\n\nName: extra\nStart-Class: example.App\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jar := attestJar(t, "/local")
			if err := replaceZipEntry(jar, "META-INF/MANIFEST.MF", []byte(tc.manifest)); err != nil {
				t.Fatal(err)
			}
			rep, err := assess(tryOptions{Path: jar})
			checkUnconfirmed(t, rep, err, "Start-Class")
		})
	}
}

func TestTryRequiresMethodBody(t *testing.T) {
	t.Parallel()
	jar := attestJar(t, "/local")
	const entry = "BOOT-INF/classes/example/Api.class"
	original := readZipEntry(t, jar, entry)
	changed := bytes.Replace(original, []byte{1, 0, 4, 'C', 'o', 'd', 'e'}, []byte{1, 0, 4, 'X', 'o', 'd', 'e'}, 1)
	if bytes.Equal(original, changed) {
		t.Fatal("fixture did not have Code")
	}
	if err := replaceZipEntry(jar, entry, changed); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	checkUnconfirmed(t, rep, err, "Code")
}

func TestTryRequiresDiscoveryAnnotations(t *testing.T) {
	t.Parallel()
	jar := attestJar(t, "/local")
	// Keep the valid App class and controller, with the same annotation
	// descriptors, but omit the Spring Web annotation definitions.
	r := filepath.Join(t.TempDir(), "app.jar")
	app := readZipEntry(t, jar, "BOOT-INF/classes/example/App.class")
	api := readZipEntry(t, jar, "BOOT-INF/classes/example/Api.class")
	libs := annotationLibs(t)
	files := map[string]string{
		"META-INF/MANIFEST.MF":               "Manifest-Version: 1.0\nStart-Class: example.App\n",
		"BOOT-INF/classes/example/App.class": string(app),
		"BOOT-INF/classes/example/Api.class": string(api),
	}
	for name, path := range libs {
		if strings.HasPrefix(filepath.Base(name), "spring-web-") {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(b)
	}
	if err := writeStoredZip(r, files); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: r})
	checkUnconfirmed(t, rep, err, "GetMapping")
}

func TestTryScanOwnershipAgainstJVM(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, anns, extra, local, remote string
	}{
		{"composed", "@EnableAutoConfiguration @Discover", "@Retention(RetentionPolicy.RUNTIME) @Target(ElementType.TYPE) @ComponentScan(\"remote\") @interface Discover {}", "", "/remote"},
		{"no scan", "@EnableAutoConfiguration", "", "", ""},
		{"exclude", `@EnableAutoConfiguration @ComponentScan(excludeFilters=@ComponentScan.Filter(type=FilterType.ASSIGNABLE_TYPE,classes=Api.class))`, "", "", ""},
		{"import", "@SpringBootApplication @Import(Separate.class)", `@Configuration @ComponentScan("remote") class Separate {}`, "/local", "/remote"},
		{"custom scan name generator", `@SpringBootApplication(nameGenerator=CustomNames.class)`, "class CustomNames extends org.springframework.context.annotation.AnnotationBeanNameGenerator {}", "/local", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jar := springJar(t, map[string]string{
				"example/Api.java": fmt.Sprintf(attestController, "example", "example", "/local"),
				"remote/Api.java":  fmt.Sprintf(attestController, "remote", "remote", "/remote"),
				"example/App.java": `package example;
import java.lang.annotation.*;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.*;
import org.springframework.context.annotation.*;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
` + tc.anns + `
public class App {
  public static void main(String[] args) {
    try (var ctx = SpringApplication.run(App.class,
        "--server.port=0", "--server.shutdown=immediate", "--spring.autoconfigure.exclude=" +
        "org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration," +
        "org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration," +
        "org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration," +
        "org.springframework.boot.hibernate.autoconfigure.HibernateJpaAutoConfiguration")) {
      var mappings = ctx.getBean("requestMappingHandlerMapping", RequestMappingHandlerMapping.class);
      mappings.getHandlerMethods().keySet().forEach(k -> System.out.println("MAP " + k));
      System.out.println("MAP done");
    }
  }
}
` + tc.extra,
			}, "example.App")
			jvm := bootSpring(t, jar)
			for _, route := range []string{"/local", "/remote"} {
				want := route == tc.local || route == tc.remote
				if strings.Contains(jvm, "GET ["+route+"]") != want {
					t.Fatalf("expected registration of %s = %v\n%s", route, want, jvm)
				}
			}
			rep, err := assess(tryOptions{Path: jar})
			if tc.name == "import" {
				checkUnconfirmed(t, rep, err, "main must launch only Start-Class")
			} else {
				checkUnconfirmed(t, rep, err, "ownership")
			}
		})
	}
}

func TestTryBuildRequiresReadableInventories(t *testing.T) {
	t.Parallel()
	jar := attestJar(t, "/local")
	if os.Getuid() == 0 {
		t.Skip("mode 000 does not block root")
	}
	for _, tc := range []struct {
		name, command string
		before, ran   bool
	}{
		{"before stale jar", "chmod 600 target/stale.jar", true, false},
		{"after ambiguous output", "cp \"$1\" target/new.jar; cp \"$1\" target/hidden.jar; chmod 000 target/hidden.jar", false, true},
		{"after corrupt archive", "cp \"$1\" target/new.jar; printf bad > target/corrupt.jar", false, true},
		{"before unreadable directory", "chmod 700 target/private", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "target")
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.before {
				if tc.name == "before unreadable directory" {
					private := filepath.Join(target, "private")
					if err := os.Mkdir(private, 0); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(private, 0o700) })
				} else {
					data, err := os.ReadFile(jar)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(target, "stale.jar"), data, 0); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>"), 0o644); err != nil {
				t.Fatal(err)
			}
			script := fmt.Sprintf("#!/bin/sh\nset -e\nset -- '%s'\n%s\n", jar, tc.command)
			if err := os.WriteFile(filepath.Join(dir, "mvnw"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			rep, err := assess(tryOptions{Path: dir, Build: true})
			checkUnconfirmed(t, rep, err, "inventory")
			if rep.Build.Ran != tc.ran || rep.Build.Jar != "" {
				t.Fatalf("build = %+v", rep.Build)
			}
		})
	}
}

func TestTryUnknownRegistrationHasItsOwnVerdict(t *testing.T) {
	t.Parallel()
	jar := attestJar(t, "/${route:local}")
	rep, err := assess(tryOptions{Path: jar})
	if err != nil || len(rep.Operations) != 1 {
		t.Fatalf("err=%v report=%+v", err, rep)
	}
	op := rep.Operations[0]
	if op.Closes || op.WouldConvert || op.Verdict != "unconfirmed" || rep.Totals.WouldNotConvert != 0 || rep.Totals.Unconfirmed != 1 {
		t.Fatalf("op=%+v totals=%+v", op, rep.Totals)
	}
}

func TestInstallGuideRequiresRevisionBeforeExecution(t *testing.T) {
	t.Parallel()
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "install.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, copySection, ok := strings.Cut(string(doc), "## A copied binary")
	if !ok {
		t.Fatal("missing copied binary section")
	}
	_, block, ok := strings.Cut(copySection, "```sh\n")
	if !ok {
		t.Fatal("missing verification command")
	}
	script, _, _ := strings.Cut(block, "```")
	dir := t.TempDir()
	bin := filepath.Join(dir, "jago")
	const rev = "0123456789abcdef0123456789abcdef01234567"
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ntouch ran\necho jago 0.2.0 "+rev+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := child.Command("sh", "-c", "shasum -a 256 jago > jago.sha256")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, tc := range []struct {
		name, revision    string
		wantPass, wantRun bool
	}{
		{"missing", "", false, false},
		{"empty", "\n", false, false},
		{"abbreviated", "01234567\n", false, false},
		{"wrong", strings.Repeat("f", 40) + "\n", false, true},
		{"right", rev + "\n", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.revision != "" {
				if err := os.WriteFile(filepath.Join(dir, "jago.rev"), []byte(tc.revision), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := child.Command("sh", "-c", script)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			_, ran := os.Stat(filepath.Join(dir, "ran"))
			_ = os.Remove(filepath.Join(dir, "ran"))
			if (err == nil) != tc.wantPass || (ran == nil) != tc.wantRun {
				t.Fatalf("exit=%v ran=%v output=%s", err, ran == nil, out)
			}
		})
	}
}

func checkUnconfirmed(t *testing.T, rep *tryReport, err error, subject string) {
	t.Helper()
	if err == nil || rep == nil || rep.Status != "incomplete" || !strings.Contains(rep.Diagnostic, subject) {
		t.Fatalf("error=%v status=%s diagnostic=%s", err, statusOf(rep), diagOf(rep))
	}
	for _, op := range rep.Operations {
		if op.Closes || op.WouldConvert || op.Verdict != "unconfirmed" {
			t.Fatalf("operation=%+v", op)
		}
	}
}
