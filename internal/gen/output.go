// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marcelocantos/jago"
	"github.com/marcelocantos/jago/rt"
)

// Output is the set of files a build writes. Collecting them before
// writing makes the result a function of the inputs alone: the same
// build always yields the same set, and files from an earlier build
// that are no longer produced are removed.
type Output struct {
	files map[string][]byte
}

// NewOutput returns an empty output.
func NewOutput() *Output { return &Output{files: map[string][]byte{}} }

// Add records a file by slash-separated path.
func (o *Output) Add(path string, data []byte) error {
	if _, dup := o.files[path]; dup {
		return fmt.Errorf("gen: %s is written twice", path)
	}
	o.files[path] = data
	return nil
}

// AddGo records a Go source file, formatted.
func (o *Output) AddGo(path, src string) error {
	out, err := format.Source([]byte(src))
	if err != nil {
		return fmt.Errorf("gen: %s does not parse: %w\n%s", path, err, numbered(src))
	}
	return o.Add(path, out)
}

func numbered(src string) string {
	var sb strings.Builder
	for i, line := range strings.Split(src, "\n") {
		fmt.Fprintf(&sb, "%4d  %s\n", i+1, line)
	}
	return sb.String()
}

// Paths returns the recorded paths, sorted.
func (o *Output) Paths() []string {
	out := make([]string, 0, len(o.files))
	for p := range o.files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Digest identifies the whole output.
func (o *Output) Digest() string {
	h := sha256.New()
	for _, p := range o.Paths() {
		fmt.Fprintf(h, "%s %d\n", p, len(o.files[p]))
		h.Write(o.files[p])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// marker names the file that says a directory is jago output, so a
// build never clears a directory it does not own.
const marker = ".jago-output"

// Write replaces the directory's contents with the output.
func (o *Output) Write(dir string) error {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		if _, err := os.Stat(filepath.Join(dir, marker)); err != nil {
			return fmt.Errorf("gen: %s is not empty and is not a jago output directory: refusing to replace it", dir)
		}
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, marker), []byte(o.Digest()+"\n"), 0o644); err != nil {
		return err
	}
	for _, p := range o.Paths() {
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, o.files[p], 0o644); err != nil {
			return err
		}
	}
	return nil
}

// AddRuntime copies the runtime packs into the output under rt/, with
// their imports of each other rewritten to the output's module, and
// writes go.mod and go.sum. Only the packs named are copied (and the
// packs those import).
func (o *Output) AddRuntime(module string, packs []string) error {
	from := jago.ModulePath + "/rt/"
	to := module + "/rt/"
	want := map[string]bool{}
	// add copies one package directory (a pack or a package nested in
	// one) and whatever it imports from the runtime.
	var add func(dir string) error
	add = func(dir string) error {
		if want[dir] {
			return nil
		}
		want[dir] = true
		if strings.Contains("/"+dir+"/", "/testdata/") {
			return fmt.Errorf("gen: runtime package %q is test data", dir)
		}
		entries, err := fs.ReadDir(rt.Sources, dir)
		if err != nil {
			return fmt.Errorf("gen: runtime package %q is not in this build of jago", dir)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := rt.Sources.ReadFile(dir + "/" + name)
			if err != nil {
				return err
			}
			src := string(data)
			// Runtime packages this one imports come along.
			for rest := src; ; {
				i := strings.Index(rest, `"`+from)
				if i < 0 {
					break
				}
				rest = rest[i+1+len(from):]
				j := strings.IndexByte(rest, '"')
				if j < 0 {
					break
				}
				if err := add(rest[:j]); err != nil {
					return err
				}
			}
			src = strings.ReplaceAll(src, `"`+from, `"`+to)
			if err := o.Add("rt/"+dir+"/"+name, []byte(src)); err != nil {
				return err
			}
		}
		return nil
	}
	sorted := append([]string{}, packs...)
	sort.Strings(sorted)
	for _, p := range sorted {
		if err := add(p); err != nil {
			return err
		}
	}
	mod := jago.GoMod
	first := strings.SplitN(mod, "\n", 2)
	if len(first) != 2 || !strings.HasPrefix(first[0], "module ") {
		return fmt.Errorf("gen: jago's go.mod does not start with a module line")
	}
	if err := o.Add("go.mod", []byte("module "+module+"\n"+first[1])); err != nil {
		return err
	}
	return o.Add("go.sum", []byte(jago.GoSum))
}
