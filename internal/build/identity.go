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
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/decisions"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt"
)

// Identity computes the build identity (docs/design/generator.md,
// "Build identity"): the SHA-256 of the transpiler (its version, the
// pack data and the runtime packs it embeds), the jar, the project's
// own modules, the source roots' content, the javac release and
// options, the reference configurations (with the files of their
// working directories), the witness facts and the decisions file with
// every evidence entry removed. Adding evidence does not change it; any
// other change to an input does. The module path and binary name are
// part of it, and the compile class path by the jars' file names (not
// their paths, which are a machine's).
func Identity(m *Manifest, version string, dec *decisions.File) string {
	h := sha256.New()
	fmt.Fprintf(h, "jago %s\n", version)
	fmt.Fprintf(h, "transpiler %s\n", TranspilerDigest())
	fmt.Fprintf(h, "jar %s\n", fileSum(m.Path(m.Jar)))
	if m.JPAWitness != "" {
		fmt.Fprintf(h, "jpa %s\n", fileSum(m.Path(m.JPAWitness)))
	}
	// Every manifest field that changes the output (second review,
	// finding 6): the binary's name and module path, and the compile
	// class path by the jars' file names (their versions; the paths are
	// a machine's).
	fmt.Fprintf(h, "name %q module %q\n", m.Name, m.GoModule)
	if m.ClasspathFile != "" {
		if data, err := os.ReadFile(m.Path(m.ClasspathFile)); err == nil {
			for _, e := range strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == os.PathListSeparator }) {
				if e = strings.TrimSpace(e); e != "" {
					fmt.Fprintf(h, "classpath %s\n", filepath.Base(e))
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

// TranspilerDigest identifies what the transpiler embeds besides its
// own code: the pack data (catalogue, model entries, participants) and
// the runtime packs' sources the output links. The generators' own Go
// code is represented by the version alone.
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
