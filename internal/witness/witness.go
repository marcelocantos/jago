// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package witness boots the real application on the JVM at build time
// and reads back what Spring decided for one configuration: the beans
// it registered, each condition's outcome, the handler mappings and
// the security filter chains. Real Spring is a witness to what was
// selected; it is not the specification of the output
// (docs/design/principles.md section 1).
package witness

import (
	"archive/zip"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/jdk"
)

//go:embed java
var source embed.FS

// Facts is what one witness boot reported.
type Facts struct {
	Beans      map[string]Bean         `json:"beans"`
	Conditions map[string]SourceResult `json:"conditions"`
	Exclusions []string                `json:"exclusions"`
	Mappings   []Mapping               `json:"mappings"`
	Chains     []Chain                 `json:"security_chains"`
	Profiles   []string                `json:"active_profiles"`
	Sources    []string                `json:"property_sources"`
	Properties map[string]string       `json:"properties"`
}

// Bean is one registered bean definition.
type Bean struct {
	Type            string `json:"type"`
	DefinitionClass string `json:"definition_class"`
	FactoryBean     string `json:"factory_bean"`
	FactoryMethod   string `json:"factory_method"`
	Scope           string `json:"scope"`
	Role            int    `json:"role"`
	Primary         bool   `json:"primary"`
	Lazy            bool   `json:"lazy"`
	Resource        string `json:"resource"`
}

// SourceResult is the condition outcome for one class or bean method.
type SourceResult struct {
	Match    bool      `json:"match"`
	Outcomes []Outcome `json:"outcomes"`
}

// Outcome is one condition's result.
type Outcome struct {
	Condition string `json:"condition"`
	Match     bool   `json:"match"`
	Message   string `json:"message"`
}

// Mapping is one handler mapping.
type Mapping struct {
	Info   string   `json:"info"`
	Class  string   `json:"class"`
	Method string   `json:"method"`
	Params []string `json:"params"`
}

// Chain is one security filter chain.
type Chain struct {
	Matcher string   `json:"matcher"`
	Filters []string `json:"filters"`
}

// Args are the inputs of Boot.
type Args struct {
	// Jar is the application's executable jar.
	Jar string
	// WorkDir holds the exploded jar and the compiled witness.
	WorkDir string
	// AppArgs and Env configure this boot: the reference configuration
	// under test.
	AppArgs []string
	Env     []string
	// Timeout bounds the boot. Zero means three minutes.
	Timeout time.Duration
}

// Boot runs the application with the witness attached and returns the
// facts. The application is stopped as soon as it reports ready.
func Boot(ctx context.Context, args *Args) (*Facts, error) {
	java, err := jdk.Tool("java")
	if err != nil {
		return nil, err
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return nil, err
	}
	exploded := filepath.Join(args.WorkDir, "exploded")
	startClass, err := explode(args.Jar, exploded)
	if err != nil {
		return nil, err
	}
	cp := []string{filepath.Join(exploded, "BOOT-INF", "classes"), filepath.Join(exploded, "BOOT-INF", "lib", "*")}
	wdir := filepath.Join(args.WorkDir, "witness")
	if err := build(javac, wdir, strings.Join(cp, string(os.PathListSeparator))); err != nil {
		return nil, err
	}
	out := filepath.Join(args.WorkDir, "facts.json")
	os.Remove(out)
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	argv := []string{
		"-Djago.witness.out=" + out, "-Djago.witness.exit=true",
		"-cp", strings.Join(append(cp, wdir), string(os.PathListSeparator)),
		startClass,
	}
	cmd := exec.CommandContext(ctx, java, append(argv, args.AppArgs...)...)
	cmd.Env = append(os.Environ(), args.Env...)
	cmd.Dir = args.WorkDir
	log, err := os.Create(filepath.Join(args.WorkDir, "boot.log"))
	if err != nil {
		return nil, err
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	runErr := cmd.Run()
	data, err := os.ReadFile(out)
	if err != nil {
		tail, _ := os.ReadFile(log.Name())
		if len(tail) > 4000 {
			tail = tail[len(tail)-4000:]
		}
		return nil, fmt.Errorf("witness: the application did not report (%v); end of its log:\n%s", runErr, tail)
	}
	f := &Facts{}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("witness: %w", err)
	}
	sort.Strings(f.Exclusions)
	return f, nil
}

// explode unpacks a Boot jar and returns its Start-Class.
func explode(jar, dir string) (string, error) {
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	start := ""
	for _, f := range zr.File {
		dst := filepath.Join(dir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(dst, filepath.Clean(dir)+string(os.PathSeparator)) {
			return "", fmt.Errorf("witness: jar entry escapes the work directory: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return "", err
		}
		if f.Name == "META-INF/MANIFEST.MF" {
			for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n ", ""), "\n") {
				if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Start-Class:"); ok {
					start = strings.TrimSpace(v)
				}
			}
		}
	}
	if start == "" {
		return "", fmt.Errorf("witness: %s has no Start-Class: not a Spring Boot executable jar", jar)
	}
	return start, nil
}

func build(javac, dir, classpath string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	var paths []string
	err := fs.WalkDir(source, "java", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := source.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, "src", strings.TrimPrefix(p, "java/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		paths = append(paths, dst)
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		return err
	}
	out, err := exec.Command(javac, append([]string{"-nowarn", "--release", "17", "-cp", classpath, "-d", dir}, paths...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("witness: compiling the witness: %w\n%s", err, out)
	}
	meta := filepath.Join(dir, "META-INF")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(meta, "spring.factories"), []byte("org.springframework.context.ApplicationListener=jago.witness.Witness\n"), 0o644)
}
