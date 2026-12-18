// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/witness"
)

var mm struct {
	once           sync.Once
	err            error
	jar, cp, facts string
	src            []string
}

// multiModule builds testdata/multimodule (an application module and a
// library module packaged under BOOT-INF/lib) and records its witness
// facts.
func multiModule(t fatalT) {
	t.Helper()
	seedApp(t)
	mm.once.Do(func() {
		mm.err = func() error {
			home, err := java21()
			if err != nil {
				return err
			}
			src, _ := filepath.Abs(filepath.Join("testdata", "multimodule"))
			out := filepath.Join(seed.dir, "multimodule")
			cmd := exec.Command("gradle", "-q", "--no-daemon", "-p", src, ":app:bootJar", ":app:printClasspath", "-PseedBuildDir="+out,
				"--project-cache-dir", filepath.Join(seed.dir, "gradle-project-mm"), "-g", filepath.Join(seed.dir, "gradle-home"))
			cmd.Env = append(os.Environ(), "JAVA_HOME="+home)
			if data, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("gradle multimodule: %v\n%s", err, data)
			}
			mm.jar = filepath.Join(out, "app", "libs", "app-1.0.jar")
			mm.cp = filepath.Join(out, "app", "classpath.txt")
			mm.src = []string{filepath.Join(src, "app", "src", "main", "java"), filepath.Join(src, "lib", "src", "main", "java")}
			facts, err := witness.Boot(context.Background(), &witness.Args{Jar: mm.jar, WorkDir: filepath.Join(seed.dir, "witness-mm"), AppArgs: []string{testServerAddress, "--server.port=0"}, Config: "default", Timeout: 3 * time.Minute})
			if err != nil {
				return err
			}
			mm.facts = filepath.Join(seed.dir, "facts-mm")
			os.MkdirAll(mm.facts, 0o755)
			data, _ := json.MarshalIndent(facts, "", " ")
			return os.WriteFile(filepath.Join(mm.facts, "default.json"), data, 0o644)
		}()
	})
	if mm.err != nil {
		t.Fatal(mm.err)
	}
}

func mmManifest(t *testing.T, modules string) *Manifest {
	t.Helper()
	dir := t.TempDir()
	yaml := fmt.Sprintf(`name: mm
jar: %s
source_roots: [%s]
classpath_file: %s
release: "17"
external_code: [none]
%sreference_configs:
  - name: default
    args: [--server.address=127.0.0.1, --server.port=0]
decisions: decisions.yaml
output: out
go_module: example.com/mm
facts: %s
`, mm.jar, strings.Join(mm.src, ", "), mm.cp, modules, mm.facts)
	os.WriteFile(filepath.Join(dir, "jago.yaml"), []byte(yaml), 0o644)
	m, err := LoadManifest(filepath.Join(dir, "jago.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The project's own modules count as the application's code in every
// stage when the manifest names them (item 8 of the repair;
// DECISIONS.md G24): the library module's controller is an operation,
// its service is the application's code in the closure and the wiring,
// and both operations convert and compile.
func TestModulesAreTheApplicationsCode(t *testing.T) {
	t.Parallel()
	multiModule(t)
	lanes := func(st *State) map[string]string {
		out := map[string]string{}
		for _, op := range st.Plan.Operations {
			out[op.Name] = op.Lane + ": " + op.Reason
		}
		return out
	}
	// Without modules the library's classes are a third party's: its
	// controller is no operation.
	st, err := MakePlan(mmManifest(t, ""), "test")
	if err != nil {
		t.Fatal(err)
	}
	if l := lanes(st); l["GET /shout"] != "" {
		t.Errorf("without modules the library's controller is an operation: %v", l)
	}
	// A pattern that matches no jar is an error.
	if _, err := MakePlan(mmManifest(t, "modules: [lib-2.*.jar]\n"), "test"); err == nil || !strings.Contains(err.Error(), "matches no dependency jar") {
		t.Errorf("a module pattern matching nothing was accepted: %v", err)
	}
	m := mmManifest(t, "modules: [lib-*.jar]\n")
	st, err = MakePlan(m, "test")
	if err != nil {
		t.Fatal(err)
	}
	if l := lanes(st); !strings.HasPrefix(l["GET /shout"], "go") || !strings.HasPrefix(l["GET /echo"], "go") {
		t.Fatalf("with the module both operations should close: %v", l)
	}
	if fmt.Sprint(st.App.Modules) != "[lib-1.0.jar]" {
		t.Errorf("modules adopted: %v", st.App.Modules)
	}
	res, err := Build(m, &Options{Version: "test"})
	if err != nil {
		if res != nil && res.State != nil {
			data, _ := json.MarshalIndent(res.State.Plan.Questions, "", " ")
			t.Logf("questions: %s", data)
		}
		t.Fatalf("the two-module build failed: %v", err)
	}
	if l := lanes(res.State); !strings.HasPrefix(l["GET /shout"], "go") || !strings.HasPrefix(l["GET /echo"], "go") {
		t.Errorf("after every stage: %v", l)
	}
	if res.Binary == "" {
		t.Error("no binary")
	}
	region, _ := os.ReadFile(filepath.Join(res.Dir, "REGION.md"))
	if !strings.Contains(string(region), "lib-1.0.jar") {
		t.Error("REGION.md does not name the module")
	}
}
