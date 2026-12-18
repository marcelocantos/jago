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
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/cut"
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

	hybridCut(t, jar, res.Binary)
}

// hybridCut is the hybrid deployment's proof (docs/design/kafka.md,
// "Hybrid deployment"): the Java service, started as jago hybrid starts
// it, and the generated binary share one broker and both groups. Every
// text record must be handled once, by Go, and every order by Java,
// with the same commits as the Java service alone. Two faults are
// seeded in the cut's inputs and must be caught: the Java service
// started without the cut (its text container left on), and the cut
// given the wrong listener (the orders listener switched off instead).
func hybridCut(t *testing.T, jar, bin string) {
	listeners, err := cut.Listeners(bin)
	if err != nil {
		t.Fatal(err)
	}
	const text = "jago.fixture.listener.TextListener#onText(java.lang.String)"
	if !reflect.DeepEqual(listeners, []string{text}) {
		t.Fatalf("the binary reports listeners %q, want [%s]", listeners, text)
	}
	launch := func(ls []string) []string {
		args, err := cut.JavaArgs(jar, t.TempDir(), cut.Cuts{KafkaListeners: ls})
		if err != nil {
			t.Fatal(err)
		}
		return args
	}
	// Four text partitions, so that a second member of text-group gets
	// some of them; the input is produced once the groups are stable.
	sc := kafkatest.Scenario{
		Name:       "hybrid",
		Topics:     map[string]int32{"text": 4, "orders": 1},
		Groups:     []string{"text-group", "orders-group"},
		WhenStable: true,
		Limit:      90 * time.Second,
		Input: []kafkatest.Record{
			{Topic: "text", Partition: 0, Value: "a"},
			{Topic: "text", Partition: 0, Value: "fail-1"},
			{Topic: "text", Partition: 1, Value: "b"},
			{Topic: "text", Partition: 1, Value: "cast-1"},
			{Topic: "text", Partition: 2, Value: "wrapped-1"},
			{Topic: "text", Partition: 2, Null: true},
			{Topic: "text", Partition: 2, Value: "x\xff\xfey\xc3z\xf0\x9f\x98\x80"},
			{Topic: "text", Partition: 3, Value: ""},
			{Topic: "text", Partition: 3, Value: "c"},
			{Topic: "orders", Value: `{"id":"o1","quantity":2}`},
			{Topic: "orders", Value: `{"id":"o2","quantity":-1}`},
			{Topic: "orders", Value: `not json`},
			{Topic: "orders", Value: `{"id":"o3","quantity":5}`},
		},
	}
	runs := []struct {
		name  string
		sides map[string]kafkatest.Impl
	}{
		{"reference", map[string]kafkatest.Impl{"java": kafkatest.JVM(jar)}},
		{"hybrid", map[string]kafkatest.Impl{"java": kafkatest.JVMLaunch(launch(listeners)), "go": kafkatest.Binary(bin, t.TempDir())}},
		{"seed: container left on", map[string]kafkatest.Impl{"java": kafkatest.JVM(jar), "go": kafkatest.Binary(bin, t.TempDir())}},
		{"seed: wrong listener off", map[string]kafkatest.Impl{"java": kafkatest.JVMLaunch(launch([]string{"jago.fixture.listener.OrderListener#onOrder(java.lang.String)"})), "go": kafkatest.Binary(bin, t.TempDir())}},
	}
	out := make([]kafkatest.Mixed, len(runs))
	logs := make([]map[string]string, len(runs))
	errs := make([]error, len(runs))
	var wg sync.WaitGroup
	for i, r := range runs {
		wg.Go(func() {
			sc := sc
			sc.Name = r.name
			out[i], logs[i], errs[i] = kafkatest.RunSides(context.Background(), sc, r.sides)
		})
	}
	wg.Wait()
	if errs[0] != nil {
		t.Fatalf("reference: %v\n%s", errs[0], logs[0]["java"])
	}
	ref := out[0]
	// Ten deliveries of fail-1 and one of each other text value; ten of
	// the order with a negative quantity, one of each other parsed order
	// (the one that is not JSON fails before its effect).
	if n, o := len(ref.Effects["java"]["text"]), len(ref.Effects["java"]["order"]); n != 17 || o != 12 {
		t.Fatalf("reference deliveries: text %d, order %d; want 17 and 12\n%v", n, o, ref.Effects)
	}
	// judge returns why a run is not the reference with the text
	// listener moved to Go, or "" when it is.
	judge := func(m kafkatest.Mixed, err error) string {
		if err != nil {
			return err.Error()
		}
		var why []string
		if want := map[string]int{"text-group": 1, "orders-group": 1}; !reflect.DeepEqual(m.Members, want) {
			why = append(why, fmt.Sprintf("group members %v, want %v", m.Members, want))
		}
		if n := len(m.Effects["java"]["text"]); n > 0 {
			why = append(why, fmt.Sprintf("the Java service handled %d text deliveries", n))
		}
		if got, want := sorted(m.Effects["go"]["text"]), sorted(ref.Effects["java"]["text"]); !reflect.DeepEqual(got, want) {
			why = append(why, fmt.Sprintf("Go made %d text deliveries, want %d (%q)", len(got), len(want), got))
		}
		if n := len(m.Effects["go"]["order"]); n > 0 {
			why = append(why, fmt.Sprintf("the Go binary handled %d order deliveries", n))
		}
		if got, want := m.Effects["java"]["order"], ref.Effects["java"]["order"]; !reflect.DeepEqual(got, want) {
			why = append(why, fmt.Sprintf("Java's order deliveries %q, want %q", got, want))
		}
		if !reflect.DeepEqual(m.Committed, ref.Committed) {
			why = append(why, fmt.Sprintf("committed %v, want %v", m.Committed, ref.Committed))
		}
		return strings.Join(why, "; ")
	}
	if why := judge(out[1], errs[1]); why != "" {
		t.Fatalf("hybrid: %s\nJava log:\n%s\nGo log:\n%s", why, logs[1]["java"], logs[1]["go"])
	}
	t.Logf("hybrid: text handled once each by Go (%d deliveries over 4 partitions), orders by Java (%d); committed %v",
		len(out[1].Effects["go"]["text"]), len(out[1].Effects["java"]["order"]), out[1].Committed)
	for i := 2; i < len(runs); i++ {
		why := judge(out[i], errs[i])
		if why == "" {
			t.Errorf("%s: not caught", runs[i].name)
			continue
		}
		t.Logf("%s: caught: %s", runs[i].name, why)
	}
}

func sorted(s []string) []string {
	c := append([]string(nil), s...)
	sort.Strings(c)
	return c
}
