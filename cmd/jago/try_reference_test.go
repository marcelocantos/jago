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

// System properties replace a Spring property as the environment does.
// A -D option in a JAVA option variable is honoured, one jago cannot
// read word by word leaves every property undecided with the reason,
// and the report states what it assumes about the java command line.
func TestTryReferenceSystemProperties(t *testing.T) {
	if err := runTry([]string{"--config-env", "A=B", "app.jar"}); err == nil || !strings.Contains(err.Error(), "--config-dir") {
		t.Fatalf("--config-env without --config-dir must be refused, naming --config-dir; got %v", err)
	}
	if err := runTry([]string{"--config-dir", "", "--config-env", "A=B", "app.jar"}); err == nil || !strings.Contains(err.Error(), "--config-dir is empty") {
		t.Fatalf("an empty --config-dir must be named as empty, not as missing; got %v", err)
	}
	fixture := newSpringFixture(t)
	jar := fixture.jar(t, "example.App", map[string]string{
		"example/App.java": "package example;\n@org.springframework.boot.autoconfigure.SpringBootApplication public class App {" + bootDumpMain + "}",
		"example/Api.java": "package example;\nimport org.springframework.web.bind.annotation.*;\n@RestController public class Api { @GetMapping(\"/local\") public String get() { return \"local\"; } }",
	}, map[string][]byte{"BOOT-INF/classes/application.properties": []byte("server.servlet.context-path=/v2\n")}, nil)
	for _, tc := range []struct {
		name string
		ref  spring.ReferenceConfig
		want string // the route, or "" for undecided
	}{
		{"packaged", spring.ReferenceConfig{}, "/v2/local"},
		{"command line -D", spring.ReferenceConfig{SystemProperties: []string{"server.servlet.context-path=/v3"}}, "/v3/local"},
		{"JAVA_TOOL_OPTIONS", spring.ReferenceConfig{Environ: []string{"JAVA_TOOL_OPTIONS=-Xmx1g -Dserver.servlet.context-path=/v4"}}, "/v4/local"},
		{"_JAVA_OPTIONS wins", spring.ReferenceConfig{
			Environ:          []string{"_JAVA_OPTIONS=-Dserver.servlet.context-path=/v5", "JDK_JAVA_OPTIONS=-Dserver.servlet.context-path=/v6"},
			SystemProperties: []string{"server.servlet.context-path=/v7"},
		}, "/v5/local"},
		{"environment loses to -D", spring.ReferenceConfig{
			Environ:          []string{"SERVER_SERVLET_CONTEXTPATH=/env"},
			SystemProperties: []string{"server.servlet.context-path=/v8"},
		}, "/v8/local"},
		{"quoted", spring.ReferenceConfig{Environ: []string{`JAVA_TOOL_OPTIONS=-Dserver.servlet.context-path="/v9"`}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref := tc.ref
			rep, _ := assess(tryOptions{Path: jar, Reference: &ref})
			text := renderTry(rep)
			if !strings.Contains(text, "assumes the java command line sets no -D system property") {
				t.Errorf("report does not state the -D assumption:\n%s", text)
			}
			if tc.want == "" {
				if rep.Status == "complete" || !strings.Contains(rep.Diagnostic, "JAVA_TOOL_OPTIONS") {
					t.Fatalf("an unreadable JAVA_TOOL_OPTIONS must leave the route undecided and say why; status=%s\n%s", rep.Status, text)
				}
				return
			}
			if rep.Status != "complete" || len(rep.Operations) != 1 || !strings.Contains(rep.Operations[0].Name, tc.want) {
				t.Fatalf("want %s decided, got status=%s\n%s", tc.want, rep.Status, text)
			}
		})
	}
}

// An empty --config-dir is named as empty whether or not another
// --config-* flag is given, never read as no reference at all.
func TestTryEmptyConfigDirAlone(t *testing.T) {
	for _, args := range [][]string{
		{"--config-dir", "", "app.jar"},
		{"--config-dir=", "app.jar"},
		{"--config-dir", "", "--config-sysprop", "a=b", "app.jar"},
	} {
		if err := runTry(args); err == nil || !strings.Contains(err.Error(), "--config-dir is empty") {
			t.Errorf("%q: want the empty --config-dir named, got %v", args, err)
		}
	}
}
