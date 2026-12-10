// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command recorder regenerates the rt/config fixtures from real Spring
// Boot. For every fixtures/<case>/case.json it boots Spring on the
// case's inputs and writes fixtures/<case>/expected.json and
// command.txt. It never reads an existing expected.json.
//
//	go run ./rt/config/testdata/recorder -jar APP.jar -jago bin/jago -work DIR [case ...]
//
// See ../../README.md ("Re-recording").
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Case is the input half of a fixture (fixtures/<case>/case.json). The
// rt/config tests read the same file.
type Case struct {
	Description string   `json:"description"`
	Kind        string   `json:"kind"` // "direct" (default) or "witness"
	Args        []string `json:"args"`
	Environ     []string `json:"environ"`
	Unsupported string   `json:"unsupported"` // Spring accepts the inputs; rt/config must refuse, naming this
	// UnsupportedReads, with Unsupported, are the reads rt/config refuses
	// (a key, or "bind:<prefix>") while Load succeeds. Their answers are
	// replaced by {"unsupported": true}; the rest of the answer is kept.
	UnsupportedReads []string          `json:"unsupported_reads"`
	Defaults         map[string]string `json:"defaults"`
	Queries          []string          `json:"queries"`
	Subs             []string          `json:"subs"`
	ProfileExprs     []string          `json:"profile_exprs"`
}

// Witness-only artefacts: sources and keys that exist because the
// application is a running web server, and are not configuration.
var (
	witnessDroppedSources = map[string]bool{
		"server.ports": true, "Management Server": true,
		"servletConfigInitParams": true, "servletContextInitParams": true,
	}
	witnessDroppedKeys = map[string]bool{"local.server.port": true, "local.management.port": true}
)

func main() {
	fixtures := flag.String("fixtures", "rt/config/testdata/fixtures", "fixtures directory")
	jar := flag.String("jar", "", "Spring Boot application jar (its BOOT-INF/lib supplies Spring)")
	jago := flag.String("jago", "bin/jago", "built jago binary (for witness cases)")
	java := flag.String("java", "java", "java launcher (JDK 21 or later)")
	work := flag.String("work", "", "scratch directory (required; removed by the caller)")
	flag.Parse()
	if *jar == "" || *work == "" {
		fmt.Fprintln(os.Stderr, "usage: recorder -jar APP.jar -work DIR [-jago bin/jago] [-fixtures DIR] [case ...]")
		os.Exit(2)
	}
	if err := run(*fixtures, *jar, *jago, *java, *work, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "recorder:", err)
		os.Exit(1)
	}
}

func run(fixtures, jar, jago, java, work string, only []string) error {
	fixtures, _ = filepath.Abs(fixtures)
	jar, _ = filepath.Abs(jar)
	jago, _ = filepath.Abs(jago)
	work, _ = filepath.Abs(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	lib := filepath.Join(work, "lib")
	if err := extract(jar, "BOOT-INF/lib/", lib); err != nil {
		return err
	}
	entries, err := os.ReadDir(fixtures)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || (len(only) > 0 && !contains(only, e.Name())) {
			continue
		}
		dir := filepath.Join(fixtures, e.Name())
		var c Case
		data, err := os.ReadFile(filepath.Join(dir, "case.json"))
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
		var expected map[string]any
		var cmdline string
		switch c.Kind {
		case "", "direct":
			expected, cmdline, err = recordDirect(&c, dir, lib, java, work)
		case "witness":
			expected, cmdline, err = recordWitness(&c, dir, jar, jago, work)
		default:
			err = fmt.Errorf("unknown kind %q", c.Kind)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
		if c.Unsupported != "" && len(c.UnsupportedReads) > 0 {
			if _, failed := expected["error"]; failed {
				return fmt.Errorf("%s: marked unsupported, but Spring stops: %v", e.Name(), expected["error"])
			}
			refused := map[string]any{"unsupported": true}
			for _, r := range c.UnsupportedReads {
				if prefix, ok := strings.CutPrefix(r, "bind:"); ok {
					if subs, ok := expected["subs"].(map[string]any); ok {
						subs[prefix] = refused
					}
					continue
				}
				for _, section := range []string{"queries", "properties"} {
					if m, ok := expected[section].(map[string]any); ok {
						if _, ok := m[r]; ok {
							m[r] = refused
						}
					}
				}
			}
		} else if c.Unsupported != "" {
			// Spring accepts these inputs and rt/config refuses them, so the
			// tests replay none of the answer. Keep only that Spring accepted
			// them: its values can be random (even the profile names) or hold
			// machine paths.
			if _, failed := expected["error"]; failed {
				return fmt.Errorf("%s: marked unsupported, but Spring stops: %v", e.Name(), expected["error"])
			}
			expected = map[string]any{"spring_accepted": true}
		}
		out, err := json.MarshalIndent(expected, "", " ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "expected.json"), append(out, '\n'), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "command.txt"), []byte(cmdline), 0o644); err != nil {
			return err
		}
		fmt.Println("recorded", e.Name())
	}
	return nil
}

func recordDirect(c *Case, dir, lib, java, work string) (map[string]any, string, error) {
	var in strings.Builder
	line := func(f ...string) error {
		for _, s := range f {
			if strings.ContainsAny(s, "\t\n") {
				return fmt.Errorf("a tab or newline in %q cannot be passed to the recorder", s)
			}
		}
		in.WriteString(strings.Join(f, "\t") + "\n")
		return nil
	}
	for _, a := range c.Args {
		if err := line("arg", a); err != nil {
			return nil, "", err
		}
	}
	keys := make([]string, 0, len(c.Defaults))
	for k := range c.Defaults {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := line("default", k, c.Defaults[k]); err != nil {
			return nil, "", err
		}
	}
	for _, q := range c.Queries {
		if err := line("query", q); err != nil {
			return nil, "", err
		}
	}
	for _, s := range c.Subs {
		if err := line("sub", s); err != nil {
			return nil, "", err
		}
	}
	for _, p := range c.ProfileExprs {
		if err := line("profile", p); err != nil {
			return nil, "", err
		}
	}
	scratch := filepath.Join(work, "direct")
	os.RemoveAll(scratch)
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return nil, "", err
	}
	inFile := filepath.Join(scratch, "input.txt")
	outFile := filepath.Join(scratch, "output.json")
	if err := os.WriteFile(inFile, []byte(in.String()), 0o644); err != nil {
		return nil, "", err
	}
	cwd := filepath.Join(dir, "work")
	if _, err := os.Stat(cwd); err != nil {
		cwd = filepath.Join(scratch, "empty-cwd")
		os.MkdirAll(cwd, 0o755)
	}
	cp := filepath.Join(dir, "classpath")
	if _, err := os.Stat(cp); err != nil {
		cp = filepath.Join(scratch, "empty-classpath")
		os.MkdirAll(cp, 0o755)
	}
	recorderJava, _ := filepath.Abs("rt/config/testdata/recorder/Recorder.java")
	args := []string{"-cp", cp + string(os.PathListSeparator) + filepath.Join(lib, "*"), recorderJava, inFile, outFile}
	cmd := exec.Command(java, args...)
	cmd.Dir = cwd
	cmd.Env = append([]string{}, c.Environ...)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("java: %w\n%s", err, tail(log.String()))
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		return nil, "", fmt.Errorf("the recorder wrote nothing:\n%s", tail(log.String()))
	}
	var expected map[string]any
	if err := json.Unmarshal(data, &expected); err != nil {
		return nil, "", err
	}
	// The command as it can be re-run by hand: inputs are relative to the
	// fixture directory, Spring is the BOOT-INF/lib of the petclinic jar.
	var cmdline strings.Builder
	fmt.Fprintf(&cmdline, "# working directory: <fixture>/work (empty if there is no work/)\n")
	fmt.Fprintf(&cmdline, "# classpath:         <fixture>/classpath (empty if there is no classpath/)\n")
	fmt.Fprintf(&cmdline, "# process environment is exactly the environ list in case.json\n")
	fmt.Fprintf(&cmdline, "env -i %s java -cp '<fixture>/classpath:<BOOT-INF/lib>/*' rt/config/testdata/recorder/Recorder.java <input.txt> <output.json>\n", shellList(c.Environ))
	fmt.Fprintf(&cmdline, "# input.txt, one directive per line:\n%s", in.String())
	return expected, cmdline.String(), nil
}

func recordWitness(c *Case, dir, jar, jago, work string) (map[string]any, string, error) {
	// The packaged resources the Go tests give rt/config must be the jar's.
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return nil, "", err
	}
	defer zr.Close()
	for _, f := range zr.File {
		rel, ok := strings.CutPrefix(f.Name, "BOOT-INF/classes/")
		if !ok || f.FileInfo().IsDir() || !strings.HasPrefix(rel, "application") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, "", err
		}
		want, _ := io.ReadAll(rc)
		rc.Close()
		have, err := os.ReadFile(filepath.Join(dir, "classpath", rel))
		if err != nil || !bytes.Equal(have, want) {
			return nil, "", fmt.Errorf("classpath/%s does not match %s in the jar", rel, f.Name)
		}
	}
	app := filepath.Join(work, "witness-"+filepath.Base(dir))
	os.RemoveAll(app)
	if err := os.MkdirAll(app, 0o755); err != nil {
		return nil, "", err
	}
	if _, err := os.Stat(filepath.Join(dir, "work")); err == nil {
		if err := exec.Command("cp", "-R", filepath.Join(dir, "work")+"/.", app).Run(); err != nil {
			return nil, "", err
		}
	}
	facts := filepath.Join(work, "facts-"+filepath.Base(dir)+".json")
	args := append([]string{"witness", "-work", app, "-o", facts, jar}, c.Args...)
	cmd := exec.Command(jago, args...)
	cmd.Env = append([]string{}, c.Environ...)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("jago witness: %w\n%s", err, tail(log.String()))
	}
	data, err := os.ReadFile(facts)
	if err != nil {
		return nil, "", err
	}
	var raw struct {
		Profiles   []string          `json:"active_profiles"`
		Sources    []string          `json:"property_sources"`
		Properties map[string]string `json:"properties"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, "", err
	}
	var sources []string
	for _, s := range raw.Sources {
		if !witnessDroppedSources[s] {
			sources = append(sources, s)
		}
	}
	props := map[string]any{}
	for k, v := range raw.Properties {
		if witnessDroppedKeys[k] {
			continue
		}
		switch {
		case k == "spring.application.pid":
			v = "<pid>"
		case v == "!unresolvable":
			props[k] = map[string]any{"error": "unresolvable"}
			continue
		}
		props[k] = map[string]any{"found": true, "value": v}
	}
	if raw.Profiles == nil {
		raw.Profiles = []string{}
	}
	expected := map[string]any{"active_profiles": raw.Profiles, "property_sources": sources, "properties": props}
	cmdline := fmt.Sprintf("# working directory of the application: a copy of <fixture>/work\n"+
		"# the extra fields of the witness facts (beans, mappings, ...) are dropped; so are the\n"+
		"# sources and keys that exist only because the application serves HTTP\n"+
		"env -i %s bin/jago witness -work <copy of work/> -o <facts.json> %s %s\n",
		shellList(c.Environ), "<spring-petclinic jar>", shellList(c.Args))
	return expected, cmdline, nil
}

func extract(jar, prefix, dst string) error {
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return err
	}
	defer zr.Close()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, f := range zr.File {
		rel, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || f.FileInfo().IsDir() || strings.Contains(rel, "/") {
			continue
		}
		out := filepath.Join(dst, rel)
		if st, err := os.Stat(out); err == nil && st.Size() == int64(f.UncompressedSize64) {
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
		if err := os.WriteFile(out, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func shellList(items []string) string {
	var q []string
	for _, s := range items {
		q = append(q, "'"+strings.ReplaceAll(s, "'", `'\''`)+"'")
	}
	return strings.Join(q, " ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func tail(s string) string {
	if len(s) > 3000 {
		return s[len(s)-3000:]
	}
	return s
}
