// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// The configuration audit: every property Spring Boot binds under the
// prefixes the packs read, every HikariConfig property (under
// spring.datasource.hikari) and every pgjdbc driver property (in the
// JDBC URL or under spring.datasource.hikari.data-source-properties) is
// in exactly one of three classes in testdata/config/audit.yaml:
//
//   - honoured: implemented, with the fixtures that show it;
//   - harmless: accepted with no effect a service or the database can
//     observe, with the reason;
//   - refused: an error naming the key when it is set (accepts lists
//     the values that are accepted because they are the pack's own
//     behaviour).
//
// The lists come from the libraries themselves
// (testdata/config/boot-<line>.json, written by
// testdata/config/extract from spring-configuration-metadata.json,
// HikariConfig's setters and PGProperty), so a property a new library
// version adds fails this test until it is classified. The class is
// then held to the code: the constructor that reads the key accepts an
// honoured or harmless key and refuses a refused one by name.

type auditEntry struct {
	Honoured []string `yaml:"honoured"`
	Harmless *string  `yaml:"harmless"`
	Refused  *string  `yaml:"refused"`
	// Accepts are values a refused key may still take.
	Accepts []string `yaml:"accepts"`
	// Value is the value set when the key is tried; without it one is
	// chosen from the property's type.
	Value string `yaml:"value"`
	// Lines limits the entry to some Boot lines ("3.5", "4.2").
	Lines []string `yaml:"lines"`
}

type auditFile struct {
	// Groups classify every property under a prefix.
	Groups map[string]*auditEntry `yaml:"groups"`
	Spring map[string]*auditEntry `yaml:"spring"`
	PgJDBC map[string]*auditEntry `yaml:"pgjdbc"`
}

type extracted struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Default string `json:"default"`
}

type extraction struct {
	Boot   string      `json:"boot"`
	Spring []extracted `json:"spring"`
	Hikari []extracted `json:"hikari"`
	PgJDBC []extracted `json:"pgjdbc"`
}

// dashed is Spring Boot's DataObjectPropertyName.toDashedForm for a
// JavaBean property name.
func dashed(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r - 'A' + 'a')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// sample is a value of the property's type to set it to.
func sample(e *auditEntry, p extracted) string {
	if e.Value != "" {
		return e.Value
	}
	switch p.Type {
	case "java.lang.Boolean", "boolean":
		if p.Default == "true" {
			return "false"
		}
		return "true"
	case "java.lang.Integer", "java.lang.Long", "int", "long", "java.lang.Short", "short":
		return "7"
	case "java.time.Duration":
		return "7s"
	}
	return "x"
}

// build constructs what reads the key, with the key set.
func build(key, value string, environ ...string) error {
	env := jdbctest.Env{"spring.datasource.url": "jdbc:postgresql://localhost:5432/app", "spring.datasource.username": "app",
		"spring.jpa.open-in-view": "false"}
	env[key] = value
	loaded := env.Load(environ...)
	switch {
	case strings.HasPrefix(key, "spring.datasource."):
		_, err := jdbc.NewDataSource(loaded)
		return err
	case strings.HasPrefix(key, "spring.jdbc."):
		_, err := jdbc.NewTemplateFromEnv(nil, loaded)
		return err
	case strings.HasPrefix(key, "spring.transaction."), strings.HasPrefix(key, "spring.dao."):
		_, err := jdbc.NewTransactionManager(nil, loaded)
		return err
	case strings.HasPrefix(key, "spring.sql.init."):
		_, err := jdbc.NewSqlInitializer(nil, loaded)
		return err
	case strings.HasPrefix(key, "spring.jpa."):
		_, err := jdbc.NewJpaTransactionManager(nil, loaded)
		return err
	}
	return nil
}

// buildDriver opens nothing: it reads the driver properties of a URL.
func buildDriver(name, value string) error {
	env := jdbctest.Env{"spring.datasource.url": "jdbc:postgresql://localhost:5432/app?" + name + "=" + value,
		"spring.datasource.username": "app"}
	_, err := jdbc.NewDataSource(env.Load())
	return err
}

func fixtureExists(t *testing.T, name, line string) bool {
	t.Helper()
	pack, rest, ok := strings.Cut(name, "/")
	if !ok {
		return false
	}
	_, err := os.Stat(filepath.Join(jdbctest.FixtureDir(pack, line), rest+".json"))
	return err == nil
}

func TestConfigurationAudit(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "config", "audit.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var audit auditFile
	if err := yaml.Unmarshal(data, &audit); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, line := range []string{"3.5", "4.2"} {
		data, err := os.ReadFile(filepath.Join("testdata", "config", "boot-"+line+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var ex extraction
		if err := json.Unmarshal(data, &ex); err != nil {
			t.Fatal(err)
		}
		props := map[string]extracted{}
		for _, p := range ex.Spring {
			props[p.Name] = p
		}
		for _, h := range ex.Hikari {
			name := "spring.datasource.hikari." + dashed(h.Name)
			if _, ok := props[name]; !ok {
				props[name] = extracted{Name: name, Type: h.Type}
			}
		}
		counts := map[string]int{}
		check := func(kind, name string, e *auditEntry, p extracted, try func(string) error) {
			used[kind+" "+name] = true
			classes := 0
			if len(e.Honoured) > 0 {
				classes++
			}
			if e.Harmless != nil {
				classes++
			}
			if e.Refused != nil {
				classes++
			}
			if classes != 1 {
				t.Errorf("%s %s: in %d classes, want exactly one", kind, name, classes)
				return
			}
			switch {
			case len(e.Honoured) > 0:
				counts["honoured"]++
				for _, f := range e.Honoured {
					if !fixtureExists(t, f, line) {
						t.Errorf("%s %s: honoured by %s, which has no fixture on Boot %s", kind, name, f, line)
					}
				}
				if err := try(sample(e, p)); err != nil {
					t.Errorf("%s %s (honoured) is refused on Boot %s: %v", kind, name, line, err)
				}
			case e.Harmless != nil:
				counts["harmless"]++
				if strings.TrimSpace(*e.Harmless) == "" {
					t.Errorf("%s %s: harmless without a reason", kind, name)
				}
				if err := try(sample(e, p)); err != nil {
					t.Errorf("%s %s (harmless) is refused on Boot %s: %v", kind, name, line, err)
				}
			default:
				counts["refused"]++
				err := try(sample(e, p))
				leaf := name[strings.LastIndex(name, ".")+1:]
				switch {
				case err == nil:
					t.Errorf("%s %s (refused) is accepted on Boot %s with the value %q", kind, name, line, sample(e, p))
				case !strings.Contains(err.Error(), leaf) && !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(leaf)):
					t.Errorf("%s %s (refused): the error does not name it: %v", kind, name, err)
				}
				for _, v := range e.Accepts {
					if err := try(v); err != nil {
						t.Errorf("%s %s=%s (accepted value) is refused on Boot %s: %v", kind, name, v, line, err)
					}
				}
			}
		}
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			e := audit.Spring[name]
			for prefix, g := range audit.Groups {
				if strings.HasPrefix(name, prefix+".") {
					if e != nil {
						t.Errorf("%s is classified both alone and by the group %s", name, prefix)
					}
					e = g
					used["group "+prefix] = true
				}
			}
			if e == nil {
				t.Errorf("Boot %s binds %s, which the audit does not classify", line, name)
				continue
			}
			p := props[name]
			if strings.HasPrefix(p.Type, "java.util.Map") || p.Type == "java.util.Properties" {
				// The map itself: its entries are audited where they
				// go (data-source-properties: the driver's).
				used["spring "+name] = true
				counts["map"]++
				continue
			}
			check("spring", name, e, p, func(v string) error { return build(name, v) })
		}
		for _, p := range ex.PgJDBC {
			e := audit.PgJDBC[p.Name]
			if e == nil {
				t.Errorf("pgjdbc on Boot %s has the property %s, which the audit does not classify", line, p.Name)
				continue
			}
			check("pgjdbc", p.Name, e, p, func(v string) error { return buildDriver(p.Name, v) })
			// Relaxed binding from an environment variable lower-cases
			// a data-source-properties key; pgjdbc matches its
			// properties exactly and ignores the lower-cased name. The
			// pack refuses it by name instead.
			if lower := strings.ToLower(p.Name); lower != p.Name {
				if err := buildDriver(lower, sample(e, p)); err == nil || !strings.Contains(err.Error(), lower) {
					t.Errorf("pgjdbc %s spelled %s: want a refusal naming it, got %v", p.Name, lower, err)
				}
			}
		}
		t.Logf("Boot %s: %d honoured, %d harmless, %d refused, %d map-valued", line, counts["honoured"], counts["harmless"],
			counts["refused"], counts["map"])
	}
	for name, e := range audit.Spring {
		if !used["spring "+name] && len(e.Lines) == 0 {
			t.Errorf("the audit classifies %s, which neither Boot line binds", name)
		}
	}
	for prefix := range audit.Groups {
		if !used["group "+prefix] {
			t.Errorf("the audit's group %s matches no property", prefix)
		}
	}
	for name := range audit.PgJDBC {
		if !used["pgjdbc "+name] {
			t.Errorf("the audit classifies the pgjdbc property %s, which neither driver has", name)
		}
	}
}

// TestDataSourcePropertiesFromEnvironment: a data-source-properties
// entry set by an environment variable reaches the pack under the name
// relaxed binding gives it, and a lower-cased pgjdbc name is refused by
// name rather than ignored as pgjdbc would.
func TestDataSourcePropertiesFromEnvironment(t *testing.T) {
	env := jdbctest.Env{"spring.datasource.url": "jdbc:postgresql://localhost:5432/app", "spring.datasource.username": "app"}
	_, err := jdbc.NewDataSource(env.Load("SPRING_DATASOURCE_HIKARI_DATASOURCEPROPERTIES_PREPARETHRESHOLD=1"))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "preparethreshold") {
		t.Errorf("an environment variable for data-source-properties.prepareThreshold: want a refusal naming it, got %v", err)
	}
}
