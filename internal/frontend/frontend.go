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
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
)

//go:embed java
var pluginSource embed.FS

// Args are the inputs of Export.
type Args struct {
	// SourceRoots are directories of Java sources (src/main/java and
	// any generated-source directories).
	SourceRoots []string
	// Sources are the files to compile, in order, when the caller has
	// already listed the roots' (the build compiles exactly what it
	// hashed): an empty list is nothing to compile. nil lists them here.
	Sources []string
	// Classpath is the compile class path, including annotation
	// processors such as Lombok.
	Classpath []string
	// Searched, when not nil, is the class path javac is to make of
	// Classpath, with what the jars' manifests name, in order. javac
	// reports the one it searched, and Export fails if it is another.
	Searched []string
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
	// ClassPath and SourcePath are what javac searched.
	ClassPath  []string `json:"class_path"`
	SourcePath []string `json:"source_path"`
	// Diagnostics is javac's own output (warnings; errors fail Export).
	Diagnostics string `json:"-"`
}

// Export compiles the sources with the export plugin.
//
// javac reads the sources listed, the class path (classes only), the JDK
// and nothing else: its source path and working directory are an empty
// directory, so it cannot find a source for itself, by name on the class
// path or by which file is newer.
func Export(args *Args) (*Summary, error) {
	if _, err := CheckJavacArgs(args.JavacArgs); err != nil {
		return nil, fmt.Errorf("frontend: %w", err)
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return nil, err
	}
	// javac runs elsewhere, so every path is made absolute.
	if javac, err = filepath.Abs(javac); err != nil {
		return nil, err
	}
	workDir, err := filepath.Abs(args.WorkDir)
	if err != nil {
		return nil, err
	}
	outDir, err := filepath.Abs(args.OutDir)
	if err != nil {
		return nil, err
	}
	empty := filepath.Join(workDir, "empty")
	if err := freshDir(empty); err != nil {
		return nil, err
	}
	pluginDir, err := buildPlugin(javac, workDir, empty)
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
		sort.Strings(sources)
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("frontend: no Java sources under %v", args.SourceRoots)
	}
	if err := absolute(sources); err != nil {
		return nil, err
	}
	cp := append([]string{pluginDir}, args.Classpath...)
	if err := absolute(cp); err != nil {
		return nil, err
	}
	if err := freshDir(outDir); err != nil {
		return nil, err
	}
	classes := filepath.Join(workDir, "classes")
	if err := freshDir(classes); err != nil {
		return nil, err
	}
	// The plugin's arguments are split at whitespace, so the output
	// directory is named from javac's where its own name has some.
	out := outDir
	if strings.ContainsAny(out, " \t") {
		if out, err = filepath.Rel(empty, outDir); err != nil || strings.ContainsAny(out, " \t") {
			return nil, fmt.Errorf("frontend: output directory %q contains whitespace, which javac's plugin arguments cannot carry", outDir)
		}
	}
	argv := []string{
		"-proc:full", "-parameters", "-encoding", "UTF-8", "-nowarn", "-Xmaxerrs", "200",
		"-implicit:none", "-sourcepath", empty,
		"-d", classes,
		"-cp", strings.Join(cp, string(os.PathListSeparator)),
	}
	plugin := "-Xplugin:JagoExport " + out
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
	// MapStruct stamps the time and its version into what it
	// generates; without these the export differs between runs.
	// javac takes the last -A, so these follow javac_args.
	argv = append(argv, "-Amapstruct.suppressGeneratorTimestamp=true", "-Amapstruct.suppressGeneratorVersionInfoComment=true")
	if args.Release != "" {
		argv = append(argv, "--release", args.Release)
	}
	argfile := filepath.Join(workDir, "javac.args")
	var sb strings.Builder
	for _, a := range append(argv, sources...) {
		sb.WriteString(`"` + strings.ReplaceAll(strings.ReplaceAll(a, `\`, `\\`), `"`, `\"`) + "\"\n")
	}
	if err := os.WriteFile(argfile, []byte(sb.String()), 0o644); err != nil {
		return nil, err
	}
	// The plugin reads javac's own file manager, to report what it
	// searched.
	cmd := child.Command(javac, append(exports("-J"), "@"+argfile)...)
	cmd.Dir = empty
	diagnostics, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("frontend: javac failed: %w\n%s", err, diagnostics)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "summary.json"))
	if err != nil {
		return nil, fmt.Errorf("frontend: the export plugin wrote no summary: %w\n%s", err, diagnostics)
	}
	sum := &Summary{Diagnostics: string(diagnostics)}
	if err := json.Unmarshal(data, sum); err != nil {
		return nil, err
	}
	if args.Searched != nil {
		if err := checkSearched(sum, append([]string{pluginDir}, args.Searched...), empty); err != nil {
			return nil, fmt.Errorf("frontend: %w", err)
		}
	}
	sort.Strings(sum.Unresolved)
	return sum, nil
}

// exports opens to the export plugin the two javac packages it takes the
// file manager through, for a javac option or (prefix -J) its JVM.
func exports(prefix string) []string {
	return []string{
		prefix + "--add-exports=jdk.compiler/com.sun.tools.javac.api=ALL-UNNAMED",
		prefix + "--add-exports=jdk.compiler/com.sun.tools.javac.util=ALL-UNNAMED",
	}
}

// freshDir makes dir, empty.
func freshDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

// absolute makes relative paths absolute. An absolute one is left as it
// is: cleaning it could lead elsewhere past a link.
func absolute(paths []string) error {
	for i, p := range paths {
		if filepath.IsAbs(p) {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		paths[i] = abs
	}
	return nil
}

// checkSearched fails unless javac searched exactly classpath for
// classes, in that order, and only empty for sources.
func checkSearched(sum *Summary, classpath []string, empty string) error {
	var want []string
	for _, p := range classpath {
		want = append(want, javaPath(p))
	}
	if !slices.Equal(sum.ClassPath, want) {
		return fmt.Errorf("javac searched another class path than the build identity records, so the identity would not say what was compiled:\n  searched: %s\n  recorded: %s", strings.Join(sum.ClassPath, ", "), strings.Join(want, ", "))
	}
	if !slices.Equal(sum.SourcePath, []string{javaPath(empty)}) {
		return fmt.Errorf("javac searched %q for sources, which the build identity does not cover", sum.SourcePath)
	}
	return nil
}

// javaPath is a path as Java prints it: no doubled or final slash.
func javaPath(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}

// buildPlugin compiles the embedded plugin source and returns the class
// directory. It compiles it every time: the directory is first on javac's
// class path and nothing hashes it, so nothing already in it is kept.
func buildPlugin(javac, workDir, empty string) (string, error) {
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
	if err := freshDir(dir); err != nil {
		return "", err
	}
	// The sources are written beside the class directory, not in it.
	src := filepath.Join(workDir, "export-sources")
	if err := freshDir(src); err != nil {
		return "", err
	}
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
	// Without a class path javac takes CLASSPATH or its own directory,
	// and runs a processor it finds there.
	argv := append(exports(""), "-nowarn", "-proc:none", "-implicit:none", "-cp", empty, "-sourcepath", empty, "-d", dir)
	cmd := child.Command(javac, append(argv, paths...)...)
	cmd.Dir = empty
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("frontend: compiling the export plugin: %w\n%s", err, out)
	}
	svc := filepath.Join(dir, "META-INF", "services")
	if err := os.MkdirAll(svc, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(svc, "com.sun.source.util.Plugin"), []byte("jago.frontend.ExportPlugin\n"), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}
