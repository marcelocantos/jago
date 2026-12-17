//go:build jpa_journey

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package petclinic_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, env []string, code int, command string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), command, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("%s %v want exit %d, got %v\n%s", command, args, code, err, out)
	}
	return string(out)
}

func copyInput(t *testing.T, src, dest string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, data, 0600); err != nil {
		t.Fatal(err)
	}
}

type fault struct{ name, from, to, scenario, channel string }

// Compile a test-only runtime overlay. Neither the generator nor any
// emitted file is edited or told which defect the oracle is checking.
func variant(t *testing.T, out, dir string, f fault) string {
	data, err := os.ReadFile("../../rt/jpa/read.go")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte(f.from)) != 1 {
		t.Fatalf("lost %s fault location", f.name)
	}
	source := strings.ReplaceAll(string(data), "github.com/marcelocantos/jago/rt/", "generated/rt/")
	alt := filepath.Join(dir, f.name+".go")
	if err := os.WriteFile(alt, []byte(strings.Replace(source, f.from, f.to, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, f.name+".json")
	config, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(out, "rt/jpa/read.go"): alt}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlay, config, 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, f.name+".bin")
	run(t, out, nil, 0, "go", "build", "-overlay", overlay, "-o", bin, ".")
	return bin
}

func TestStandaloneJPA(t *testing.T) {
	root := strings.TrimSpace(run(t, "", nil, 0, "scratch-root"))
	dir, err := os.MkdirTemp(root, "jago-read-")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("scratch: %s", dir)
	t.Cleanup(func() {
		if !t.Failed() {
			if err := os.RemoveAll(dir); err != nil {
				t.Error(err)
			}
		}
	})
	inputs := os.Getenv("JAGO_INPUTS")
	if inputs == "" {
		inputs = filepath.Join(root, "jago-census")
	}
	original := filepath.Join(inputs, "spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
	cli, oracle := filepath.Join(dir, "jago"), filepath.Join(dir, "oracle")
	run(t, "../..", nil, 0, "go", "build", "-o", cli, "./cmd/jago")
	run(t, "../..", nil, 0, "go", "build", "-o", oracle, "./oracle/cmd/jago-oracle")
	apps := []string{"petclinic", "catalog"}
	legacy := os.Getenv("JAGO_LEGACY_JAR")
	if legacy != "" {
		apps = append(apps, "legacy")
	}
	for _, name := range apps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			work := filepath.Join(dir, name)
			if err := os.Mkdir(work, 0700); err != nil {
				t.Fatal(err)
			}
			jar, paths := original, "/vets"
			blocked, why := "/vets.html", "view, not a response body"
			faults := []fault{
				{"order", "a[link.Sort].(string), b[link.Sort].(string)", "b[link.Sort].(string), a[link.Sort].(string)", "sample", "http"},
				{"missing", "EagerBatches(keys,", "EagerBatches(keys[:0],", "singleton", "sql"},
				{"uncached", "r.cached.Store(&values)", "r.cached.Store(nil)", "sample", "sql"},
			}
			if name != "petclinic" {
				build := filepath.Join(work, "fixture")
				if err := os.Mkdir(build, 0700); err != nil {
					t.Fatal(err)
				}
				libs := original
				if name == "legacy" {
					libs = legacy
				}
				run(t, "", nil, 0, "catalog/build.sh", build, libs)
				jar = filepath.Join(build, "app.jar")
				paths = "/albums,/album,/filter,/credits,/detached"
				blocked, why = "/unsupported", "unsupported selected query SimpleJpaQuery"
				faults = []fault{
					{"predicate", "ps.SetString(1, *arg)", "ps.SetString(1, *arg+\"!\")", "library", "sql"},
					{"detached", "panic(lazyInitializationException{link.Role, ids[0]})", "return", "library", "http"},
					{"charset", `"application/json"`, `"application/json;charset=ISO-8859-1"`, "library", "http"},
					{"transaction", "def.SetReadOnly(true)", "def.SetReadOnly(false)", "library", "tx"},
				}
				if name == "legacy" {
					faults = []fault{{"generation", "if r.Hibernate6 {", "if !r.Hibernate6 {", "library", "http"}}
				}
			}
			run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", work, jar)
			facts := filepath.Join(work, "mapping.json")
			out := filepath.Join(work, "candidate")
			if name == "petclinic" {
				run(t, "", nil, 0, cli, "jpa-read", "-witness", facts, "-paths", paths, "-out", out, jar)
			}
			refusal := run(t, "", nil, 1, cli, "jpa-read", "-witness", facts, "-paths", blocked, "-out", out, jar)
			if !strings.Contains(refusal, why) {
				t.Fatal(refusal)
			}
			if name != "petclinic" {
				mismatch := run(t, "", nil, 1, cli, "jpa-read", "-witness", facts, "-paths", paths, "-out", out, original)
				if !strings.Contains(mismatch, "different jar") {
					t.Fatal(mismatch)
				}
			}
			brief := run(t, "", nil, 0, cli, "closure", "-brief", "-jpa-witness", facts, jar)
			t.Log(brief)
			for _, path := range strings.Split(paths+", "+blocked, ",") {
				path = strings.TrimSpace(path)
				found := false
				for line := range strings.Lines(brief) {
					if !strings.HasPrefix(line, "GET "+path+" ") {
						continue
					}
					found = true
					if path == blocked {
						if !strings.Contains(line, why) {
							t.Fatal(line)
						}
					} else if name != "petclinic" {
						if !strings.HasSuffix(strings.TrimSpace(line), " closes") {
							t.Fatal(line)
						}
					} else if !strings.Contains(line, "XmlRootElement") {
						t.Fatal(line)
					}
				}
				if !found {
					t.Fatalf("no closure for %s", path)
				}
			}
			good := filepath.Join(work, "read.bin")
			if name == "petclinic" {
				run(t, out, nil, 0, "go", "build", "-o", good, ".")
			} else {
				good = buildReads(t, work, cli, jar, facts, len(strings.Split(paths, ",")))
			}
			bins := map[string]string{}
			for _, f := range faults {
				bins[f.name] = variant(t, out, work, f)
			}
			suite := filepath.Join(work, "suite.yaml")
			if name != "petclinic" {
				copyInput(t, "catalog/schema.sql", filepath.Join(work, "schema.sql"))
				copyInput(t, "catalog/suite.yaml", suite)
			} else {
				copyInput(t, "suite.yaml", suite)
				for _, file := range []string{"schema.sql", "data.sql"} {
					copyInput(t, filepath.Join(work, "BOOT-INF/classes/db/postgres", file), filepath.Join(work, file))
				}
			}
			ref, noise := filepath.Join(work, "ref"), filepath.Join(work, "noise.json")
			env := []string{"APP_JAR=" + jar}
			t.Log(run(t, "", env, 0, oracle, "record", "--suite", suite, "--stand", "stand-jvm.yaml", "--out", ref))
			run(t, "", env, 0, oracle, "noise", "--suite", suite, "--stand", "stand-jvm.yaml", "--ref", ref, "--out", noise)
			replay := func(bin string, exit int) string {
				file := bin + ".report.json"
				log := run(t, "", []string{"APP_GO=" + bin}, exit, oracle, "replay", "--suite", suite, "--stand", "stand-go.yaml", "--ref", ref, "--noise", noise, "--report", file)
				for line := range strings.Lines(log) {
					if strings.HasPrefix(line, "result:") {
						t.Log(strings.TrimSpace(line))
					}
				}
				return file
			}
			replay(good, 0)
			t.Logf("verified executable %s", strings.TrimSpace(run(t, "", nil, 0, good, "--jago.identity")))
			for _, f := range faults {
				report := replay(bins[f.name], 1)
				t.Logf("%s: %s", f.name, run(t, "", nil, 0, oracle, "expect", "--report", report, "--case", f.scenario, "--channel", f.channel))
			}
		})
	}
}

func buildReads(t *testing.T, work, cli, jar, facts string, want int) string {
	t.Helper()
	manifest := filepath.Join(work, "jago.yaml")
	plan := filepath.Join(work, "plan.json")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(manifest, `name: read
jar: fixture/app.jar
external_code: [none]
reference_configs: [{name: postgres}]
jpa_witness: mapping.json
output: candidate
go_module: generated
`)
	bad, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write(manifest, strings.Replace(string(bad), "name: postgres", "name: wrong", 1))
	if refusal := run(t, work, nil, 1, cli, "build", manifest); !strings.Contains(refusal, "profile") {
		t.Fatal(refusal)
	}
	write(manifest, string(bad))
	run(t, work, nil, 3, cli, "build", "-plan", plan, manifest)
	if _, err := os.Stat(filepath.Join(work, "candidate")); !os.IsNotExist(err) {
		t.Fatal("open question wrote output")
	}
	var p struct {
		Questions []struct{ ID, Fingerprint string }
		Identity  string `json:"build_identity"`
	}
	data, err := os.ReadFile(plan)
	if err != nil || json.Unmarshal(data, &p) != nil || len(p.Questions) != 1 || p.Questions[0].ID != "op:GET /unsupported" {
		t.Fatalf("unexpected questions %s", data)
	}
	dec := filepath.Join(work, "decisions.yaml")
	write(dec, `schema: 1
decisions:
  - id: op:GET /unsupported
    kind: keep-on-java
    by: test
    reason: Unsupported declared query
    fingerprint: `+p.Questions[0].Fingerprint+"\n")
	t.Log(run(t, work, nil, 0, cli, "build", "-plan", plan, manifest))
	bin := filepath.Join(work, "candidate", "bin", "read")
	data, err = os.ReadFile(plan)
	if err != nil || json.Unmarshal(data, &p) != nil || p.Identity == "" || strings.TrimSpace(run(t, work, nil, 0, bin, "--jago.identity")) != p.Identity {
		t.Fatal("binary and plan identity differ")
	}
	check := func(expected int, args ...string) {
		raw := run(t, work, nil, 0, cli, append(append([]string{"try", "-json"}, args...), jar)...)
		var report struct {
			Version int
			Totals  struct {
				Count int `json:"would_convert"`
			}
			Operations []struct {
				Name     string
				Converts bool `json:"would_convert"`
			}
		}
		if json.Unmarshal([]byte(raw), &report) != nil || report.Version != 1 || report.Totals.Count != expected || len(report.Operations) != want+1 {
			t.Fatal(raw)
		}
		for _, op := range report.Operations {
			if op.Converts != (expected > 0 && op.Name != "GET /unsupported") {
				t.Fatal(op)
			}
		}
	}
	check(0)
	check(want, "-jpa-witness", facts)
	return bin
}
