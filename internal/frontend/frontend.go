// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package frontend runs javac over an application's sources with an
// export plugin and loads the attributed trees it writes. Types and
// call targets are javac's own: nothing is attributed here.
package frontend

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/jdk"
)

//go:embed java
var pluginSource embed.FS

// Args are the inputs of Export.
type Args struct {
	// SourceRoots are directories of Java sources (src/main/java and
	// any generated-source directories).
	SourceRoots []string
	// Sources are the files to compile, when the caller has already
	// listed the roots' (the build compiles exactly what it hashed);
	// nil lists them here.
	Sources []string
	// Classpath is the compile class path, including annotation
	// processors such as Lombok.
	Classpath []string
	// OutDir receives one JSON file per compilation unit and
	// summary.json.
	OutDir string
	// Release is the --release value; empty lets javac use its default.
	Release string
	// JavacArgs are extra javac arguments the application's own build
	// passes and that change what is compiled: annotation-processor
	// options above all (-Amapstruct.defaultComponentModel=spring).
	// The model's cross-check against the built classes fails when
	// they are missing. CheckJavacArgs says which are accepted.
	JavacArgs []string
	// WorkDir holds the compiled plugin and javac's class output.
	WorkDir string
}

// Summary is what the plugin counted.
type Summary struct {
	Units            int      `json:"units"`
	Expressions      int      `json:"expressions"`
	ExpressionsTyped int      `json:"expressions_typed"`
	Calls            int      `json:"calls"`
	CallsResolved    int      `json:"calls_resolved"`
	Unresolved       []string `json:"unresolved"`
	// Diagnostics is javac's own output (warnings; errors fail Export).
	Diagnostics string `json:"-"`
}

// Export compiles the sources with the export plugin.
func Export(args *Args) (*Summary, error) {
	if _, err := CheckJavacArgs(args.JavacArgs); err != nil {
		return nil, fmt.Errorf("frontend: %w", err)
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return nil, err
	}
	pluginDir, err := buildPlugin(javac, args.WorkDir)
	if err != nil {
		return nil, err
	}
	sources := slices.Clone(args.Sources)
	if args.Sources == nil {
		for _, root := range args.SourceRoots {
			err := Walk(root, func(p, _ string, info fs.FileInfo) error {
				if !info.IsDir() && IsSource(info.Name()) {
					sources = append(sources, p)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	sort.Strings(sources)
	if len(sources) == 0 {
		return nil, fmt.Errorf("frontend: no Java sources under %v", args.SourceRoots)
	}
	if err := os.RemoveAll(args.OutDir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(args.OutDir, 0o755); err != nil {
		return nil, err
	}
	classes := filepath.Join(args.WorkDir, "classes")
	if err := os.RemoveAll(classes); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(classes, 0o755); err != nil {
		return nil, err
	}
	cp := append([]string{pluginDir}, args.Classpath...)
	argv := []string{
		"-proc:full", "-parameters", "-encoding", "UTF-8", "-nowarn", "-Xmaxerrs", "200",
		"-d", classes,
		"-cp", strings.Join(cp, string(os.PathListSeparator)),
		// MapStruct stamps the time and its version into what it
		// generates; without these the export differs between runs.
		"-Amapstruct.suppressGeneratorTimestamp=true", "-Amapstruct.suppressGeneratorVersionInfoComment=true",
	}
	plugin := "-Xplugin:JagoExport " + args.OutDir
	for _, root := range args.SourceRoots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		if strings.ContainsAny(abs, " \t") {
			return nil, fmt.Errorf("frontend: source root %q contains whitespace, which javac's plugin arguments cannot carry", abs)
		}
		plugin += " " + abs
	}
	argv = append(argv, plugin)
	argv = append(argv, args.JavacArgs...)
	if args.Release != "" {
		argv = append(argv, "--release", args.Release)
	}
	argfile := filepath.Join(args.WorkDir, "javac.args")
	var sb strings.Builder
	for _, a := range append(argv, sources...) {
		sb.WriteString(`"` + strings.ReplaceAll(strings.ReplaceAll(a, `\`, `\\`), `"`, `\"`) + "\"\n")
	}
	if err := os.WriteFile(argfile, []byte(sb.String()), 0o644); err != nil {
		return nil, err
	}
	out, err := exec.Command(javac, "@"+argfile).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("frontend: javac failed: %w\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(args.OutDir, "summary.json"))
	if err != nil {
		return nil, fmt.Errorf("frontend: the export plugin wrote no summary: %w\n%s", err, out)
	}
	sum := &Summary{Diagnostics: string(out)}
	if err := json.Unmarshal(data, sum); err != nil {
		return nil, err
	}
	sort.Strings(sum.Unresolved)
	return sum, nil
}

// buildPlugin compiles the embedded plugin source once per source
// content and returns the class directory.
func buildPlugin(javac, workDir string) (string, error) {
	h := sha256.New()
	var files []string
	err := fs.WalkDir(pluginSource, "java", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := pluginSource.ReadFile(p)
		if err != nil {
			return err
		}
		h.Write([]byte(p))
		h.Write(data)
		files = append(files, p)
		return nil
	})
	if err != nil {
		return "", err
	}
	dir := filepath.Join(workDir, "plugin-"+hex.EncodeToString(h.Sum(nil))[:16])
	if _, err := os.Stat(filepath.Join(dir, "ok")); err == nil {
		return dir, nil
	}
	src := filepath.Join(dir, "src")
	var paths []string
	for _, f := range files {
		data, _ := pluginSource.ReadFile(f)
		dst := filepath.Join(src, strings.TrimPrefix(f, "java/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return "", err
		}
		paths = append(paths, dst)
	}
	out, err := exec.Command(javac, append([]string{"-nowarn", "-d", dir}, paths...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("frontend: compiling the export plugin: %w\n%s", err, out)
	}
	svc := filepath.Join(dir, "META-INF", "services")
	if err := os.MkdirAll(svc, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(svc, "com.sun.source.util.Plugin"), []byte("jago.frontend.ExportPlugin\n"), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "ok"), nil, 0o644); err != nil {
		return "", err
	}
	return dir, nil
}
