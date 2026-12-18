// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/spring"
)

// Tests that are about something other than outside configuration run
// against an empty reference configuration ("no other files, no
// arguments, no environment"). A test of the run with no reference
// sets tryOptions.NoReference.
func init() { testReference = &spring.ReferenceConfig{} }

func configurationGaps(rep *tryReport) []Gap {
	var out []Gap
	for _, g := range rep.Gaps {
		if g.Stage == stageConfig {
			out = append(out, g)
		}
	}
	return out
}

// Without a reference configuration the run states once that some
// operations depend on properties outside configuration can override,
// and names them, their number and the flags that settle them. The
// operations stay unconfirmed, and no gap is repeated per operation.
func TestTryWithoutReferenceStatesOutsideConfigurationOnce(t *testing.T) {
	fixture := newSpringFixture(t)
	api := func(body string) map[string]string {
		return map[string]string{
			"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + bootDumpMain + "}",
			"example/Api.java": "package example;\nimport org.springframework.web.bind.annotation.*;\n" + body,
		}
	}
	t.Run("two routes", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", api(`@RestController public class Api {
  @GetMapping("/local") public String get() { return "local"; }
  @GetMapping("/") public String root() { return "root"; }
}`), map[string][]byte{"BOOT-INF/classes/application.properties": []byte("server.servlet.context-path=/v2\n")}, nil)
		rep, err := assess(tryOptions{Path: jar, NoReference: true})
		gaps := configurationGaps(rep)
		if err == nil || rep.Status != "incomplete" || len(gaps) != 1 {
			t.Fatalf("want one run-level configuration gap, got %v status=%s gaps=%v", err, rep.Status, rep.Gaps)
		}
		for _, want := range []string{"2 operations depend on", "2 HTTP operations depend on", "server.servlet.context-path", "--config-arg", "--config-env", "--config-dir", "empty directory"} {
			if !strings.Contains(gaps[0].Reason, want) {
				t.Errorf("gap does not say %q: %s", want, gaps[0].Reason)
			}
		}
		if strings.Contains(gaps[0].Reason, "spring.temporal") {
			t.Errorf("gap names a Temporal property in an application with none: %s", gaps[0].Reason)
		}
		mentions := 0
		for _, g := range rep.Gaps {
			if strings.Contains(g.Reason, "server.servlet.context-path") {
				mentions++
			}
		}
		if mentions != 1 {
			t.Errorf("want the context path named by one gap, got %d: %v", mentions, rep.Gaps)
		}
		var found bool
		for _, p := range rep.OutsideConfiguration {
			found = found || p.Name == "server.servlet.context-path" && p.Operations == 2
		}
		if !found {
			t.Errorf("want the structured detail to count 2 operations on the context path, got %+v", rep.OutsideConfiguration)
		}
		if len(rep.Operations) != 2 {
			t.Fatalf("want 2 operations, got %+v", rep.Operations)
		}
		for _, op := range rep.Operations {
			if op.Verdict != verdictUnconfirmed || op.Closes {
				t.Errorf("operation must stay unconfirmed: %+v", op)
			}
		}
	})
	t.Run("an empty reference settles it", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", api(`@RestController public class Api {
  @GetMapping("/local") public String get() { return "local"; }
}`), nil, nil)
		rep, _ := assess(tryOptions{Path: jar, Reference: &spring.ReferenceConfig{}})
		if gaps := configurationGaps(rep); len(gaps) != 0 || len(rep.OutsideConfiguration) != 0 {
			t.Fatalf("an empty reference configuration still leaves a gap: %v %+v", gaps, rep.OutsideConfiguration)
		}
		if rep.Status != "complete" || rep.Totals.WouldConvert != 1 {
			t.Fatalf("want the route decided under an empty reference, got status=%s totals=%+v gaps=%v", rep.Status, rep.Totals, rep.Gaps)
		}
	})
	t.Run("no operation depends on a property", func(t *testing.T) {
		t.Parallel()
		jar := fixture.jar(t, "example.App", api(`@org.springframework.stereotype.Component public class Api {}`), nil, nil)
		rep, _ := assess(tryOptions{Path: jar, NoReference: true})
		if gaps := configurationGaps(rep); len(gaps) != 0 {
			t.Fatalf("a run with no HTTP or Temporal operation must not carry the gap: %v", gaps)
		}
	})
}
