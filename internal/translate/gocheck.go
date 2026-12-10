// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// The type check of the emitted package.
//
// The translator expands pack templates as text and writes Go that
// javac never saw, so a construct it mis-encodes can produce Go that
// does not compile. Translate type-checks what it emitted with go/types
// against the runtime's own source and turns each error into a
// diagnostic on the Java method whose Go holds it, re-emitting that
// method as a stub (see the loop in Translate). The check needs the Go
// source of the runtime packages: Args.RuntimeDir, or this repository's
// rt directory when the translator runs from its own checkout. Without
// either the package is only parsed.

// jagoModule is the module path packs and the runtime use to import
// one another in this repository.
const jagoModule = "github.com/marcelocantos/jago"

// runtimeDir is the directory that holds rt/java: Args.RuntimeDir, else
// the checkout this package was built from, else "".
func (args *Args) runtimeDir() string {
	if args.RuntimeDir != "" {
		return args.RuntimeDir
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..")
	if st, err := os.Stat(filepath.Join(dir, "rt", "java")); err == nil && st.IsDir() {
		return dir
	}
	return ""
}

// srcCache holds the type-checked packages of directories, shared by
// every Translate in the process: the runtime is large and does not
// change under a running translator.
var srcCache struct {
	sync.Mutex
	fset *token.FileSet
	std  types.Importer
	pkgs map[string]*types.Package // by directory and stamp
}

func initSrcCache() {
	if srcCache.fset == nil {
		srcCache.fset = token.NewFileSet()
		srcCache.std = importer.ForCompiler(srcCache.fset, "source", nil)
		srcCache.pkgs = map[string]*types.Package{}
	}
}

// pkgImporter resolves the imports of the emitted package: paths under
// the output module (and this repository's own module path) are
// directories of the runtime, the rest is the standard library.
type pkgImporter struct {
	module  string
	root    string
	overlay map[string]string
}

func (im *pkgImporter) dirOf(path string) string {
	rel := ""
	switch {
	case strings.HasPrefix(path, im.module+"/"):
		rel = strings.TrimPrefix(path, im.module+"/")
	case strings.HasPrefix(path, jagoModule+"/"):
		rel = strings.TrimPrefix(path, jagoModule+"/")
	default:
		return ""
	}
	if d, ok := im.overlay[rel]; ok {
		return d
	}
	return filepath.Join(im.root, rel)
}

func (im *pkgImporter) Import(path string) (*types.Package, error) {
	dir := im.dirOf(path)
	if dir == "" {
		return srcCache.std.Import(path)
	}
	bp, err := build.Default.ImportDir(dir, 0)
	if err != nil {
		return nil, fmt.Errorf("the runtime package %s: %w", path, err)
	}
	var stamp strings.Builder
	stamp.WriteString(dir)
	for _, name := range bp.GoFiles {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
			fmt.Fprintf(&stamp, "|%s:%d:%d", name, st.Size(), st.ModTime().UnixNano())
		}
	}
	key := stamp.String()
	if p, ok := srcCache.pkgs[key]; ok {
		return p, nil
	}
	var files []*ast.File
	for _, name := range bp.GoFiles {
		f, err := parser.ParseFile(srcCache.fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("the runtime package %s: %w", path, err)
		}
		files = append(files, f)
	}
	// Errors inside a runtime package are not the emitted code's: the
	// package is used as far as it type-checks. (Another maker's
	// half-edited package must not stub every method of the app.)
	conf := &types.Config{Importer: im, Error: func(error) {}, FakeImportC: true}
	pkg, _ := conf.Check(path, srcCache.fset, files, nil)
	srcCache.pkgs[key] = pkg
	return pkg, nil
}

// goError is one error of the emitted package, at a file and line.
type goError struct {
	file string
	line int
	msg  string
}

// typeCheck type-checks the files of the emitted package (name to
// source) and returns the errors in files and line order. A nil slice
// and ok = false means the runtime is not available to check against.
func (tr *translator) typeCheck(files map[string][]byte) (errs []goError, ok bool) {
	root := tr.args.runtimeDir()
	if root == "" {
		return nil, false
	}
	srcCache.Lock()
	defer srcCache.Unlock()
	initSrcCache()
	var names []string
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var asts []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(srcCache.fset, "emitted/"+n, files[n], parser.SkipObjectResolution)
		if err != nil {
			// The parse errors were reported by the caller; what does not
			// parse cannot be type-checked.
			return nil, false
		}
		asts = append(asts, f)
	}
	im := &pkgImporter{module: tr.args.Module, root: root, overlay: tr.args.RuntimeOverlay}
	conf := &types.Config{
		Importer:    im,
		FakeImportC: true,
		Error: func(err error) {
			if te, isTypes := err.(types.Error); isTypes {
				pos := te.Fset.Position(te.Pos)
				errs = append(errs, goError{file: strings.TrimPrefix(pos.Filename, "emitted/"), line: pos.Line, msg: te.Msg})
				return
			}
			errs = append(errs, goError{msg: err.Error()})
		},
	}
	conf.Check(tr.args.Module+"/"+tr.pkg, srcCache.fset, asts, nil)
	sort.SliceStable(errs, func(i, j int) bool {
		if errs[i].file != errs[j].file {
			return errs[i].file < errs[j].file
		}
		return errs[i].line < errs[j].line
	})
	return errs, true
}
