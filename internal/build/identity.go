// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"

	jago "github.com/marcelocantos/jago"
	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt"
)

// Identity computes the build identity (docs/design/generator.md,
// "Build identity"): the SHA-256 of the transpiler (its version, the
// running converter's digest, the pack data and the runtime packs it
// embeds), the jar, the project's own modules, the source roots'
// content, the javac release and options, the reference configurations
// (with the files of their working directories), the witness facts and
// the decisions file with every evidence entry removed. Adding evidence
// does not change it; any other change to an input does. The module
// path and binary name are part of it. Each compile class-path entry
// contributes its file name and its content hash, not its path, which
// is a machine's.
//
// An input that cannot be read is an error: a placeholder in its place
// would give two different builds one identity.
func Identity(m *Manifest, version string, dec *decisions.File) (string, error) {
	converter, err := ConverterDigest()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "jago %s\n", version)
	fmt.Fprintf(h, "converter %s\n", converter)
	fmt.Fprintf(h, "transpiler %s\n", TranspilerDigest())
	jar, err := fileSum(m.Path(m.Jar))
	if err != nil {
		return "", fmt.Errorf("build identity: the jar: %w", err)
	}
	fmt.Fprintf(h, "jar %s\n", jar)
	// Every manifest field that changes the output (second review,
	// finding 6): the binary's name and module path, and the compile
	// class path.
	fmt.Fprintf(h, "name %q module %q\n", m.Name, m.GoModule)
	entries, err := m.classpath()
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		sum, err := entrySum(e)
		if err != nil {
			return "", fmt.Errorf("build identity: compile class path entry %s: %w", e, err)
		}
		fmt.Fprintf(h, "classpath %s %s\n", filepath.Base(e), sum)
	}
	for _, mod := range m.Modules {
		fmt.Fprintf(h, "module %s\n", mod)
	}
	for _, d := range m.Describe {
		fmt.Fprintf(h, "describe %s\n", d)
	}
	for _, r := range m.SourceRoots {
		sum, err := treeSum(m.Path(r))
		if err != nil {
			return "", fmt.Errorf("build identity: source root %s: %w", r, err)
		}
		fmt.Fprintf(h, "source %s\n", sum)
	}
	fmt.Fprintf(h, "release %q javac %q\n", m.Release, m.JavacArgs)
	for _, rc := range m.ReferenceConfigs {
		fmt.Fprintf(h, "config %q\n", rc.Name)
		for _, a := range rc.Args {
			fmt.Fprintf(h, " arg %q\n", os.ExpandEnv(a))
		}
		for _, k := range sortedKeys(rc.Env) {
			fmt.Fprintf(h, " env %q=%q\n", k, os.ExpandEnv(rc.Env[k]))
		}
		if rc.Dir != "" {
			sum, err := treeSum(m.Path(rc.Dir))
			if err != nil {
				return "", fmt.Errorf("build identity: working directory of reference configuration %q: %w", rc.Name, err)
			}
			fmt.Fprintf(h, " dir %s\n", sum)
		}
		// Facts not yet witnessed are a state of their own (jago plan
		// runs before jago witness; jago build stops for them later).
		// Facts that are there and cannot be read are an error.
		facts := ""
		if m.Facts != "" {
			facts, err = fileSum(filepath.Join(m.Path(m.Facts), rc.Name+".json"))
			if errors.Is(err, fs.ErrNotExist) {
				facts = "absent"
			} else if err != nil {
				return "", fmt.Errorf("build identity: witness facts of reference configuration %q: %w", rc.Name, err)
			}
		}
		fmt.Fprintf(h, " facts %s\n", facts)
	}
	ds := sha256.Sum256(dec.Identity())
	fmt.Fprintf(h, "decisions %s\n", hex.EncodeToString(ds[:]))
	return hex.EncodeToString(h.Sum(nil)), nil
}

var converterOnce = sync.OnceValues(func() (string, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", errors.New("build identity: this binary carries no build information, so its dependencies cannot be identified")
	}
	return converterDigest(runtime.Version(), info, converterFiles())
})

// ConverterDigest identifies the converter that is running: the SHA-256
// of the Go toolchain that compiled it, the sources and embedded files
// it was compiled from (taken at compile time: jago.ConverterSources and
// rt.Sources) and the dependency versions linked into it. It reads
// nothing from disk, so editing a checkout does not change what an
// already built binary says about itself, and rebuilding it does. Two
// uncommitted builds of one commit differ.
func ConverterDigest() (string, error) { return converterOnce() }

// converterFiles are the embedded sources by repository path.
func converterFiles() map[string]fs.FS {
	return map[string]fs.FS{"": jago.ConverterSources, "rt": rt.Sources}
}

// converterDigest hashes toolchain, the non-test files of each tree
// (keyed by the directory it sits at) and the dependencies info links
// that go.sum does not already pin.
func converterDigest(toolchain string, info *debug.BuildInfo, trees map[string]fs.FS) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "toolchain %s\n", toolchain)
	for _, s := range info.Settings {
		// Build tags select other files of the same sources.
		if s.Key == "-tags" {
			fmt.Fprintf(h, "tags %s\n", s.Value)
		}
	}
	var lines []string
	for dir, tree := range trees {
		err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(p, "_test.go") {
				return nil
			}
			data, err := fs.ReadFile(tree, p)
			if err != nil {
				return err
			}
			s := sha256.Sum256(data)
			lines = append(lines, fmt.Sprintf("%s %s", path.Join(dir, p), hex.EncodeToString(s[:])))
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("build identity: embedded sources: %w", err)
		}
	}
	// go.mod and go.sum are among the files. A workspace or a replace
	// directive can link something else; that is named here.
	for _, d := range info.Deps {
		if d.Replace != nil {
			if d.Replace.Version == "" {
				return "", fmt.Errorf("build identity: this binary was built with %s replaced by the directory %s, whose content it does not carry", d.Path, d.Replace.Path)
			}
			lines = append(lines, fmt.Sprintf("replace %s %s %s %s", d.Path, d.Replace.Path, d.Replace.Version, d.Replace.Sum))
		} else if !strings.Contains(jago.GoSum, d.Path+" "+d.Version+" "+d.Sum+"\n") {
			lines = append(lines, fmt.Sprintf("dependency %s %s %s", d.Path, d.Version, d.Sum))
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Fprintln(h, l)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// TranspilerDigest identifies what the transpiler embeds besides the
// converter's own code: the pack data (catalogue, model entries,
// participants) and the runtime packs' sources the output links.
func TranspilerDigest() string {
	h := sha256.New()
	fmt.Fprintf(h, "packs %s\n", packs.Digest())
	var paths []string
	fs.WalkDir(rt.Sources, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)
	for _, p := range paths {
		data, _ := rt.Sources.ReadFile(p)
		s := sha256.Sum256(data)
		fmt.Fprintf(h, "%s %s\n", p, hex.EncodeToString(s[:]))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// contextPaths are the servlet context paths of the reference
// configurations, for matching oracle cases to operations.
func contextPaths(refs []*referenceEnv) []string {
	var out []string
	for _, r := range refs {
		if v, ok := r.env.Get("server.servlet.context-path"); ok && strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	sort.Strings(out)
	return out
}
