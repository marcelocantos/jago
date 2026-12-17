// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt"
)

// Identity computes the build identity (docs/design/generator.md,
// "Build identity"): the SHA-256 of the transpiler (its version, the
// converter's source digest, the pack data and the runtime packs it
// embeds), the jar, the project's own modules, the source roots'
// content, the javac release and options, the reference configurations
// (with the files of their working directories), the witness facts and
// the decisions file with every evidence entry removed. Adding evidence
// does not change it; any other change to an input does. The module
// path and binary name are part of it. Each compile class-path jar
// contributes its file name and its content hash, not its path, which
// is a machine's.
func Identity(m *Manifest, version string, dec *decisions.File) string {
	h := sha256.New()
	fmt.Fprintf(h, "jago %s\n", version)
	fmt.Fprintf(h, "converter %s\n", ConverterDigest())
	fmt.Fprintf(h, "transpiler %s\n", TranspilerDigest())
	fmt.Fprintf(h, "jar %s\n", fileSum(m.Path(m.Jar)))
	// Every manifest field that changes the output (second review,
	// finding 6): the binary's name and module path, and the compile
	// class path. A jar's path is a machine's, so it contributes its
	// file name and the hash of its bytes. Two jars with one name and
	// different bytes are different builds.
	fmt.Fprintf(h, "name %q module %q\n", m.Name, m.GoModule)
	if m.ClasspathFile != "" {
		if data, err := os.ReadFile(m.Path(m.ClasspathFile)); err == nil {
			base := filepath.Dir(m.Path(m.ClasspathFile))
			for _, e := range strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == os.PathListSeparator }) {
				if e = strings.TrimSpace(e); e != "" {
					p := e
					if !filepath.IsAbs(p) {
						p = filepath.Join(base, p)
					}
					fmt.Fprintf(h, "classpath %s %s\n", filepath.Base(e), fileSum(p))
				}
			}
		} else {
			fmt.Fprintf(h, "classpath unreadable\n")
		}
	}
	for _, mod := range m.Modules {
		fmt.Fprintf(h, "module %s\n", mod)
	}
	for _, d := range m.Describe {
		fmt.Fprintf(h, "describe %s\n", d)
	}
	for _, r := range m.SourceRoots {
		fmt.Fprintf(h, "source %s\n", treeSum(m.Path(r)))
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
			fmt.Fprintf(h, " dir %s\n", treeSum(m.Path(rc.Dir)))
		}
		facts := ""
		if m.Facts != "" {
			facts = fileSum(filepath.Join(m.Path(m.Facts), rc.Name+".json"))
		}
		fmt.Fprintf(h, " facts %s\n", facts)
	}
	ds := sha256.Sum256(dec.Identity())
	fmt.Fprintf(h, "decisions %s\n", hex.EncodeToString(ds[:]))
	return hex.EncodeToString(h.Sum(nil))
}

// converterRoots are the packages whose source is the converter: a
// change there changes what a build emits, even when the version
// string does not. Testdata and tests are not part of it.
var converterRoots = []string{"internal/gen", "internal/translate", "internal/build"}

var (
	converterOnce   sync.Once
	converterDigest string
)

// ConverterDigest identifies the converter that is running. It is the
// SHA-256 of the converter packages' Go sources when those sources are
// on disk beside this binary (a test, or jago built in its own tree).
// Otherwise it is the binary's VCS revision and dirty bit, so a binary
// built from another commit still differs. The version string alone
// does not.
func ConverterDigest() string {
	converterOnce.Do(func() {
		converterDigest = converterDigestAt(moduleRoot())
	})
	return converterDigest
}

// converterDigestAt hashes the converter sources under root, or the
// VCS revision when root is empty or has none of those trees.
func converterDigestAt(root string) string {
	h := sha256.New()
	if root != "" {
		found := false
		for _, rel := range converterRoots {
			dir := filepath.Join(root, rel)
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				fmt.Fprintf(h, "tree %s missing\n", rel)
				continue
			}
			found = true
			fmt.Fprintf(h, "tree %s\n", rel)
			var paths []string
			filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					if d.Name() == "testdata" || d.Name() == "vendor" {
						return fs.SkipDir
					}
					return nil
				}
				if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
					paths = append(paths, p)
				}
				return nil
			})
			sort.Strings(paths)
			for _, p := range paths {
				rel, _ := filepath.Rel(root, p)
				data, _ := os.ReadFile(p)
				fmt.Fprintf(h, "%s %d\n", filepath.ToSlash(rel), len(data))
				h.Write(data)
			}
		}
		if found {
			return hex.EncodeToString(h.Sum(nil))
		}
	}
	rev, modified := vcsRevision()
	fmt.Fprintf(h, "revision %s modified %v\n", rev, modified)
	return hex.EncodeToString(h.Sum(nil))
}

// moduleRoot is the directory of the jago module that contains this
// file, when the binary was built with source paths. A trimpath binary
// has none.
func moduleRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(file) {
		return ""
	}
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func vcsRevision() (rev string, modified bool) {
	rev = "unknown"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return rev, false
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			if s.Value != "" {
				rev = s.Value
			}
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	return rev, modified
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
