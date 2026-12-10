// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/wiring"
)

// env is a wiring.Env and a jdbc.Properties over a map.
type env map[string]string

func (e env) Get(key string) (string, bool) { v, ok := e[key]; return v, ok }
func (e env) AcceptsProfiles(string) bool   { return false }

// TestConditionsAgainstWitness holds the Go condition implementations
// to what real Spring Boot decided. testdata/conditions/boot-<line>.json
// was written by `jago witness` booting the recorder application.
// Boot 4 moved the three opaque conditions to new class names; the
// witness for the line under test names one generation or the other.
func TestConditionsAgainstWitness(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "conditions", "boot-"+jdbctest.BootLine()+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Properties map[string]string `json:"properties"`
		Conditions map[string]struct {
			Outcomes []struct {
				Condition string `json:"condition"`
				Match     bool   `json:"match"`
			} `json:"outcomes"`
		} `json:"conditions"`
	}
	if err := json.Unmarshal(data, &recorded); err != nil {
		t.Fatal(err)
	}
	generations := []map[string]wiring.CustomCondition{
		{
			"org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration$PooledDataSourceCondition":                 jdbc.PooledDataSourceCondition,
			"org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration$EmbeddedDatabaseCondition":                 jdbc.EmbeddedDatabaseCondition,
			"org.springframework.boot.autoconfigure.sql.init.SqlInitializationAutoConfiguration$SqlInitializationModeCondition": jdbc.SqlInitializationModeCondition,
		},
		{
			"org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration$PooledDataSourceCondition": jdbc.PooledDataSourceCondition,
			"org.springframework.boot.jdbc.autoconfigure.DataSourceAutoConfiguration$EmbeddedDatabaseCondition": jdbc.EmbeddedDatabaseCondition,
			"org.springframework.boot.sql.autoconfigure.init.OnSqlInitializationCondition":                      jdbc.SqlInitializationModeCondition,
		},
	}
	present := map[string]bool{}
	for _, c := range recorded.Conditions {
		for _, o := range c.Outcomes {
			present[o.Condition] = true
		}
	}
	var impl map[string]wiring.CustomCondition
	for _, g := range generations {
		ok := true
		for class := range g {
			if !present[class] {
				ok = false
				break
			}
		}
		if ok {
			impl = g
			break
		}
	}
	if impl == nil {
		t.Fatal("the witness recording has neither the Boot 3 nor the Boot 4 JDBC condition classes")
	}
	ctx := &wiring.Context{Env: env(recorded.Properties)}
	seen := map[string]bool{}
	for source, c := range recorded.Conditions {
		for _, o := range c.Outcomes {
			f := impl[o.Condition]
			if f == nil {
				continue
			}
			seen[o.Condition] = true
			got, err := f(ctx, &wiring.Guard{Kind: wiring.Custom, Class: o.Condition})
			if err != nil || got != o.Match {
				t.Errorf("%s on %s: Spring decided %v, Go decided %v (%v)", o.Condition, source, o.Match, got, err)
			}
		}
	}
	for class := range impl {
		if !seen[class] {
			t.Errorf("the witness recording has no outcome for %s", class)
		}
	}
}

// TestDiffNoticesDifferences is the comparator's negative control: a
// fixture changed in any one respect must be reported.
func TestDiffNoticesDifferences(t *testing.T) {
	read := func() *jdbctest.Fixture {
		f, err := jdbctest.ReadFixture("tx/requires-new-commits-outer-rolls-back", jdbctest.BootLine())
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if diffs := jdbctest.Diff(read(), read()); len(diffs) != 0 {
		t.Fatalf("a fixture differs from itself: %v", diffs)
	}
	other := "changed"
	for name, change := range map[string]func(f *jdbctest.Fixture){
		"exception message":   func(f *jdbctest.Fixture) { f.Steps[1].Exception.Message = &other },
		"exception class":     func(f *jdbctest.Fixture) { f.Steps[1].Exception.Class = "java.lang.RuntimeException" },
		"peer view":           func(f *jdbctest.Fixture) { f.Steps[0].Peer = []string{"outer", "inner"} },
		"missing step":        func(f *jdbctest.Fixture) { f.Steps = f.Steps[:2] },
		"table row":           func(f *jdbctest.Fixture) { f.Tables["audit"] = append(f.Tables["audit"], `{"id":9,"what":"x"}`) },
		"statement text":      func(f *jdbctest.Fixture) { f.Transcript.Entries[1].SQL += " " },
		"bind value":          func(f *jdbctest.Fixture) { f.Transcript.Entries[1].Parameters = "$1 = 'other'" },
		"connection":          func(f *jdbctest.Fixture) { f.Transcript.Entries[3].Conn = 1 },
		"commit not rollback": func(f *jdbctest.Fixture) { f.Transcript.Entries[5].SQL = "COMMIT" },
		"begin protocol":      func(f *jdbctest.Fixture) { f.Transcript.Entries[0].Simple = false },
		"extra statement": func(f *jdbctest.Fixture) {
			f.Transcript.Entries = append(f.Transcript.Entries, jdbctest.Entry{Conn: 1, SQL: "SELECT 1"})
		},
		"missing begin": func(f *jdbctest.Fixture) { f.Transcript.Entries = f.Transcript.Entries[1:] },
	} {
		changed := read()
		change(changed)
		if diffs := jdbctest.Diff(read(), changed); len(diffs) == 0 {
			t.Errorf("a changed %s went unnoticed", name)
		}
	}
}
