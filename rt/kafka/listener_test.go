// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package kafka_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/rt/kafka/kafkatest"
)

// fixtureScenario is the input both implementations consume: the text
// listener (topic from a property, the default group) sees successes, a
// retried failure, a fatal ClassCastException directly and as a cause, a
// tombstone, malformed UTF-8 and an empty value; the orders listener
// (literal topic, groupId from a property) parses JSON in its body and
// fails on a negative quantity and on text that is not JSON.
var fixtureScenario = kafkatest.Scenario{
	Name:   "fixture",
	Topics: map[string]int32{"text": 1, "orders": 1},
	Groups: []string{"text-group", "orders-group"},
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
		{Topic: "orders", Value: `{"id":"o1","quantity":2}`},
		{Topic: "orders", Value: `{"id":"o2","quantity":-1}`},
		{Topic: "orders", Value: `not json`},
		{Topic: "orders", Value: `{"id":"o3","quantity":5}`},
	},
}

func goImpl(bin, seed string) kafkatest.Impl {
	return func(ctx context.Context, addr string, args []string) (*child.Cmd, io.ReadCloser, error) {
		res, err := filepath.Abs("testdata/listener/src/main/resources")
		if err != nil {
			return nil, nil, err
		}
		cmd := child.CommandContext(ctx, bin, append([]string{res, "--spring.kafka.bootstrap-servers=" + addr}, args...)...)
		cmd.Dir = os.TempDir()
		cmd.Env = append(os.Environ(), "JAGO_KAFKA_SEED="+seed)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, nil, err
		}
		cmd.Stderr = cmd.Stdout
		return cmd, out, cmd.Start()
	}
}

func buildGo(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "golistener")
	if out, err := child.Command("go", "build", "-o", bin, "./testdata/golistener").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

// TestListenerMatchesJVM runs the fixture's listeners on the JVM twice
// (reference and control) and in Go, each on its own fresh broker with
// the same input, and requires identical outcomes: every delivery the
// listener saw, in order (retries included), and every group's committed
// offsets. The control shows the kafkatest.Outcome is deterministic, so any
// difference is the candidate's.
func TestListenerMatchesJVM(t *testing.T) {
	if testing.Short() {
		t.Skip("starts brokers and JVMs")
	}
	jar := fixtureJar(t)
	bin := buildGo(t)
	runs := []struct {
		name  string
		start kafkatest.Impl
	}{
		{"JVM reference", kafkatest.JVM(jar)},
		{"JVM control", kafkatest.JVM(jar)},
		{"Go candidate", goImpl(bin, "")},
	}
	out := make([]kafkatest.Outcome, len(runs))
	errs := make([]error, len(runs))
	logs := make([]string, len(runs))
	var wg sync.WaitGroup
	for i, r := range runs {
		wg.Go(func() { out[i], logs[i], errs[i] = kafkatest.Run(context.Background(), fixtureScenario, r.start) })
	}
	wg.Wait()
	for i, r := range runs {
		if errs[i] != nil {
			t.Fatalf("%s: %v\n%s", r.name, errs[i], logs[i])
		}
	}
	if !reflect.DeepEqual(out[0], out[1]) {
		t.Fatalf("two JVM runs differ, so the scenario is not deterministic\n%s\n%s", out[0], out[1])
	}
	// Sanity on the reference: the scenario exercises what it says.
	if n := len(out[0].Effects["text"]); n != 1+10+1+1+1+3 {
		t.Errorf("JVM text deliveries: %d, want 17 (a, fail-1 ×10, b, cast-1, wrapped-1, three more)\n%s", n, out[0])
	}
	compare(t, out[0], out[2])
	t.Logf("JVM and Go agree:\n%s", out[0])
}

// TestSeededFaultsAreCaught shows the comparison is sensitive: each
// seeded variant of the Go side must differ from the JVM. The runtime's
// own seeded faults (retry count, fatal classification, decoding, commit
// point) are measured by editing rt/kafka and are listed in the README.
func TestSeededFaultsAreCaught(t *testing.T) {
	if testing.Short() {
		t.Skip("starts brokers and JVMs")
	}
	jar := fixtureJar(t)
	bin := buildGo(t)
	seeds := []string{"group", "topic", "reset"}
	impls := []kafkatest.Impl{kafkatest.JVM(jar)}
	for _, s := range seeds {
		impls = append(impls, goImpl(bin, s))
	}
	out := make([]kafkatest.Outcome, len(impls))
	errs := make([]error, len(impls))
	// A seed that never reaches the end offsets is caught by its limit.
	// The Go side settles in about 3 s (measured: retries are in place,
	// then 1.5 s of quiet), so 20 s is generous; the JVM keeps the
	// default, since it alone takes about 15 s to start.
	seeded := fixtureScenario
	seeded.Limit = 20 * time.Second
	var wg sync.WaitGroup
	for i, im := range impls {
		sc := fixtureScenario
		if i > 0 {
			sc = seeded
		}
		wg.Go(func() { out[i], _, errs[i] = kafkatest.Run(context.Background(), sc, im) })
	}
	wg.Wait()
	if errs[0] != nil {
		t.Fatalf("JVM: %v", errs[0])
	}
	for i, s := range seeds {
		// A seed may also show up as never reaching the end offsets.
		if errs[i+1] == nil && reflect.DeepEqual(out[0], out[i+1]) {
			t.Errorf("seed %q: not caught", s)
		} else {
			t.Logf("seed %q caught (err=%v)", s, errs[i+1] != nil)
		}
	}
}
