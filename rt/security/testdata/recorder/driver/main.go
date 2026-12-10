// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command driver records the fixtures rt/security is held to. It builds
// the recorder application (a real Spring Boot service with Spring
// Security) for one Spring Boot version, boots it once per
// configuration (a Spring profile, named by a request-list file), sends
// the committed requests and writes what came back. It also runs the
// real password encoders over the committed inputs. It never edits a
// recording.
//
//	GOWORK=off go run ./rt/security/testdata/recorder/driver -boot 3.5.16
//
// rt/security/README.md has the commands for each Boot line.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/security/sectest"
)

type args struct {
	boot     string
	dir      string // rt/security/testdata
	profiles string
	scratch  string
	javaHome string
	since    string
}

func main() {
	a := &args{}
	flag.StringVar(&a.boot, "boot", "", "Spring Boot version to record from (for example 3.5.16)")
	flag.StringVar(&a.dir, "dir", "rt/security/testdata", "rt/security testdata directory")
	flag.StringVar(&a.profiles, "profiles", "", "record only these configurations (comma-separated)")
	flag.StringVar(&a.scratch, "scratch", "", "build and log directory (default: <scratch-root>/jago-security-rec)")
	flag.StringVar(&a.since, "since", "", "resume: keep configurations whose fixture was written after this RFC 3339 time")
	flag.StringVar(&a.javaHome, "java-home", "", "JDK to build and run with (default: /usr/libexec/java_home -v 21)")
	flag.Parse()
	if a.boot == "" {
		fmt.Fprintln(os.Stderr, "driver: -boot is required")
		os.Exit(2)
	}
	if err := run(a); err != nil {
		fmt.Fprintln(os.Stderr, "driver:", err)
		os.Exit(1)
	}
}

func output(name string, arg ...string) (string, error) {
	out, err := exec.Command(name, arg...).Output()
	return strings.TrimSpace(string(out)), err
}

func run(a *args) error {
	parts := strings.Split(a.boot, ".")
	if len(parts) < 2 {
		return fmt.Errorf("-boot %q is not a version", a.boot)
	}
	major, line := parts[0], parts[0]+"."+parts[1]
	if a.scratch == "" {
		root, err := output("scratch-root")
		if err != nil {
			return fmt.Errorf("scratch-root: %w", err)
		}
		a.scratch = filepath.Join(root, "jago-security-rec")
	}
	if a.javaHome == "" {
		home, err := output("/usr/libexec/java_home", "-v", "21")
		if err != nil {
			return fmt.Errorf("no JDK 21: %w", err)
		}
		a.javaHome = home
	}
	build := filepath.Join(a.scratch, "boot-"+line)
	recorder, err := filepath.Abs(filepath.Join(a.dir, "recorder"))
	if err != nil {
		return err
	}
	gradle := exec.Command("gradle", "-q", "--console=plain", "installDist",
		"-PbootVersion="+a.boot, "-PrecorderBuildDir="+build,
		"--project-cache-dir", filepath.Join(a.scratch, "gradle-cache-"+line))
	gradle.Dir = recorder
	gradle.Env = append(os.Environ(), "JAVA_HOME="+a.javaHome)
	gradle.Stdout, gradle.Stderr = os.Stderr, os.Stderr
	if err := gradle.Run(); err != nil {
		return fmt.Errorf("gradle installDist: %w", err)
	}
	lib := filepath.Join(build, "install", "recorder", "lib")
	versions, err := libVersions(lib)
	if err != nil {
		return err
	}

	paths, err := filepath.Glob(filepath.Join(a.dir, "requests", "*.txt"))
	if err != nil {
		return err
	}
	sort.Strings(paths)
	outDir := filepath.Join(a.dir, "fixtures", "boot-"+line)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	only := map[string]bool{}
	for _, p := range strings.Split(a.profiles, ",") {
		if p != "" {
			only[p] = true
		}
	}

	var summary []string
	total := 0
	for _, p := range paths {
		profile := strings.TrimSuffix(filepath.Base(p), ".txt")
		if len(only) > 0 && !only[profile] {
			continue
		}
		list, err := sectest.ReadList(p)
		if err != nil {
			return err
		}
		requests := list.For(major)
		if len(requests) == 0 {
			continue
		}
		fixture := filepath.Join(outDir, profile+".json")
		if a.since != "" {
			// Resuming a run: a configuration recorded since then is
			// kept, and counted.
			if since, err := time.Parse(time.RFC3339, a.since); err == nil {
				if fi, err := os.Stat(fixture); err == nil && fi.ModTime().After(since) {
					kept, err := sectest.Load(fixture)
					if err != nil {
						return err
					}
					summary = append(summary, fmt.Sprintf("  %-16s %d", profile, len(kept.Exchange)))
					total += len(kept.Exchange)
					fmt.Printf("%s: %d exchanges (kept)\n", profile, len(kept.Exchange))
					continue
				}
			}
		}
		// The machine is shared: a JVM another session's clean-up kills
		// (before it is ready, or under the requests) is run again from
		// the start of the configuration.
		var exchanges []sectest.Exchange
		for attempt := 1; ; attempt++ {
			exchanges, err = recordProfile(a, lib, profile, requests)
			if err == nil || attempt == 3 || !(strings.Contains(err.Error(), "exited before it was ready") ||
				strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "connection reset")) {
				break
			}
			fmt.Fprintf(os.Stderr, "configuration %s: %v; starting it again\n", profile, err)
		}
		if err != nil {
			return fmt.Errorf("configuration %s: %w", profile, err)
		}
		f := &sectest.File{
			Recorded: map[string]string{"spring-boot": a.boot, "configuration": profile},
			Exchange: exchanges,
		}
		for k, v := range versions {
			f.Recorded[k] = v
		}
		if err := sectest.Save(fixture, f); err != nil {
			return err
		}
		summary = append(summary, fmt.Sprintf("  %-16s %d", profile, len(exchanges)))
		total += len(exchanges)
		fmt.Printf("%s: %d exchanges\n", profile, len(exchanges))
	}

	encoderLines := 0
	// The encoders are recorded on every line: Spring Security 7 changed
	// what they answer for empty and null input.
	if len(only) == 0 || only["encoders"] {
		n, err := recordEncoders(a, lib, outDir)
		if err != nil {
			return fmt.Errorf("encoders: %w", err)
		}
		encoderLines = n
		fmt.Printf("encoders: %d results\n", n)
	}

	if len(only) > 0 {
		fmt.Println("partial run: RECORDED.txt not rewritten")
		return nil
	}
	var b strings.Builder
	b.WriteString("Recorded from real Spring by rt/security/testdata/recorder. Do not edit; re-record.\n\n")
	fmt.Fprintf(&b, "command: GOWORK=off go run ./rt/security/testdata/recorder/driver -boot %s\n", a.boot)
	fmt.Fprintf(&b, "spring-boot: %s\n", a.boot)
	for _, k := range sectest.SortedKeys(versions) {
		fmt.Fprintf(&b, "%s: %s\n", k, versions[k])
	}
	java, _ := exec.Command(filepath.Join(a.javaHome, "bin", "java"), "-version").CombinedOutput()
	fmt.Fprintf(&b, "jvm: %s\n", strings.SplitN(string(java), "\n", 2)[0])
	fmt.Fprintf(&b, "exchanges: %d over %d configurations\n", total, len(summary))
	b.WriteString(strings.Join(summary, "\n") + "\n")
	if encoderLines > 0 {
		fmt.Fprintf(&b, "encoder results: %d\n", encoderLines)
	}
	return os.WriteFile(filepath.Join(outDir, "RECORDED.txt"), []byte(b.String()), 0o644)
}

// libVersions reads the versions of the libraries that decide the
// recorded behaviour from the jar names.
func libVersions(lib string) (map[string]string, error) {
	entries, err := os.ReadDir(lib)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".jar")
		for _, want := range []string{"spring-security-web", "spring-security-config", "spring-security-crypto", "spring-webmvc", "tomcat-embed-core"} {
			if rest, ok := strings.CutPrefix(name, want+"-"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
				out[want] = rest
			}
		}
	}
	return out, nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func recordProfile(a *args, lib, profile string, requests []sectest.Request) ([]sectest.Exchange, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	// The database configurations authenticate against PostgreSQL, and
	// what each request makes it execute is recorded with the exchange.
	var extra []string
	var hooks *sectest.Hooks
	if set := sectest.DatabaseSet(profile); set != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		db, err := sectest.StartDatabase(ctx, a.dir, set)
		if err != nil {
			return nil, err
		}
		defer db.Close()
		extra = []string{"--spring.datasource.url=" + db.JDBCURL(), "--spring.datasource.username=" + db.User, "--spring.datasource.password=" + db.Password}
		hooks = db.Hooks()
	}
	// One log per line and configuration: two lines recorded at once into
	// one scratch directory must not read each other's chains.
	logPath := filepath.Join(a.scratch, "log-"+bootLine(a.boot)+"-"+profile+".txt")
	log, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	defer log.Close()
	// The reviewer's configurations are a second application in the
	// same build.
	mainClass := "recorder.App"
	if strings.HasPrefix(profile, "adv-") {
		mainClass = "adv.AdvApp"
	}
	cmd := exec.Command(filepath.Join(a.javaHome, "bin", "java"),
		"-Duser.timezone=UTC", "-Dfile.encoding=UTF-8", "-cp", filepath.Join(lib, "*"), mainClass,
		"--spring.profiles.active="+profile, fmt.Sprintf("--server.port=%d", port), "--server.address=127.0.0.1",
		// Spring Security logs each chain it builds and its filters.
		"--logging.level.org.springframework.security.web.DefaultSecurityFilterChain=DEBUG")
	cmd.Args = append(cmd.Args, extra...)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer func() {
		_ = cmd.Process.Kill()
		<-exited
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(5 * time.Minute)
	for {
		select {
		case err := <-exited:
			exited <- err
			tail, _ := os.ReadFile(logPath)
			if len(tail) > 4000 {
				tail = tail[len(tail)-4000:]
			}
			return nil, fmt.Errorf("the application exited before it was ready (%v):\n%s", err, tail)
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the application did not listen on %s within 5 minutes; see %s", addr, logPath)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if hooks != nil {
		// Let the pool's start-up traffic settle before the first capture.
		time.Sleep(2 * time.Second)
	}
	exchanges, err := sectest.RunWith(addr, requests, hooks)
	if err != nil {
		return nil, err
	}
	return exchanges, recordChains(logPath, filepath.Join(a.dir, "fixtures", "boot-"+bootLine(a.boot), profile+".chains.txt"))
}

func bootLine(version string) string {
	parts := strings.Split(version, ".")
	return parts[0] + "." + parts[1]
}

// recordChains writes the filters of each chain Spring Security built,
// in the order it built them, from its own log line ("Will secure
// <matcher> with filters: A, B, C"): one line per chain, the filters'
// simple class names separated by spaces. Beside it, with the suffix
// .matchers.txt in place of .chains.txt, it writes each chain's
// matcher as the line names it: the order chains are built in is not
// the order the FilterChainProxy holds them in (@Order).
func recordChains(logPath, outPath string) error {
	data, err := os.ReadFile(logPath)
	if err != nil {
		return err
	}
	var out, matchers strings.Builder
	for _, line := range strings.Split(string(data), "\n") {
		before, filters, ok := strings.Cut(line, " with filters: ")
		_, matcher, secure := strings.Cut(before, "Will secure ")
		if !ok || !secure {
			continue
		}
		out.WriteString(strings.Join(strings.Split(strings.TrimSpace(filters), ", "), " ") + "\n")
		matchers.WriteString(strings.TrimSpace(matcher) + "\n")
	}
	if err := os.WriteFile(strings.TrimSuffix(outPath, ".chains.txt")+".matchers.txt", []byte(matchers.String()), 0o644); err != nil {
		return err
	}
	if out.Len() == 0 {
		// A configuration with no chain logs nothing; an unknown log
		// format must not pass for that.
		if strings.Contains(string(data), "Will secure ") {
			return fmt.Errorf("the chain log lines in %s are not in a known format", logPath)
		}
	}
	return os.WriteFile(outPath, []byte(out.String()), 0o644)
}

func recordEncoders(a *args, lib, outDir string) (int, error) {
	outPath := filepath.Join(outDir, "encoders.jsonl")
	cmd := exec.Command(filepath.Join(a.javaHome, "bin", "java"), "-Dfile.encoding=UTF-8",
		"-cp", filepath.Join(lib, "*"), "recorder.Encoders",
		filepath.Join(a.dir, "encoders", "passwords.txt"), filepath.Join(a.dir, "encoders", "stored.txt"), outPath,
		filepath.Join(a.dir, "encoders", "pairs.txt"), filepath.Join(a.dir, "encoders", "go-hashes.txt"))
	if out, err := cmd.CombinedOutput(); err != nil {
		if len(out) > 4000 {
			out = out[len(out)-4000:]
		}
		return 0, fmt.Errorf("%w: %s", err, out)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return 0, err
	}
	return bytes.Count(data, []byte("\n")), nil
}
