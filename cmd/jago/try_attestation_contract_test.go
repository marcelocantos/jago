// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

func TestAssessmentAttestationsAreBound(t *testing.T) {
	t.Parallel()
	if reflect.TypeOf(assessmentEvidence{}.source) == reflect.TypeOf(jarSource{}) {
		t.Error("the report accepts an unchecked path as source evidence")
	}
	if reflect.TypeOf(operationEvidence{}.registration).Kind() == reflect.Bool {
		t.Error("the report accepts a bool as registration evidence")
	}
}

func TestFinishReportRecounts(t *testing.T) {
	t.Parallel()
	rep := newReport("input.jar", kindExecutable)
	rep.Operations = []operationView{{Name: "GET /route"}}
	rep.Totals.WouldConvert = 9
	rep.Totals.WouldNotConvert = 9
	for range 2 {
		_ = finishReport(rep, assessmentEvidence{}, nil, nil)
		if rep.Totals.WouldConvert != 0 || rep.Totals.WouldNotConvert != 0 || rep.Totals.Unconfirmed != 1 {
			t.Fatalf("stale totals: %+v", rep.Totals)
		}
	}
}

func TestBuildEarlyFailuresHaveGaps(t *testing.T) {
	jar := attestJar(t, "/ok")
	for _, tc := range []struct {
		name, script string
		mode         os.FileMode
	}{
		{"preflight", "", 0},
		{"cannot start", "#!/bin/sh\nexit 0\n", 0o644},
		{"exits", "#!/bin/sh\necho build-failed >&2\nexit 1\n", 0o755},
		{"no output", "#!/bin/sh\nexit 0\n", 0o755},
		{"multiple outputs", "#!/bin/sh\nmkdir target\ncp \"" + jar + "\" target/one.jar\ncp \"" + jar + "\" target/two.jar\n", 0o755},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.mode != 0 {
				if err := os.WriteFile(filepath.Join(dir, "mvnw"), []byte(tc.script), tc.mode); err != nil {
					t.Fatal(err)
				}
			} else {
				old := execCommand
				execCommand = func(string, ...string) *child.Cmd { return child.Command("/usr/bin/false") }
				t.Cleanup(func() { execCommand = old })
			}
			rep, err := assess(tryOptions{Path: dir, Build: true})
			if err == nil || rep.Status != "incomplete" || len(rep.Gaps) == 0 || rep.Gaps[0].Stage != stageBuild {
				t.Fatalf("build failure without evidence: %v, %+v", err, rep)
			}
		})
	}
}

func TestInstallGuideShellAndVersion(t *testing.T) {
	t.Parallel()
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "install.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(doc), "jago 0.2.0") {
		t.Error("guide pins a superseded version")
	}
	for i, section := range strings.Split(string(doc), "```sh\n")[1:] {
		cmd := child.Command("/bin/sh", "-n")
		code, _, _ := strings.Cut(section, "```")
		cmd.Stdin = strings.NewReader(code)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("shell block %d: %v\n%s", i+1, err, out)
		}
	}
}

func TestPropertiesLauncherIsUnconfirmed(t *testing.T) {
	t.Parallel()
	jar := attestJar(t, "/route")
	if err := replaceZipEntry(jar, "META-INF/MANIFEST.MF", []byte(
		"Manifest-Version: 1.0\nStart-Class: example.App\nMain-Class: org.springframework.boot.loader.launch.PropertiesLauncher\n",
	)); err != nil {
		t.Fatal(err)
	}
	rep, err := assess(tryOptions{Path: jar})
	checkUnconfirmed(t, rep, err, "PropertiesLauncher")
}

func TestImportedConfigurationCannotAttestConversion(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {}`,
		"example/Api.java": fmt.Sprintf(attestController, "example", "example", "/local"),
	}, map[string][]byte{"BOOT-INF/classes/application.properties": []byte("spring.config.import=optional:configtree:/srv/jago-fixture/\n")}, nil)
	rep, err := assess(tryOptions{Path: jar})
	if err != nil || len(rep.ExternalConfiguration) != 1 || len(rep.Operations) != 1 || rep.Operations[0].Verdict != verdictUnconfirmed {
		t.Fatalf("expected unconfirmed external configuration: %v\n%s", err, renderTry(rep))
	}
	if !strings.Contains(renderTry(rep), "application.properties: spring.config.import") {
		t.Fatalf("the text verdict omitted the external-configuration reason:\n%s", renderTry(rep))
	}

}

func TestTryReadsStaticallyLoadedClass(t *testing.T) {
	t.Parallel()
	fixture := newSpringFixture(t)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": `package example;
import org.springframework.boot.autoconfigure.SpringBootApplication;
@SpringBootApplication public class App {
  public static void main(String[] args) throws Exception { new Api().get(); }
}`,
		"example/Api.java": `package example;
import org.springframework.web.bind.annotation.*;
@RestController public class Api {
  @GetMapping("/load") public String get() throws Exception {
    Class.forName("example.Loaded");
    return "ok";
  }
}
class Loaded {
  static {
    System.out.println("INITIALIZED");
    if (Boolean.getBoolean("jago.fixture.load")) System.loadLibrary("jago_assessment_fixture");
  }
}`,
	}, nil, nil)
	jvm, jerr := fixture.boot(t, jar, "example.App", nil)
	if jerr != nil || !strings.Contains(jvm, "INITIALIZED") {
		t.Fatalf("JVM: %v\n%s", jerr, jvm)
	}
	rep, err := assess(tryOptions{Path: jar})
	if err != nil || len(rep.Operations) != 1 || rep.Operations[0].Verdict != verdictBlocked ||
		!hasBlockerAt(rep.Operations[0], "example/Loaded") {
		t.Fatalf("loaded class initializer was not assessed: %v\n%s", err, renderTry(rep))
	}
}
