// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
// to what real Spring Boot decided: testdata/conditions/boot-3.5.json
// was written by `jago witness` booting the recorder application.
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
	impl := map[string]wiring.CustomCondition{
		"org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration$PooledDataSourceCondition":                 jdbc.PooledDataSourceCondition,
		"org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration$EmbeddedDatabaseCondition":                 jdbc.EmbeddedDatabaseCondition,
		"org.springframework.boot.autoconfigure.sql.init.SqlInitializationAutoConfiguration$SqlInitializationModeCondition": jdbc.SqlInitializationModeCondition,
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

// TestDataSourceConfiguration checks that configuration the pack does
// not implement is refused by name, before any connection is made.
func TestDataSourceConfiguration(t *testing.T) {
	base := func(extra map[string]string) env {
		e := env{"spring.datasource.url": "jdbc:postgresql://localhost:5432/app", "spring.datasource.username": "app"}
		for k, v := range extra {
			e[k] = v
		}
		return e
	}
	for _, c := range []struct {
		name  string
		env   env
		wants string // "" for accepted
	}{
		{"minimal", base(nil), ""},
		{"camel case key", base(map[string]string{"spring.datasource.hikari.maximumPoolSize": "3"}), ""},
		{"no effect keys", base(map[string]string{"spring.datasource.hikari.minimum-idle": "1", "spring.datasource.hikari.max-lifetime": "60000"}), ""},
		{"url properties", env{"spring.datasource.url": "jdbc:postgresql://db/app?ApplicationName=svc&sslmode=disable&stringtype=unspecified", "spring.datasource.username": "app"}, ""},
		{"no url", env{"spring.datasource.username": "app"}, "spring.datasource.url is not set"},
		{"no user", env{"spring.datasource.url": "jdbc:postgresql://localhost/app"}, "spring.datasource.username is not set"},
		{"other database", env{"spring.datasource.url": "jdbc:mysql://localhost/app", "spring.datasource.username": "app"}, "only jdbc:postgresql: URLs"},
		{"several hosts", env{"spring.datasource.url": "jdbc:postgresql://a,b/app", "spring.datasource.username": "app"}, "several hosts"},
		{"rewrite batched inserts", env{"spring.datasource.url": "jdbc:postgresql://db/app?reWriteBatchedInserts=true", "spring.datasource.username": "app"}, "reWriteBatchedInserts=true is not supported"},
		{"unknown url property", env{"spring.datasource.url": "jdbc:postgresql://db/app?fancy=1", "spring.datasource.username": "app"}, `"fancy" is not supported`},
		{"other driver", base(map[string]string{"spring.datasource.driver-class-name": "com.mysql.cj.jdbc.Driver"}), "spring.datasource.driver-class-name=com.mysql.cj.jdbc.Driver"},
		{"other pool", base(map[string]string{"spring.datasource.type": "org.apache.tomcat.jdbc.pool.DataSource"}), "spring.datasource.type="},
		{"jndi", base(map[string]string{"spring.datasource.jndi-name": "java:comp/env/jdbc/app"}), "spring.datasource.jndi-name is not supported"},
		{"catalog", base(map[string]string{"spring.datasource.hikari.catalog": "x"}), "spring.datasource.hikari.catalog is not supported"},
		{"mbeans", base(map[string]string{"spring.datasource.hikari.register-mbeans": "true"}), "register-mbeans=true is not supported"},
		{"bad pool size", base(map[string]string{"spring.datasource.hikari.maximum-pool-size": "many"}), "is not a number"},
		{"timeout too small", base(map[string]string{"spring.datasource.hikari.connection-timeout": "100"}), "cannot be less than 250"},
		{"bad isolation", base(map[string]string{"spring.datasource.hikari.transaction-isolation": "TRANSACTION_NONE"}), "transaction-isolation=TRANSACTION_NONE is not supported"},
	} {
		ds, err := jdbc.NewDataSource(c.env)
		switch {
		case c.wants == "" && err != nil:
			t.Errorf("%s: refused: %v", c.name, err)
		case c.wants != "" && err == nil:
			t.Errorf("%s: accepted, want an error containing %q", c.name, c.wants)
		case c.wants != "" && !strings.Contains(err.Error(), c.wants):
			t.Errorf("%s: error %q does not contain %q", c.name, err, c.wants)
		}
		if ds != nil {
			ds.Close()
		}
	}
	// With a relaxed-binding view of the prefix, a key the pack has
	// never heard of is refused too.
	_, err := jdbc.NewDataSource(subEnv{base(map[string]string{"spring.datasource.hikari.brand-new-knob": "1"})})
	if err == nil || !strings.Contains(err.Error(), "spring.datasource.hikari.brand-new-knob is not supported") {
		t.Errorf("unknown key through Sub: got %v", err)
	}
	if _, err := jdbc.NewTemplateFromEnv(nil, env{"spring.jdbc.template.fetch-size": "100"}); err == nil ||
		!strings.Contains(err.Error(), "spring.jdbc.template.fetch-size is not supported") {
		t.Errorf("spring.jdbc.template.fetch-size: got %v", err)
	}
}

// subEnv adds rt/config's Sub to a map-backed environment.
type subEnv struct{ env }

func (s subEnv) Sub(prefix string) map[string]string {
	out := map[string]string{}
	for k, v := range s.env {
		if rest, ok := strings.CutPrefix(k, prefix+"."); ok {
			out[rest] = v
		}
	}
	return out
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
