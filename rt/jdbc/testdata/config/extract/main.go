// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command extract lists every configuration property a Spring Boot line
// binds under the prefixes rt/jdbc and rt/tx read, every HikariConfig
// property and every pgjdbc driver property, from the jars themselves:
// spring-configuration-metadata.json in each jar on the recorders' class
// path, and HikariConfig's and PGProperty's own lists (ListProperties.java).
// It writes rt/jdbc/testdata/config/boot-<line>.json, which the
// configuration audit test (rt/jdbc/audit_test.go) holds the pack to.
//
//	GOWORK=off go run ./rt/jdbc/testdata/config/extract -boot 3.5.16
package main

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
)

var prefixes = []string{"spring.datasource.", "spring.jdbc.", "spring.transaction.", "spring.sql.init.", "spring.dao.", "spring.jpa."}

type property struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Default string `json:"default,omitempty"`
	Source  string `json:"source,omitempty"`
}

type extraction struct {
	Boot    string     `json:"boot"`
	Spring  []property `json:"spring"`
	Hikari  []property `json:"hikari"`
	PgJDBC  []property `json:"pgjdbc"`
	Command string     `json:"command"`
}

func main() {
	boot := flag.String("boot", "3.5.16", "Spring Boot version")
	java := flag.String("java", "java", "java launcher (JDK 21)")
	flag.Parse()
	if err := run(*boot, *java); err != nil {
		fmt.Fprintln(os.Stderr, "extract:", err)
		os.Exit(1)
	}
}

func classpath(project, boot, scratch string) ([]string, error) {
	cmd := exec.Command("gradle", "-q", "--no-daemon", "-p", project, "-PspringBootVersion="+boot,
		"-PrecorderBuildDir="+filepath.Join(scratch, "extract-"+filepath.Base(project)+"-"+boot),
		"--project-cache-dir", filepath.Join(scratch, "gradle-cache-extract-"+filepath.Base(project)+"-"+boot), "probeClasspath")
	cmd.Env = append(os.Environ(), "GRADLE_USER_HOME="+filepath.Join(scratch, "gradle-home"))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gradle probeClasspath in %s: %w", project, err)
	}
	var jars []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		if jar, ok := strings.CutPrefix(sc.Text(), "@@classpath "); ok {
			jars = append(jars, jar)
		}
	}
	return jars, nil
}

func run(boot, java string) error {
	// JAGO_JDBC_SCRATCH names the root outright: scratch-root falls
	// back to another disk when it cannot check the external one in
	// time, which a loaded machine can cause mid-run.
	rootOut, err := []byte(os.Getenv("JAGO_JDBC_SCRATCH")), error(nil)
	if len(rootOut) == 0 {
		rootOut, err = exec.Command("scratch-root").Output()
	}
	if err != nil {
		return err
	}
	scratch := filepath.Join(strings.TrimSpace(string(rootOut)), "jago-jdbc-build")
	testdata := harness.TestdataDir()
	projects := []string{filepath.Join(testdata, "recorder"),
		filepath.Join(filepath.Dir(filepath.Dir(testdata)), "tx", "testdata", "jpa-recorder")}
	seen := map[string]bool{}
	var jars []string
	for _, p := range projects {
		js, err := classpath(p, boot, scratch)
		if err != nil {
			return err
		}
		for _, j := range js {
			if !seen[j] {
				seen[j] = true
				jars = append(jars, j)
			}
		}
	}
	ex := &extraction{Boot: boot, Command: "GOWORK=off go run ./rt/jdbc/testdata/config/extract -boot " + boot}
	spring := map[string]property{}
	for _, jar := range jars {
		if !strings.HasSuffix(jar, ".jar") {
			continue
		}
		zr, err := zip.OpenReader(jar)
		if err != nil {
			return err
		}
		for _, f := range zr.File {
			if f.Name != "META-INF/spring-configuration-metadata.json" {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			var meta struct {
				Properties []struct {
					Name         string `json:"name"`
					Type         string `json:"type"`
					DefaultValue any    `json:"defaultValue"`
					SourceType   string `json:"sourceType"`
				} `json:"properties"`
			}
			if err := json.Unmarshal(data, &meta); err != nil {
				return fmt.Errorf("%s: %w", jar, err)
			}
			for _, p := range meta.Properties {
				for _, pre := range prefixes {
					if strings.HasPrefix(p.Name, pre) {
						def := ""
						if p.DefaultValue != nil {
							def = fmt.Sprint(p.DefaultValue)
						}
						spring[p.Name] = property{Name: p.Name, Type: p.Type, Default: def, Source: filepath.Base(jar)}
					}
				}
			}
		}
		zr.Close()
	}
	for _, p := range spring {
		ex.Spring = append(ex.Spring, p)
	}
	sort.Slice(ex.Spring, func(i, j int) bool { return ex.Spring[i].Name < ex.Spring[j].Name })

	cmd := exec.Command(java, "-cp", strings.Join(jars, string(os.PathListSeparator)),
		filepath.Join(testdata, "config", "ListProperties.java"))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("ListProperties: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if rest, ok := strings.CutPrefix(line, "@@pg "); ok {
			name, def, _ := strings.Cut(rest, "\t")
			ex.PgJDBC = append(ex.PgJDBC, property{Name: name, Default: def})
		}
		if rest, ok := strings.CutPrefix(line, "@@hikari "); ok {
			name, typ, _ := strings.Cut(rest, "\t")
			ex.Hikari = append(ex.Hikari, property{Name: name, Type: typ})
		}
	}
	sort.Slice(ex.PgJDBC, func(i, j int) bool { return ex.PgJDBC[i].Name < ex.PgJDBC[j].Name })
	sort.Slice(ex.Hikari, func(i, j int) bool { return ex.Hikari[i].Name < ex.Hikari[j].Name })
	parts := strings.Split(boot, ".")
	path := filepath.Join(testdata, "config", "boot-"+parts[0]+"."+parts[1]+".json")
	data, err := json.MarshalIndent(ex, "", " ")
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "extract: %d Spring properties, %d HikariConfig, %d pgjdbc -> %s\n", len(ex.Spring), len(ex.Hikari), len(ex.PgJDBC), path)
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
