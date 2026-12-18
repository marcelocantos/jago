// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package cut

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// standIn is a binary that, if it is ever run, records that it ran and
// binds a port, as a generated service from before the probe would: it
// takes --jago.kafka-listeners for a Spring property and serves.
const standIn = `package main

import (
	"fmt"
	"net"
	"os"
)

var listeners = []string{"a.B#on(java.lang.String)"}

var activities = []string{"a.TasksImpl"}

func main() {
	if probe(os.Args[1:]) {
		return
	}
	os.WriteFile(os.Getenv("STANDIN_RAN"), []byte("ran"), 0o644)
	if l, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		defer l.Close()
	}
	fmt.Println("serving")
	select {}
}
`

const probeOn = `//go:build jago_probe_1

package main

import "fmt"

func probe(args []string) bool {
	if len(args) == 1 && args[0] == "--jago.kafka-listeners" {
		for _, l := range listeners {
			fmt.Println(l)
		}
		return true
	}
	if len(args) == 1 && args[0] == "--jago.temporal-activities" {
		for _, a := range activities {
			fmt.Println(a)
		}
		return true
	}
	return false
}
`

const probeOff = `//go:build !jago_probe_1

package main

func probe([]string) bool { return false }
`

func buildStandIn(t *testing.T, tags ...string) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range map[string]string{"go.mod": "module standin\n\ngo 1.22\n", "main.go": standIn, "on.go": probeOn, "off.go": probeOff} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "service")
	args := []string{"build", "-trimpath", "-buildvcs=false", "-o", bin}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command("go", append(args, ".")...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// A binary without the probe is refused by name and never run: the
// probe must not start a service.
func TestListenersNeverRunsABinaryWithoutTheProbe(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	t.Setenv("STANDIN_RAN", ran)
	for name, bin := range map[string]string{
		"older generated binary": buildStandIn(t),
		"other build tags":       buildStandIn(t, "netgo", "jago_probe_10"),
		"not a Go binary":        script(t, ran),
	} {
		_, err := Listeners(bin)
		if err == nil || !strings.Contains(err.Error(), "rebuild it with jago build") {
			t.Errorf("%s: Listeners err = %v, want a refusal naming the rebuild", name, err)
		}
		_, err = TemporalActivities(bin)
		if err == nil || !strings.Contains(err.Error(), "rebuild it with jago build") {
			t.Errorf("%s: TemporalActivities err = %v, want a refusal naming the rebuild", name, err)
		}
		if _, statErr := os.Stat(ran); statErr == nil {
			t.Fatalf("%s: the binary was executed", name)
		}
	}
}

func script(t *testing.T, ran string) string {
	p := filepath.Join(t.TempDir(), "service.sh")
	os.WriteFile(p, []byte("#!/bin/sh\necho ran > '"+ran+"'\n"), 0o755)
	return p
}

func TestListenersAsksABinaryWithTheProbe(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	t.Setenv("STANDIN_RAN", ran)
	got, err := Listeners(buildStandIn(t, "netgo", ProbeTag))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.B#on(java.lang.String)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listeners = %q, want %q", got, want)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the probe started the service")
	}
}

func TestTemporalActivitiesAsksABinaryWithTheProbe(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	t.Setenv("STANDIN_RAN", ran)
	got, err := TemporalActivities(buildStandIn(t, ProbeTag))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.TasksImpl"}; !reflect.DeepEqual(got, want) {
		t.Errorf("TemporalActivities = %q, want %q", got, want)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the probe started the service")
	}
}

// With nothing to cut the jar runs as it is; a malformed name is refused
// before anything is compiled.
func TestJavaArgs(t *testing.T) {
	got, err := JavaArgs("app.jar", t.TempDir(), Cuts{})
	if err != nil || !reflect.DeepEqual(got, []string{"-jar", "app.jar"}) {
		t.Fatalf("JavaArgs with no cuts = %q, %v", got, err)
	}
	for _, c := range []Cuts{
		{KafkaListeners: []string{"a.B.on"}},
		{TemporalActivities: []string{"a.B;c.D"}},
		{TemporalActivities: []string{"a.B#on()"}},
		{TemporalActivities: []string{""}},
	} {
		if _, err := JavaArgs("app.jar", t.TempDir(), c); err == nil {
			t.Errorf("JavaArgs(%+v) accepted a malformed name", c)
		}
	}
}

// Each cut compiles alone: a service without spring-kafka can still cut
// its Temporal activities, and the reverse.
func TestSourcesPerCut(t *testing.T) {
	k, err := sources(Cuts{KafkaListeners: []string{"a.B#on()"}})
	if err != nil {
		t.Fatal(err)
	}
	tc, err := sources(Cuts{TemporalActivities: []string{"a.B"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(k.files) != 1 || !strings.HasSuffix(k.files[0], "KafkaCut.java") || k.initializers != "jago.cut.KafkaCut" {
		t.Errorf("Kafka cut sources %+v", k)
	}
	if len(tc.files) != 1 || !strings.HasSuffix(tc.files[0], "TemporalCut.java") || tc.initializers != "jago.cut.TemporalCut" {
		t.Errorf("Temporal cut sources %+v", tc)
	}
}
