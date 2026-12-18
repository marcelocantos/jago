// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

// inputs is the resolved input set of one build: every file the
// conversion reads from outside the converter and its decisions, listed
// once. The build identity is computed from it, javac is handed its
// lists, and verify reports whether any of it is no longer what was
// hashed. The identity and the conversion therefore cannot read
// different things.
type inputs struct {
	m *Manifest
	// own are the build's output and work directories: what it writes
	// is not its input, wherever it is.
	own []string
	// seen is every path looked at, with its content's hash and the file
	// system's stamp of it, or that it was not there.
	seen map[string]string

	jar           string
	classpathFile string
	classpath     []inputFile
	// named are what class-path jars' manifests name: javac reads them
	// though nothing lists them.
	named     []inputFile
	javacArgs []string // as the identity records them
	sources   []sourceTree
	// configs are the lombok.config files above the source roots, which
	// the processor reads for the sources under them.
	configs []aboveFile
	refs    []refInput
}

type inputFile struct{ path, sum string }

type sourceTree struct {
	sum  string
	java []string
}

type aboveFile struct {
	up  int
	sum string
}

// refInput is the files of one reference configuration: its working
// directory's hash and its witness facts'.
type refInput struct{ dir, facts string }

// ownDirs are the directories the manifest has the build write.
func (m *Manifest) ownDirs() []string {
	if m.Output == "" {
		return nil
	}
	return []string{m.Path(m.Output), m.Path(m.Output) + ".work"}
}

// resolve reads the inputs. An input that cannot be read is an error: a
// placeholder in its place would give two different builds one
// identity.
func resolve(m *Manifest, own []string) (*inputs, error) {
	in := &inputs{m: m, seen: map[string]string{}}
	for _, d := range own {
		abs, err := filepath.Abs(d)
		if err != nil {
			return nil, err
		}
		in.own = append(in.own, abs)
	}
	var err error
	if in.jar, err = in.file(m.Path(m.Jar)); err != nil {
		return nil, fmt.Errorf("build identity: the jar: %w", err)
	}
	if err := in.readClasspath(); err != nil {
		return nil, err
	}
	if err := in.readJavacArgs(); err != nil {
		return nil, err
	}
	for _, r := range m.SourceRoots {
		t, err := in.tree(m.Path(r), false)
		if err != nil {
			return nil, fmt.Errorf("build identity: source root %s: %w", r, err)
		}
		in.sources = append(in.sources, t)
		if err := in.readAbove(m.Path(r)); err != nil {
			return nil, fmt.Errorf("build identity: source root %s: %w", r, err)
		}
	}
	for _, rc := range m.ReferenceConfigs {
		var ref refInput
		if rc.Dir != "" {
			t, err := in.tree(m.Path(rc.Dir), false)
			if err != nil {
				return nil, fmt.Errorf("build identity: working directory of reference configuration %q: %w", rc.Name, err)
			}
			ref.dir = t.sum
		}
		// Facts not yet witnessed are a state of their own (jago plan
		// runs before jago witness; jago build stops for them later).
		// Facts that are there and cannot be read are an error.
		if m.Facts != "" {
			if ref.facts, err = in.optional(filepath.Join(m.Path(m.Facts), rc.Name+".json")); err != nil {
				return nil, fmt.Errorf("build identity: witness facts of reference configuration %q: %w", rc.Name, err)
			}
		}
		in.refs = append(in.refs, ref)
	}
	return in, nil
}

// absent is the hash of an optional input that is not there.
const absent = "absent"

// file hashes a regular file. The stamp is taken before the bytes are
// read, so a write during the read shows too.
func (in *inputs) file(path string) (string, error) {
	s, err := stamp(path)
	if err != nil {
		return "", err
	}
	sum, err := fileSum(path)
	if err != nil {
		return "", err
	}
	in.seen[path] = sum + " " + s
	return sum, nil
}

// optional is file for an input that need not be there.
func (in *inputs) optional(path string) (string, error) {
	sum, err := in.file(path)
	if errors.Is(err, fs.ErrNotExist) {
		in.seen[path] = absent
		return absent, nil
	}
	return sum, err
}

// tree hashes a directory: every file's path and content. stamped also
// records each directory's stamp, for a tree javac searches for itself,
// where a file there and gone again could have been read.
func (in *inputs) tree(root string, stamped bool) (sourceTree, error) {
	var t sourceTree
	h := sha256.New()
	err := frontend.Walk(root, func(path, rel string, info fs.FileInfo) error {
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if rel != "" && slices.Contains(in.own, abs) {
				return fs.SkipDir
			}
			// A directory the build writes into changes because of it.
			if stamped && !slices.ContainsFunc(in.own, func(d string) bool { return strings.HasPrefix(d, abs+string(filepath.Separator)) }) {
				s, err := stamp(path)
				if err != nil {
					return err
				}
				in.seen[path] = "directory " + s
			} else {
				in.seen[path] = "directory"
			}
			return nil
		}
		sum, err := in.file(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %s\n", rel, sum)
		if frontend.IsSource(info.Name()) {
			t.java = append(t.java, path)
		}
		if info.Name() == "lombok.config" {
			return noImports(path)
		}
		return nil
	})
	if err != nil {
		return sourceTree{}, err
	}
	t.sum = hex.EncodeToString(h.Sum(nil))
	return t, nil
}

// entry hashes a jar by its bytes and a class directory by its files.
func (in *inputs) entry(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		t, err := in.tree(path, true)
		return t.sum, err
	}
	return in.file(path)
}

func (in *inputs) readClasspath() error {
	m := in.m
	if m.ClasspathFile == "" {
		return nil
	}
	file := m.Path(m.ClasspathFile)
	s, err := stamp(file)
	if err != nil {
		return fmt.Errorf("compile class path: %w", err)
	}
	// The list is parsed from the bytes that are hashed.
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("compile class path: %w", err)
	}
	sum := sha256.Sum256(data)
	in.classpathFile = hex.EncodeToString(sum[:])
	in.seen[file] = in.classpathFile + " " + s
	entries, err := classpathEntries(file, data)
	if err != nil {
		return err
	}
	looked := map[string]bool{}
	for _, e := range entries {
		sum, err := in.entry(e)
		if err != nil {
			return fmt.Errorf("build identity: compile class path entry %s: %w", e, err)
		}
		in.classpath = append(in.classpath, inputFile{e, sum})
		looked[e] = true
	}
	// javac follows the Class-Path of each jar's manifest, and of those
	// jars in turn.
	queue := slices.Clone(entries)
	for i := 0; i < len(queue); i++ {
		names, err := manifestClasspath(queue[i])
		if err != nil {
			return fmt.Errorf("build identity: the manifest of compile class path jar %s: %w", queue[i], err)
		}
		for _, p := range names {
			if looked[p] {
				continue
			}
			looked[p] = true
			st, err := os.Stat(p)
			// javac passes over a name that leads nowhere; its arriving
			// is a change.
			if err != nil {
				in.seen[p] = absent
				continue
			}
			var sum string
			if st.IsDir() {
				t, terr := in.tree(p, true)
				sum, err = t.sum, terr
			} else {
				sum, err = in.file(p)
			}
			if err != nil {
				return fmt.Errorf("build identity: %s, which the manifest of %s names: %w", p, queue[i], err)
			}
			in.named = append(in.named, inputFile{p, sum})
			queue = append(queue, p)
		}
	}
	return nil
}

// manifestClasspath is the files a jar's manifest adds to the class
// path. A directory, or a file that is no jar, adds none.
func manifestClasspath(jar string) ([]string, error) {
	st, err := os.Stat(jar)
	if err != nil || st.IsDir() {
		return nil, err
	}
	z, err := zip.OpenReader(jar)
	if errors.Is(err, zip.ErrFormat) {
		return nil, nil // javac reports it if it matters
	}
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var data []byte
	for _, f := range z.File {
		if !strings.EqualFold(f.Name, "META-INF/MANIFEST.MF") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		if data, err = io.ReadAll(r); err != nil {
			return nil, err
		}
	}
	// A header continues on the lines that begin with a space; only the
	// main section, up to the first empty line, has Class-Path.
	var value string
	collecting := false
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, len(data)+1)
	for lines.Scan() {
		l := lines.Text()
		if l == "" {
			break
		}
		if rest, ok := strings.CutPrefix(l, " "); ok {
			if collecting {
				value += rest
			}
			continue
		}
		name, v, _ := strings.Cut(l, ":")
		if collecting = strings.EqualFold(name, "Class-Path"); collecting {
			value = strings.TrimPrefix(v, " ")
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	base := &url.URL{Scheme: "file", Path: filepath.ToSlash(jar)}
	var out []string
	for _, name := range strings.Fields(value) {
		ref, err := url.Parse(name)
		if err != nil {
			return nil, fmt.Errorf("Class-Path entry %q: %w", name, err)
		}
		if u := base.ResolveReference(ref); u.Scheme == "file" && u.Path != "" {
			out = append(out, filepath.Clean(filepath.FromSlash(u.Path)))
		}
	}
	return out, nil
}

func (in *inputs) readJavacArgs() error {
	files, err := frontend.CheckJavacArgs(in.m.JavacArgs)
	if err != nil {
		return fmt.Errorf("build identity: %w", err)
	}
	// The identity records each named file by its name and content, not
	// its path, which is a machine's.
	in.javacArgs = slices.Clone(in.m.JavacArgs)
	recorded := map[int]bool{}
	for _, f := range files {
		sum, err := in.entry(f.Path)
		if err != nil {
			return fmt.Errorf("build identity: javac_args: %s: %w", in.m.JavacArgs[f.Arg], err)
		}
		if !recorded[f.Arg] {
			in.javacArgs[f.Arg] = f.Option
			recorded[f.Arg] = true
		}
		in.javacArgs[f.Arg] += " " + filepath.Base(f.Path) + ":" + sum
	}
	return nil
}

// readAbove hashes the lombok.config files in the directories above a
// source root: the processor reads them.
func (in *inputs) readAbove(root string) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	for up := 1; filepath.Dir(dir) != dir; up++ {
		dir = filepath.Dir(dir)
		p := filepath.Join(dir, "lombok.config")
		sum, err := in.optional(p)
		if err != nil {
			return err
		}
		if sum == absent {
			continue
		}
		if err := noImports(p); err != nil {
			return err
		}
		in.configs = append(in.configs, aboveFile{up, sum})
	}
	return nil
}

// noImports refuses a lombok.config that brings in another file, which
// would not be hashed.
func noImports(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for l := range strings.Lines(string(data)) {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "import" {
			return fmt.Errorf("%s imports another file (%s), which the build identity does not cover", path, strings.TrimSpace(l))
		}
	}
	return nil
}

// classpathPaths are the declared entries, for javac.
func (in *inputs) classpathPaths() []string {
	var out []string
	for _, e := range in.classpath {
		out = append(out, e.path)
	}
	return out
}

// javaSources are the files javac is to compile.
func (in *inputs) javaSources() []string {
	var out []string
	for _, t := range in.sources {
		out = append(out, t.java...)
	}
	sort.Strings(out)
	return out
}

// verify reads the inputs again and fails, naming them, if any path is
// not as it was when the identity was computed.
func (in *inputs) verify() error {
	const what = "an input changed while jago was converting it, so the output would not be what the build identity was computed from"
	again, err := resolve(in.m, in.own)
	if err != nil {
		return fmt.Errorf("%s (run jago again once the inputs are still): %w", what, err)
	}
	var changed []string
	for p, was := range in.seen {
		if again.seen[p] != was {
			changed = append(changed, p)
		}
	}
	for p := range again.seen {
		if _, ok := in.seen[p]; !ok {
			changed = append(changed, p)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	sort.Strings(changed)
	if n := len(changed); n > 8 {
		changed = append(changed[:8], fmt.Sprintf("and %d more", n-8))
	}
	return fmt.Errorf("%s (run jago again once the inputs are still):\n  %s", what, strings.Join(changed, "\n  "))
}
