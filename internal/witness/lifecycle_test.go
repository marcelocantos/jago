// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package witness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
)

// Compile once on 5.3 and exercise the disposal reader against both
// single-method adapter layouts. These are real factories, not app boots.
func TestLifecycleSpring5(t *testing.T) {
	root := os.Getenv("JAGO_SPRING5_INPUTS")
	if root == "" {
		t.Skip("set JAGO_SPRING5_INPUTS to the census caches for the Spring 5 compatibility check")
	}
	java, err := jdk.Tool("java")
	if err != nil {
		t.Fatal(err)
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, tc := range []struct{ app, version, boot, annotations string }{
		{"eladmin", "5.3.39", "2.7.18", "jakarta/annotation/jakarta.annotation-api/1.3.5/jakarta.annotation-api-1.3.5.jar"},
		{"litemall", "5.1.7.RELEASE", "2.1.5.RELEASE", "javax/annotation/javax.annotation-api/1.3.2/javax.annotation-api-1.3.2.jar"},
	} {
		lib := filepath.Join(root, tc.app, "cache/m2/org/springframework")
		paths := []string{dir, filepath.Join(root, tc.app, "cache/m2", tc.annotations)}
		for _, name := range []string{"spring-aop", "spring-beans", "spring-context", "spring-core", "spring-expression", "spring-jcl"} {
			paths = append(paths, filepath.Join(lib, name, tc.version, name+"-"+tc.version+".jar"))
		}
		for _, name := range []string{"spring-boot", "spring-boot-autoconfigure"} {
			paths = append(paths, filepath.Join(lib, "boot", name, tc.boot, name+"-"+tc.boot+".jar"))
		}
		cp := strings.Join(paths, string(os.PathListSeparator))
		if tc.version == "5.3.39" {
			if err := build(javac, filepath.Join(dir, "witness"), cp, []string{"java"}); err != nil {
				t.Fatal(err)
			}
			args := []string{"--release", "17", "-cp", cp + string(os.PathListSeparator) + filepath.Join(dir, "witness"), "-d", dir, "testdata/LegacyDisposal.java"}
			if log, err := child.Command(javac, args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, log)
			}
		}
		cmd := child.Command(java, "-cp", cp+string(os.PathListSeparator)+filepath.Join(dir, "witness"), "jago.witness.LegacyDisposal")
		cmd.Stderr = os.Stderr
		data, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Lifecycle Lifecycle
			Scheduled Scheduled
			Calls     []string
		}
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		tick := ScheduledTask{Holder: "registrar", ScheduledMethod: ScheduledMethod{
			Class: "jago.witness.LegacyDisposal", Method: "tick", Descriptor: "()V",
		}}
		tasks := []ScheduledTask{tick, {Holder: "registrar", Kind: "anonymous-runnable"}, {Holder: "registrar", Kind: "synthetic-runnable"}}
		if !slices.Equal(result.Scheduled.Holders, []string{"registrar"}) ||
			!slices.Equal(result.Scheduled.Tasks, tasks) || len(result.Scheduled.Problems) != 0 {
			t.Fatalf("Spring %s scheduled dispatch: %+v", tc.version, result.Scheduled)
		}
		t.Logf("Spring %s called and recorded scheduled %v", tc.version, tasks)
		var methods []string
		for _, c := range result.Lifecycle.Callbacks {
			if c.Source == "annotation" {
				// This factory deliberately has no witness initializer.
				if c.Phase == "init" && c.InitOrigin != "missing-init-observer" {
					t.Fatalf("Spring %s credited an unobserved init: %+v", tc.version, c)
				}
				want := map[string]string{"init": "javax.annotation.PostConstruct", "destroy": "javax.annotation.PreDestroy"}
				if c.Annotation != want[c.Phase] || c.Class != "jago.witness.LegacyDisposal$Both" {
					t.Fatalf("Spring %s wrong annotation identity: %+v", tc.version, c)
				}
				methods = append(methods, c.Phase+"."+c.Method)
				continue
			}
			if c.Phase != "destroy" {
				t.Fatalf("unexpected row: %+v", c)
			}
			methods = append(methods, c.Method)
		}
		slices.Sort(methods)
		if len(result.Lifecycle.Problems) != 0 || !slices.Equal(result.Calls, []string{"close", "destroy", "destroy.finish", "init.begin", "stop"}) || !slices.Equal(methods, result.Calls) {
			t.Fatalf("Spring %s: %+v", tc.version, result)
		}
		t.Logf("Spring %s called and recorded %v", tc.version, methods)
	}
}
