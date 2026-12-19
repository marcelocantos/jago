// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/decisions"
)

// identityProject is a manifest over files of its own: everything
// Identity reads is there.
func identityProject(t *testing.T) (*Manifest, string) {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, "app.jar"), "jar")
	put(t, filepath.Join(dir, "lib", "spring-web-7.0.3.jar"), "web")
	put(t, filepath.Join(dir, "classes", "shop", "Order.class"), "order")
	put(t, filepath.Join(dir, "src", "shop", "Order.java"), "class Order {}")
	put(t, filepath.Join(dir, "classpath.txt"), filepath.Join(dir, "lib", "spring-web-7.0.3.jar")+"\n"+filepath.Join(dir, "classes")+"\n")
	return &Manifest{Name: "seed", GoModule: "example.com/seed", Jar: "app.jar", ClasspathFile: "classpath.txt",
		SourceRoots: []string{"src"}, Facts: "facts", ReferenceConfigs: []ReferenceConfig{{Name: "default"}},
		Release: "17", dir: dir}, dir
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func identityOf(t *testing.T, m *Manifest) string {
	t.Helper()
	id, err := Identity(m, "test", &decisions.File{})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestIdentityCoversEveryOutputInput: every input that changes the
// generated program changes the build identity (second review, finding
// 6): the binary's name, and each class-path entry's name and content,
// whether it is a jar or a class directory, reached directly or through
// a link. The same files at another machine's paths do not.
func TestIdentityCoversEveryOutputInput(t *testing.T) {
	t.Parallel()
	m, dir := identityProject(t)
	last := identityOf(t, m)
	changed := func(what string) {
		t.Helper()
		id := identityOf(t, m)
		if id == last {
			t.Errorf("%s left the identity unchanged", what)
		}
		last = id
	}
	cp := filepath.Join(dir, "classpath.txt")

	m.Name = "seed2"
	changed("renaming the binary")

	put(t, filepath.Join(dir, "lib", "spring-web-7.0.3.jar"), "other bytes")
	changed("a dependency with the same name and other bytes")

	put(t, filepath.Join(dir, "classes", "shop", "Order.class"), "order2")
	changed("an edited class in a class directory")

	put(t, filepath.Join(dir, "classes", "shop", "Line.class"), "line")
	changed("a new class in a class directory")

	shared := filepath.Join(dir, "shared")
	put(t, filepath.Join(shared, "Money.class"), "money")
	if err := os.Symlink(shared, filepath.Join(dir, "classes", "money")); err != nil {
		t.Fatal(err)
	}
	changed("a linked package directory")
	put(t, filepath.Join(shared, "Money.class"), "money2")
	changed("an edit behind a linked package directory")

	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.CopyFS(moved, os.DirFS(filepath.Join(dir, "lib"))); err != nil {
		t.Fatal(err)
	}
	put(t, cp, filepath.Join(moved, "spring-web-7.0.3.jar")+"\n"+filepath.Join(dir, "classes")+"\n")
	if identityOf(t, m) != last {
		t.Error("the same jar at another machine's path changed the identity")
	}

	if err := os.Rename(filepath.Join(moved, "spring-web-7.0.3.jar"), filepath.Join(moved, "spring-web-7.0.4.jar")); err != nil {
		t.Fatal(err)
	}
	put(t, cp, filepath.Join(moved, "spring-web-7.0.4.jar")+"\n"+filepath.Join(dir, "classes")+"\n")
	changed("another version of a class-path jar")

	// Facts not witnessed yet are a state of their own.
	put(t, filepath.Join(dir, "facts", "default.json"), "{}")
	changed("the witness facts arriving")
}

// TestIdentityRefusesUnreadableInputs: an input that cannot be read, or
// that javac would read differently from the identity, stops the build
// by name. It never becomes a placeholder that two builds share.
func TestIdentityRefusesUnreadableInputs(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	lock := func(t *testing.T, p string) {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(p, 0o755) })
	}
	cp := func(t *testing.T, dir, body string) { put(t, filepath.Join(dir, "classpath.txt"), body) }
	for _, tc := range []struct {
		name, want string
		break_     func(t *testing.T, m *Manifest, dir string)
	}{
		{"relative class-path entry", "not an absolute path", func(t *testing.T, m *Manifest, dir string) { cp(t, dir, "lib/spring-web-7.0.3.jar\n") }},
		{"missing class-path entry", "gone.jar", func(t *testing.T, m *Manifest, dir string) { cp(t, dir, filepath.Join(dir, "gone.jar")) }},
		{"class-path wildcard", "lib/*", func(t *testing.T, m *Manifest, dir string) { cp(t, dir, filepath.Join(dir, "lib")+"/*") }},
		{"unreadable class-path jar", "spring-web", func(t *testing.T, m *Manifest, dir string) {
			lock(t, filepath.Join(dir, "lib", "spring-web-7.0.3.jar"))
		}},
		{"unreadable class directory", "shop", func(t *testing.T, m *Manifest, dir string) { lock(t, filepath.Join(dir, "classes", "shop")) }},
		{"unreadable class in a directory", "Order.class", func(t *testing.T, m *Manifest, dir string) {
			lock(t, filepath.Join(dir, "classes", "shop", "Order.class"))
		}},
		{"dangling link in a class directory", "dangling", func(t *testing.T, m *Manifest, dir string) {
			if err := os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, "classes", "dangling")); err != nil {
				t.Fatal(err)
			}
		}},
		{"link cycle in a class directory", "above it", func(t *testing.T, m *Manifest, dir string) {
			if err := os.Symlink(filepath.Join(dir, "classes"), filepath.Join(dir, "classes", "shop", "again")); err != nil {
				t.Fatal(err)
			}
		}},
		{"missing class-path file", "classpath.txt", func(t *testing.T, m *Manifest, dir string) { os.Remove(filepath.Join(dir, "classpath.txt")) }},
		{"missing jar", "app.jar", func(t *testing.T, m *Manifest, dir string) { os.Remove(filepath.Join(dir, "app.jar")) }},
		{"missing source root", "source root", func(t *testing.T, m *Manifest, dir string) { m.SourceRoots = []string{"nope"} }},
		{"unreadable source", "Order.java", func(t *testing.T, m *Manifest, dir string) { lock(t, filepath.Join(dir, "src", "shop", "Order.java")) }},
		{"missing working directory", "working directory", func(t *testing.T, m *Manifest, dir string) { m.ReferenceConfigs[0].Dir = "nope" }},
		{"unreadable witness facts", "witness facts", func(t *testing.T, m *Manifest, dir string) {
			put(t, filepath.Join(dir, "facts", "default.json"), "{}")
			lock(t, filepath.Join(dir, "facts", "default.json"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, dir := identityProject(t)
			identityOf(t, m)
			tc.break_(t, m, dir)
			id, err := Identity(m, "test", &decisions.File{})
			if err == nil {
				t.Fatalf("identity %s from an input that cannot be read", id)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not name %q", err, tc.want)
			}
		})
	}
}

// TestConverterSourcesCoverTheBinary holds the embedded sources to what
// cmd/jago is compiled from, as go list reports it, and checks that a
// change to each one of those files changes the converter digest. A new
// package or go:embed outside jago.ConverterSources fails here.
func TestConverterSourcesCoverTheBinary(t *testing.T) {
	t.Parallel()
	cmd := child.Command("go", "list", "-deps", "-json=ImportPath,Dir,Module,GoFiles,CgoFiles,CFiles,HFiles,SFiles,SysoFiles,EmbedFiles,IgnoredGoFiles,IgnoredOtherFiles", "./cmd/jago")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	trees := map[string]fstest.MapFS{}
	for dir, tree := range converterFiles() {
		m := fstest.MapFS{}
		if err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(tree, p)
			m[p] = &fstest.MapFile{Data: data}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		trees[dir] = m
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || len(info.Deps) == 0 {
		t.Fatal("no build information")
	}
	digest := func() string {
		as := map[string]fs.FS{}
		for dir, m := range trees {
			as[dir] = m
		}
		d, err := converterDigest("go-test", info, as)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	base := digest()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for dec := json.NewDecoder(strings.NewReader(string(out))); dec.More(); {
		var p struct {
			Dir    string
			Module *struct{ Main bool }

			GoFiles, CgoFiles, CFiles, HFiles, SFiles, SysoFiles, EmbedFiles, IgnoredGoFiles, IgnoredOtherFiles []string
		}
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		if p.Module == nil || !p.Module.Main {
			continue
		}
		rel, err := filepath.Rel(root, p.Dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range slices.Concat(p.GoFiles, p.CgoFiles, p.CFiles, p.HFiles, p.SFiles, p.SysoFiles, p.EmbedFiles, p.IgnoredGoFiles, p.IgnoredOtherFiles) {
			f = path.Join(filepath.ToSlash(rel), f)
			// rt embeds its own tests and test data, which no build
			// uses.
			if !strings.HasSuffix(f, "_test.go") && !strings.Contains(f, "/testdata/") {
				files = append(files, f)
			}
		}
	}
	slices.Sort(files)
	files = slices.Compact(files)
	for _, f := range files {
		tree, name := "", f
		if rest, ok := strings.CutPrefix(f, "rt/"); ok && trees["rt"][rest] != nil {
			tree, name = "rt", rest
		}
		have := trees[tree][name]
		if have == nil {
			t.Errorf("%s is part of cmd/jago and not part of the converter digest: add it to jago.ConverterSources", f)
			continue
		}
		disk, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		if string(disk) != string(have.Data) {
			t.Errorf("%s: the embedded copy is not the file this test was built from", f)
		}
		trees[tree][name] = &fstest.MapFile{Data: append(slices.Clone(have.Data), '\n')}
		if digest() == base {
			t.Errorf("an edit to %s left the converter digest unchanged", f)
		}
		trees[tree][name] = have
	}
	// The findings' own cases, so that the check cannot pass over an
	// empty list.
	for _, want := range []string{"internal/model/model.go", "internal/frontend/frontend.go", "internal/frontend/java/jago/frontend/ExportPlugin.java",
		"internal/spring/scan.go", "internal/closure/closure.go", "internal/gen/support/web.go.tmpl", "internal/translate/translate.go", "go.sum"} {
		if !slices.Contains(files, want) {
			t.Errorf("go list did not report %s", want)
		}
	}
	t.Logf("%d files of cmd/jago, each one changes the converter digest", len(files))

	// The toolchain and a dependency go.sum does not pin count too.
	if d, _ := converterDigest("go-other", info, map[string]fs.FS{"": trees[""], "rt": trees["rt"]}); d == base {
		t.Error("another Go toolchain left the converter digest unchanged")
	}
	other := *info
	other.Deps = slices.Clone(info.Deps)
	dep := *other.Deps[0]
	dep.Version, dep.Sum = "v9.9.9", "h1:other="
	other.Deps[0] = &dep
	if d, err := converterDigest("go-test", &other, map[string]fs.FS{"": trees[""], "rt": trees["rt"]}); err != nil || d == base {
		t.Errorf("another version of %s left the converter digest unchanged (%v)", dep.Path, err)
	}
	dep.Replace = &debug.Module{Path: "../fork"}
	if _, err := converterDigest("go-test", &other, map[string]fs.FS{"": trees[""], "rt": trees["rt"]}); err == nil {
		t.Error("a dependency replaced by a directory was identified")
	}
	// Tests and test data are not part of the converter.
	with := maps.Clone(trees[""])
	with["internal/build/identity_test.go"] = &fstest.MapFile{Data: []byte("x")}
	with["internal/build/testdata/x"] = &fstest.MapFile{Data: []byte("x")}
	if d, _ := converterDigest("go-test", info, map[string]fs.FS{"": with, "rt": trees["rt"]}); d != base {
		t.Error("a test file changed the converter digest")
	}
}
