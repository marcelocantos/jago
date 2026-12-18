// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// The spring-kafka fixture rt/kafka is held to (rt/kafka/testdata/listener),
// built; `cv -d kafka-test` builds it and sets the variable.
const kafkaJarVar = "JAGO_KAFKA_FIXTURE_JAR"

func kafkaFixture(t *testing.T) string {
	t.Helper()
	jar := os.Getenv(kafkaJarVar)
	if jar == "" {
		t.Skipf("set %s to the built rt/kafka fixture", kafkaJarVar)
	}
	if _, err := exec.LookPath("javac"); err != nil {
		t.Skip("javac not available")
	}
	return jar
}

// kafkaVariantJar compiles the Java sources under testdata/try-kafka/<dir>
// against the fixture's own libraries and returns a copy of the fixture
// with the classes added to BOOT-INF/classes.
func kafkaVariantJar(t *testing.T, fixture, dir string) string {
	t.Helper()
	tmp := t.TempDir()
	zr, err := zip.OpenReader(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var cp []string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "BOOT-INF/lib/") && strings.HasSuffix(f.Name, ".jar") ||
			f.Name == "BOOT-INF/classes/jago/fixture/listener/Order.class" {
			dst := filepath.Join(tmp, "cp", f.Name)
			copyZipEntry(t, f, dst)
			if strings.HasSuffix(f.Name, ".jar") {
				cp = append(cp, dst)
			}
		}
	}
	cp = append(cp, filepath.Join(tmp, "cp", "BOOT-INF", "classes"))
	var srcs []string
	filepath.Walk(filepath.Join("testdata", "try-kafka", dir), func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(p, ".java") {
			srcs = append(srcs, p)
		}
		return nil
	})
	classes := filepath.Join(tmp, "classes")
	args := append([]string{"--release", "17", "-parameters", "-cp", strings.Join(cp, string(os.PathListSeparator)), "-d", classes}, srcs...)
	if out, err := child.Command("javac", args...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	out := filepath.Join(tmp, "variant.jar")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, e := range zr.File {
		if strings.HasSuffix(e.Name, "/") {
			if _, err := zw.Create(e.Name); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := zw.Copy(e); err != nil {
			t.Fatal(err)
		}
	}
	filepath.Walk(classes, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(classes, p)
		hdr := &zip.FileHeader{Name: "BOOT-INF/classes/" + filepath.ToSlash(rel), Method: zip.Deflate}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(p)
		w.Write(data)
		return nil
	})
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

func copyZipEntry(t *testing.T, f *zip.File, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	w, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := io.Copy(w, r); err != nil {
		t.Fatal(err)
	}
}

// tryKafka runs jago try with an empty reference configuration plus
// args and returns each operation's verdict and blocker names by method
// name.
func tryKafka(t *testing.T, jar string, args ...string) (map[string]string, map[string][]string) {
	t.Helper()
	report := filepath.Join(t.TempDir(), "report.json")
	argv := append([]string{"-o", report, "--config-dir", t.TempDir()}, args...)
	argv = append(argv, jar)
	if out, err := captureStdout(t, func() error { return runTry(argv) }); err != nil {
		t.Fatalf("jago try: %v\n%s", err, out)
	}
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	var rep tryReport
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Status != "complete" {
		t.Fatalf("status %s: %s", rep.Status, rep.Diagnostic)
	}
	verdicts, blockers := map[string]string{}, map[string][]string{}
	for _, op := range rep.Operations {
		m := op.Method[:strings.IndexByte(op.Method, '(')]
		verdicts[m] = op.Verdict
		for _, b := range op.Blockers {
			blockers[m] = append(blockers[m], b.Kind+" "+b.Name)
		}
		sort.Strings(blockers[m])
	}
	return verdicts, blockers
}

// TestTryKafkaSlice: a listener inside rt/kafka's slice would convert; one
// just outside it would not, and its blockers name what is outside. The
// slice is the one rt/kafka/slice states and rt/kafka's JVM comparison
// holds (TestListenerMatchesJVM).
func TestTryKafkaSlice(t *testing.T) {
	fixture := kafkaFixture(t)
	jar := kafkaVariantJar(t, fixture, "variants")
	verdicts, blockers := tryKafka(t, jar)
	feature := func(name string) string { return "unmodelled-feature " + name }
	cases := []struct {
		method string
		want   string   // verdict
		names  []string // each must appear among the blockers
	}{
		{"onText", verdictConvertible, nil},
		{"plain", verdictConvertible, nil},
		{"payload", verdictConvertible, nil},
		{"defaults", verdictConvertible, nil},
		{"onOrder", verdictBlocked, []string{"framework-type tools/jackson/databind/ObjectMapper"}},
		{"concurrency", verdictBlocked, []string{feature("@KafkaListener(concurrency)")}},
		{"factory", verdictBlocked, []string{feature("@KafkaListener(containerFactory)")}},
		{"errorHandler", verdictBlocked, []string{feature("@KafkaListener(errorHandler)")}},
		{"batch", verdictBlocked, []string{feature("@KafkaListener(batch)"), feature("listener parameters (Ljava/util/List;) (one String payload is modelled)")}},
		{"pattern", verdictBlocked, []string{feature("@KafkaListener(topicPattern)"), feature("@KafkaListener without topics (topicPattern or topicPartitions)")}},
		{"spel", verdictBlocked, []string{feature(`@KafkaListener(topics) SpEL expression "#{'v'}"`)}},
		{"props", verdictBlocked, []string{feature("@KafkaListener(properties)")}},
		{"reply", verdictBlocked, []string{feature("@SendTo reply"), feature("listener return type Ljava/lang/String; (a reply)")}},
		{"pojo", verdictBlocked, []string{feature("listener parameters (Ljago/fixture/listener/Order;) (one String payload is modelled)")}},
		{"header", verdictBlocked, []string{feature("listener parameters (Ljava/lang/String;Ljava/lang/String;) (one String payload is modelled)")}},
		{"record", verdictBlocked, []string{feature("listener parameters (Lorg/apache/kafka/clients/consumer/ConsumerRecord;) (one String payload is modelled)")}},
		{"on", verdictBlocked, []string{feature("class-level @KafkaListener with @KafkaHandler")}},
	}
	for _, c := range cases {
		if verdicts[c.method] != c.want {
			t.Errorf("%s: verdict %q, want %q; blockers %q", c.method, verdicts[c.method], c.want, blockers[c.method])
		}
		for _, n := range c.names {
			found := false
			for _, b := range blockers[c.method] {
				found = found || b == n
			}
			if !found {
				t.Errorf("%s: no blocker %q among %q", c.method, n, blockers[c.method])
			}
		}
	}
	if len(verdicts) != len(cases) {
		t.Errorf("%d operations, want %d: %v", len(verdicts), len(cases), verdicts)
	}
}

// TestTryKafkaConfiguration: with a reference configuration, a
// spring.kafka key the runtime does not model takes the listener out of
// the slice by name; producer keys do not; an application error handler
// bean takes out every listener.
func TestTryKafkaConfiguration(t *testing.T) {
	fixture := kafkaFixture(t)
	verdicts, blockers := tryKafka(t, fixture,
		"--config-arg", "--spring.kafka.listener.ack-mode=MANUAL",
		"--config-arg", "--spring.kafka.producer.acks=all")
	want := "unmodelled-feature spring.kafka.listener.ack-mode=MANUAL (supported: batch)"
	if verdicts["onText"] != verdictBlocked || len(blockers["onText"]) != 1 || blockers["onText"][0] != want {
		t.Errorf("ack-mode MANUAL: %s %q, want %s [%s]", verdicts["onText"], blockers["onText"], verdictBlocked, want)
	}
	verdicts, _ = tryKafka(t, fixture, "--config-env", "SPRING_KAFKA_LISTENER_ACKMODE=batch",
		"--config-arg", "--spring.kafka.consumer.auto-offset-reset=latest")
	if verdicts["onText"] != verdictConvertible {
		t.Errorf("modelled keys: %s, want %s", verdicts["onText"], verdictConvertible)
	}
	jar := kafkaVariantJar(t, fixture, "customised")
	verdicts, blockers = tryKafka(t, jar)
	want = "unmodelled-feature application bean jago.fixture.listener.ErrorHandling.errorHandler returns a org.springframework.kafka.listener.CommonErrorHandler"
	if verdicts["onText"] != verdictBlocked || !strings.Contains(strings.Join(blockers["onText"], "\n"), want) {
		t.Errorf("error handler bean: %s %q, want %s with %q", verdicts["onText"], blockers["onText"], verdictBlocked, want)
	}
}
