// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command driver records the rt/jdbc and rt/tx fixtures from real
// Spring. It builds the recorder application (..), starts a PostgreSQL
// in Docker, and for every scenario the recorder lists: resets the
// tables, has Spring run the scenario, then reads the server's
// statement log and the final table contents. One fixture file is
// written per scenario, under rt/<pack>/testdata/fixtures/boot-<line>/.
// It never reads an existing fixture.
//
//	GOWORK=off go run ./rt/jdbc/testdata/recorder/driver [-boot VERSION] [-variant jpa] [scenario ...]
//
// -variant jpa records the txjpa/ scenarios from the recorder that has
// JPA on its class path (rt/tx/testdata/jpa-recorder) into
// rt/tx/testdata/fixtures-jpa/boot-<line>/.
//
// See rt/jdbc/README.md ("Re-recording").
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
)

func main() {
	boot := flag.String("boot", "", "Spring Boot version to record (default: gradle.properties)")
	java := flag.String("java", "java", "java launcher (JDK 21 or later)")
	gradle := flag.String("gradle", "gradle", "gradle launcher")
	variant := flag.String("variant", "", "\"jpa\": the recorder with JpaTransactionManager")
	flag.Parse()
	if *variant != "" && *variant != "jpa" {
		fmt.Fprintln(os.Stderr, "driver: unknown variant", *variant)
		os.Exit(2)
	}
	if err := run(*boot, *java, *gradle, *variant, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "driver:", err)
		os.Exit(1)
	}
}

// answerTimeout bounds the wait for each line the recorder prints.
const answerTimeout = 20 * time.Minute

func run(boot, java, gradle, variant string, only []string) error {
	ctx := context.Background()
	testdata := harness.TestdataDir()
	project := filepath.Join(testdata, "recorder")
	packs := []string{"jdbc", "tx"}
	recorderName := "recorder"
	var extraArgs []string
	if variant == "jpa" {
		project = filepath.Join(filepath.Dir(filepath.Dir(testdata)), "tx", "testdata", "jpa-recorder")
		packs = []string{"txjpa"}
		recorderName = "jpa-recorder"
		extraArgs = []string{"--spring.jpa.hibernate.ddl-auto=none", "--spring.jpa.open-in-view=false"}
		harness.ExtraLabels = append(harness.ExtraLabels, "jago-jdbc-jpa")
	}

	// Build and work files live under the scratch root, not in the
	// repository.
	// JAGO_JDBC_SCRATCH names the root outright: scratch-root falls
	// back to another disk when it cannot check the external one in
	// time, which a loaded machine can cause mid-run.
	rootOut, err := []byte(os.Getenv("JAGO_JDBC_SCRATCH")), error(nil)
	if len(rootOut) == 0 {
		rootOut, err = exec.Command("scratch-root").Output()
	}
	if err != nil {
		return fmt.Errorf("scratch-root: %w", err)
	}
	scratch := filepath.Join(strings.TrimSpace(string(rootOut)), "jago-jdbc-build")
	buildDir := filepath.Join(scratch, recorderName)
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return err
	}
	gradleArgs := []string{"-q", "--no-daemon", "-p", project, "-PrecorderBuildDir=" + buildDir,
		"--project-cache-dir", filepath.Join(scratch, "gradle-cache-"+recorderName)}
	if boot != "" {
		gradleArgs = append(gradleArgs, "-PspringBootVersion="+boot)
	}
	fmt.Fprintln(os.Stderr, "driver: building the recorder")
	build := exec.Command(gradle, append(gradleArgs, "bootJar", "recordedVersions")...)
	// A Gradle cache of the recorder's own, inside the scratch
	// directory, removed with it.
	build.Env = append(os.Environ(), "GRADLE_USER_HOME="+filepath.Join(scratch, "gradle-home"))
	build.Stderr = os.Stderr
	out, err := build.Output()
	if err != nil {
		return fmt.Errorf("gradle bootJar: %w", err)
	}
	versions := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "@@version" {
			versions[f[1]] = f[2]
		}
	}
	bootVersion := versions["spring-boot"]
	if bootVersion == "" {
		return fmt.Errorf("gradle did not report the Spring Boot version")
	}
	parts := strings.Split(bootVersion, ".")
	line := parts[0] + "." + parts[1]

	fmt.Fprintln(os.Stderr, "driver: starting PostgreSQL")
	pg, err := harness.StartPostgres(ctx)
	if err != nil {
		return err
	}
	defer pg.Close()
	serverVersion, err := serverVersion(ctx, pg)
	if err != nil {
		return err
	}

	props, err := os.ReadFile(filepath.Join(testdata, "datasource.properties"))
	if err != nil {
		return err
	}
	args := []string{"-Duser.timezone=" + harness.Zone, "-jar", filepath.Join(buildDir, "libs", "recorder.jar"),
		"--spring.datasource.url=" + pg.JDBCURL(),
		"--spring.datasource.username=" + pg.User,
		"--spring.datasource.password=" + pg.Password,
	}
	for _, l := range strings.Split(string(props), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			args = append(args, "--"+l)
		}
	}
	args = append(args, extraArgs...)
	cmd := exec.Command(java, args...)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		io.WriteString(stdin, "quit\n")
		stdin.Close()
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			cmd.Process.Kill()
		}
	}()

	// Lines that are not part of the protocol (Spring's own logging)
	// go to stderr.
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "@@") {
				lines <- sc.Text()
			} else {
				fmt.Fprintln(os.Stderr, "recorder:", sc.Text())
			}
		}
		close(lines)
	}()
	next := func() (string, error) {
		select {
		case l, ok := <-lines:
			if !ok {
				return "", fmt.Errorf("the recorder exited")
			}
			return l, nil
		case <-time.After(answerTimeout):
			// Generous: a loaded machine starts Spring slowly.
			return "", fmt.Errorf("the recorder did not answer in %v", answerTimeout)
		}
	}

	var scenarios []string
	for {
		l, err := next()
		if err != nil {
			return err
		}
		if name, ok := strings.CutPrefix(l, "@@scenario "); ok {
			scenarios = append(scenarios, name)
		}
		if l == "@@listed" {
			break
		}
	}
	selected := scenarios
	if len(only) > 0 {
		known := map[string]bool{}
		for _, s := range scenarios {
			known[s] = true
		}
		for _, s := range only {
			if !known[s] {
				return fmt.Errorf("the recorder has no scenario %q", s)
			}
		}
		selected = only
	}

	work, err := os.MkdirTemp(scratch, "record-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	written := map[string]bool{}
	for _, name := range selected {
		if err := pg.Reset(ctx); err != nil {
			return err
		}
		// The recorder puts its pool in the state it starts every
		// scenario in, before the log for the scenario begins.
		fmt.Fprintf(stdin, "reset\n")
		if l, err := next(); err != nil {
			return fmt.Errorf("%s: reset: %w", name, err)
		} else if l != "@@reset" {
			return fmt.Errorf("%s: reset: recorder said %q", name, l)
		}
		if err := pg.Begin(ctx); err != nil {
			return err
		}
		stepsFile := filepath.Join(work, "steps.json")
		fmt.Fprintf(stdin, "run %s %s\n", name, stepsFile)
		l, err := next()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if l != "@@done "+name {
			return fmt.Errorf("%s: recorder said %q", name, l)
		}
		transcript, err := pg.End(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		tables, err := pg.Dump(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		data, err := os.ReadFile(stepsFile)
		if err != nil {
			return err
		}
		fixture := &harness.Fixture{}
		if err := json.Unmarshal(data, fixture); err != nil {
			return fmt.Errorf("%s: steps: %w", name, err)
		}
		fixture.Tables = tables
		fixture.Transcript = transcript
		path, err := harness.FixturePath(name, line)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		enc, err := json.MarshalIndent(fixture, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, append(enc, '\n'), 0o644); err != nil {
			return err
		}
		written[path] = true
		fmt.Fprintf(os.Stderr, "driver: recorded %s (%d steps, %d statements)\n", name, len(fixture.Steps), len(transcript.Entries))
	}

	// A full run owns the fixture directories: a fixture whose scenario
	// no longer exists is removed, and the provenance file is rewritten.
	if len(only) == 0 {
		for _, pack := range packs {
			dir := harness.FixtureDir(pack, line)
			entries, err := os.ReadDir(dir)
			if err != nil {
				return err
			}
			var names []string
			for _, e := range entries {
				p := filepath.Join(dir, e.Name())
				if strings.HasSuffix(e.Name(), ".json") && !written[p] {
					if err := os.Remove(p); err != nil {
						return err
					}
				} else if strings.HasSuffix(e.Name(), ".json") {
					names = append(names, strings.TrimSuffix(e.Name(), ".json"))
				}
			}
			sort.Strings(names)
			var b strings.Builder
			fmt.Fprintf(&b, "Recorded from real Spring by rt/jdbc/testdata/recorder. Do not edit; re-record.\n\n")
			command := "GOWORK=off go run ./rt/jdbc/testdata/recorder/driver -boot " + bootVersion
			if variant != "" {
				command += " -variant " + variant
			}
			fmt.Fprintf(&b, "command: %s\n", command)
			var libs []string
			for k := range versions {
				libs = append(libs, k)
			}
			sort.Strings(libs)
			for _, k := range libs {
				fmt.Fprintf(&b, "%s: %s\n", k, versions[k])
			}
			fmt.Fprintf(&b, "postgresql server: %s (%s)\n", serverVersion, harness.Image)
			fmt.Fprintf(&b, "jvm default time zone: %s\n", harness.Zone)
			fmt.Fprintf(&b, "scenarios: %d\n", len(names))
			for _, n := range names {
				fmt.Fprintf(&b, "  %s/%s\n", pack, n)
			}
			if err := os.WriteFile(filepath.Join(dir, "RECORDED.txt"), []byte(b.String()), 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	// A run of named scenarios adds them to the provenance file's list
	// and says which were recorded alone, with what command.
	for _, pack := range packs {
		path := filepath.Join(harness.FixtureDir(pack, line), "RECORDED.txt")
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("recording named scenarios needs a provenance file from a full run: %w", err)
		}
		var head, list, tail []string
		section := 0
		for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			switch {
			case section == 0 && strings.HasPrefix(l, "scenarios: "):
				section = 1
			case section == 1 && strings.HasPrefix(l, "  "):
				list = append(list, l)
			case section == 0:
				head = append(head, l)
			default:
				section = 2
				tail = append(tail, l)
			}
		}
		var recorded []string
		for p := range written {
			if filepath.Dir(p) == harness.FixtureDir(pack, line) {
				name := pack + "/" + strings.TrimSuffix(filepath.Base(p), ".json")
				recorded = append(recorded, name)
				if !slices.Contains(list, "  "+name) {
					list = append(list, "  "+name)
				}
			}
		}
		if len(recorded) == 0 {
			continue
		}
		sort.Strings(list)
		sort.Strings(recorded)
		command := "GOWORK=off go run ./rt/jdbc/testdata/recorder/driver -boot " + bootVersion
		if variant != "" {
			command += " -variant " + variant
		}
		tail = append(tail, "recorded alone: "+command+" "+strings.Join(recorded, " "))
		out := append(head, fmt.Sprintf("scenarios: %d", len(list)))
		out = append(out, list...)
		out = append(out, tail...)
		if err := os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func serverVersion(ctx context.Context, pg *harness.Postgres) (string, error) {
	peer, err := pg.NewPeer(ctx)
	if err != nil {
		return "", err
	}
	defer peer.Close()
	rows, err := peer.Query(ctx, "SHOW server_version")
	if err != nil {
		return "", err
	}
	return rows[0], nil
}
