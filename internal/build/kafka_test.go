// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/kafka/kafkatest"
)

// TestGeneratedKafkaListenerMatchesJVM is 🎯T45's end-to-end proof: jago
// build converts rt/kafka's fixture (its String listener; the Jackson one
// stays on Java by decision), and the generated binary, on its own
// fresh broker with the same input, delivers and commits exactly as the
// JVM does. It needs a JDK 21 and Docker; JAGO_KAFKA_E2E=1 opts in
// (`cv -d kafka-test` sets it), because it builds the fixture, boots the
// witness and compiles the output (about two minutes).
func TestGeneratedKafkaListenerMatchesJVM(t *testing.T) {
	if os.Getenv("JAGO_KAFKA_E2E") == "" {
		t.Skip("set JAGO_KAFKA_E2E=1 (cv -d kafka-test)")
	}
	home, err := java21()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(scratchDir(), "jago-kafka-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	src, _ := filepath.Abs(filepath.Join("..", "..", "rt", "kafka", "testdata", "listener"))
	gradle := exec.Command("gradle", "-q", "--offline", "--no-daemon", "-p", src, "bootJar", "printClasspath",
		"-PfixtureBuildDir="+filepath.Join(dir, "build"), "--project-cache-dir", filepath.Join(dir, "gradle-project"))
	gradle.Env = append(os.Environ(), "JAVA_HOME="+home)
	if out, err := gradle.CombinedOutput(); err != nil {
		t.Fatalf("gradle: %v\n%s", err, out)
	}
	jar := filepath.Join(dir, "build", "libs", "listener.jar")
	os.Setenv("JAGO_JAVA_HOME", home)
	facts, err := witness.Boot(context.Background(), &witness.Args{Jar: jar, WorkDir: filepath.Join(dir, "witness"),
		AppArgs: []string{testServerAddress, "--server.port=0"}, Config: "default", Timeout: 3 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	factsDir := filepath.Join(dir, "facts")
	os.MkdirAll(factsDir, 0o755)
	data, _ := json.MarshalIndent(facts, "", " ")
	if err := os.WriteFile(filepath.Join(factsDir, "default.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "jago")
	os.MkdirAll(work, 0o755)
	manifest := func(decisions string) *Manifest {
		yaml := fmt.Sprintf(`name: listener
jar: %s
source_roots: [%s]
classpath_file: %s
release: "21"
external_code: [none]
reference_configs:
  - name: default
    args: [--server.address=127.0.0.1, --server.port=0]
decisions: decisions.yaml
output: out
go_module: example.com/listener
facts: %s
`, jar, filepath.Join(src, "src", "main", "java"), filepath.Join(dir, "build", "classpath.txt"), factsDir)
		os.WriteFile(filepath.Join(work, "jago.yaml"), []byte(yaml), 0o644)
		os.WriteFile(filepath.Join(work, "decisions.yaml"), []byte(decisions), 0o644)
		m, err := LoadManifest(filepath.Join(work, "jago.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	// The Jackson listener does not close (ObjectMapper is not modelled):
	// it is a question, kept on Java.
	_, err = Build(manifest("schema: 1\ndecisions: []\n"), &Options{Version: "test", NoCheck: true})
	var qe *QuestionsError
	if !errors.As(err, &qe) {
		t.Fatalf("want the Jackson listener's question, got %v", err)
	}
	var keep, unexpected []string
	for _, q := range qe.Questions {
		if !strings.Contains(q.ID, "OrderListener") {
			unexpected = append(unexpected, q.ID)
			continue
		}
		keep = append(keep, fmt.Sprintf("  - id: %q\n    kind: keep-on-java\n    fingerprint: %s\n    by: kafka_test\n    reason: parses JSON with an ObjectMapper, which no pack models\n", q.ID, q.Fingerprint))
	}
	if len(unexpected) > 0 {
		t.Fatalf("questions beyond the Jackson listener's:\n%s", strings.Join(unexpected, "\n"))
	}
	res, err := Build(manifest("schema: 1\ndecisions:\n"+strings.Join(keep, "")), &Options{Version: "test", Provisional: true})
	if errors.As(err, &qe) {
		for _, q := range qe.Questions {
			obs, _ := json.Marshal(q.Observed)
			t.Errorf("%s: %s", q.ID, obs)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	// The generated binary runs the String listener only, so the JVM is
	// compared on the same listener: its topic, its group.
	sc := kafkatest.Scenario{
		Name:   "generated",
		Topics: map[string]int32{"text": 1},
		Groups: []string{"text-group"},
		// Both finish in under 20 s (measured); a binary that consumes
		// nothing (an unresolved topic) fails at the limit.
		Limit: 60 * time.Second,
		Input: []kafkatest.Record{
			{Topic: "text", Value: "a"},
			{Topic: "text", Value: "fail-1"},
			{Topic: "text", Value: "b"},
			{Topic: "text", Value: "cast-1"},
			{Topic: "text", Value: "wrapped-1"},
			{Topic: "text", Null: true},
			{Topic: "text", Value: "x\xff\xfey\xc3z\xf0\x9f\x98\x80"},
			{Topic: "text", Value: ""},
			{Topic: "text", Value: "c", Key: "k", Headers: map[string]string{"h": "v"}},
		},
	}
	impls := []kafkatest.Impl{kafkatest.JVM(jar), kafkatest.Binary(res.Binary, t.TempDir())}
	out := make([]kafkatest.Outcome, len(impls))
	logs := make([]string, len(impls))
	errs := make([]error, len(impls))
	var wg sync.WaitGroup
	for i, im := range impls {
		wg.Go(func() { out[i], logs[i], errs[i] = kafkatest.Run(context.Background(), sc, im) })
	}
	wg.Wait()
	for i, name := range []string{"JVM", "generated Go"} {
		if errs[i] != nil {
			t.Fatalf("%s: %v\n%s", name, errs[i], logs[i])
		}
	}
	if n := len(out[0].Effects["text"]); n != 17 {
		t.Fatalf("JVM text deliveries: %d, want 17 (ten deliveries of fail-1, one of each other value; none for the tombstone)\n%s", n, out[0])
	}
	if !reflect.DeepEqual(out[0], out[1]) {
		t.Fatalf("outcomes differ\nJVM:\n%sgenerated Go:\n%s\nGo log:\n%s", out[0], out[1], logs[1])
	}
	t.Logf("JVM and generated Go agree:\n%s", out[0])
}
