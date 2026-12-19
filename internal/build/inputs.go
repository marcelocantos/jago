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
// hashed. javac and the loaders are held to it: they read only what was
// resolved and hashed, in the order recorded, and what cannot be held to
// that is refused. The identity and the conversion therefore cannot read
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
	jpa           string
	classpathFile string
	// declared are the class-path file's entries, which javac is handed.
	declared []string
	// classpath is the class path javac makes of them, in its order:
	// with what the jars' manifests name, and the names that lead
	// nowhere.
	classpath []inputFile
	javacArgs []string // as the identity records them
	sources   []sourceTree
	refs      []refInput
}

type inputFile struct{ path, sum string }

type sourceTree struct {
	sum string
	// files are every file hashed; java those of them javac is given.
	files, java []string
	// configs are the lombok.config files above the root, which the
	// processor reads for the sources under it.
	configs []aboveFile
}

type aboveFile struct {
	up  int
	sum string
}

// refInput is the files of one reference configuration: its working
// directory's hash and its witness facts'.
type refInput struct {
	dir, facts string
	// files are the hashed files of the working directory, by the path
	// they really are at.
	files map[string]bool
}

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
	if m.JPAWitness != "" {
		if in.jpa, err = in.file(m.Path(m.JPAWitness)); err != nil {
			return nil, fmt.Errorf("build identity: the JPA witness: %w", err)
		}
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
		if t.configs, err = in.readAbove(m.Path(r)); err != nil {
			return nil, fmt.Errorf("build identity: source root %s: %w", r, err)
		}
		in.sources = append(in.sources, t)
	}
	for _, rc := range m.ReferenceConfigs {
		var ref refInput
		if rc.Dir != "" {
			t, err := in.tree(m.Path(rc.Dir), false)
			if err != nil {
				return nil, fmt.Errorf("build identity: working directory of reference configuration %q: %w", rc.Name, err)
			}
			ref.dir, ref.files = t.sum, map[string]bool{}
			for _, f := range t.files {
				real, err := realPath(f)
				if err != nil {
					return nil, fmt.Errorf("build identity: working directory of reference configuration %q: %w", rc.Name, err)
				}
				ref.files[real] = true
			}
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
		t.files = append(t.files, path)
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
	if in.declared, err = classpathEntries(file, data); err != nil {
		return err
	}
	on := map[string]bool{}
	for _, e := range in.declared {
		if err := in.addClasspath(on, e, ""); err != nil {
			return err
		}
	}
	return nil
}

// addClasspath puts path on the class path as javac does: a jar is
// followed at once by what its manifest's Class-Path names, and that by
// what theirs name, ahead of the entries the list has later; a file
// already there, by the path it really is at, is passed over. namedBy is
// the jar whose manifest names path, or "" for a declared entry. javac
// reports the path it made of the declared entries, and the front end
// stops if it is not this one.
func (in *inputs) addClasspath(on map[string]bool, path, namedBy string) error {
	what := "compile class path entry " + path
	if namedBy != "" {
		what = path + ", which the manifest of " + namedBy + " names"
	}
	if err := in.apart(path); err != nil {
		return fmt.Errorf("build identity: %s: %w", what, err)
	}
	st, err := os.Stat(path)
	if namedBy != "" && errors.Is(err, fs.ErrNotExist) {
		// javac keeps a name that leads nowhere in its place; its
		// arriving is a change.
		in.seen[path] = absent
		if !on[path] {
			on[path] = true
			in.classpath = append(in.classpath, inputFile{path, absent})
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("build identity: %s: %w", what, err)
	}
	// A file passed over is hashed all the same: a link javac passes over
	// now is read if it is pointed elsewhere.
	sum, err := in.entry(path)
	if err != nil {
		return fmt.Errorf("build identity: %s: %w", what, err)
	}
	real, err := realPath(path)
	if err != nil {
		return fmt.Errorf("build identity: %s: %w", what, err)
	}
	if on[real] || !st.IsDir() && !javacReads(path) {
		return nil
	}
	on[real] = true
	in.classpath = append(in.classpath, inputFile{path, sum})
	names, err := manifestClasspath(path)
	if err != nil {
		return fmt.Errorf("build identity: the manifest of compile class path jar %s: %w", path, err)
	}
	for _, p := range names {
		if err := in.addClasspath(on, p, path); err != nil {
			return err
		}
	}
	return nil
}

// javacReads reports whether javac puts a file on its class path: a name
// that says it is an archive, or content that is one.
func javacReads(path string) bool {
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".jar" || ext == ".zip" {
		return true
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	z.Close()
	return true
}

// realPath is where path leads, absolute. A part that is not there stays
// as named.
func realPath(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) && filepath.Dir(path) != path {
		dir, err := realPath(filepath.Dir(path))
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, filepath.Base(path)), nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Abs(real)
}

// apart refuses an input that holds the output or work directory or is
// inside one: those are not hashed, and javac or a processor reads all of
// what it is given.
func (in *inputs) apart(path string) error {
	real, err := realPath(path)
	if err != nil {
		return err
	}
	for _, d := range in.own {
		own, err := realPath(d)
		if err != nil {
			return err
		}
		if within(own, real) || within(real, own) {
			return fmt.Errorf("it overlaps the build's output or work directory %s, which the build identity does not cover: move one of them", d)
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
		if err := in.apart(f.Path); err != nil {
			return fmt.Errorf("build identity: javac_args: %s: %w", in.m.JavacArgs[f.Arg], err)
		}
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
func (in *inputs) readAbove(root string) ([]aboveFile, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var configs []aboveFile
	for up := 1; filepath.Dir(dir) != dir; up++ {
		dir = filepath.Dir(dir)
		p := filepath.Join(dir, "lombok.config")
		sum, err := in.optional(p)
		if err != nil {
			return nil, err
		}
		if sum == absent {
			continue
		}
		if err := noImports(p); err != nil {
			return nil, err
		}
		configs = append(configs, aboveFile{up, sum})
	}
	return configs, nil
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

// searched are the class path's paths in javac's order.
func (in *inputs) searched() []string {
	out := []string{}
	for _, e := range in.classpath {
		out = append(out, e.path)
	}
	return out
}

// javaSources are the files javac is to compile: root by root as the
// manifest lists them, each in frontend.Walk's order. Never nil: a list
// that is empty says there is nothing to compile.
func (in *inputs) javaSources() []string {
	out := []string{}
	for _, t := range in.sources {
		out = append(out, t.java...)
	}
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
