// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
)

// CheckBuild compiles the emitted package and returns what the Go
// compiler rejects as diagnostics of kind "go-build". The translator
// expands pack templates as text; a template that names a method its
// receiver's Go type lacks, or passes an argument of the wrong type,
// is accepted by Translate and found here. Each diagnostic names the
// generated file and line, the Java class and (when the line is in a
// method's Go function) the Java method, so the model entry at fault
// is the template of a member that method calls.
//
// moduleDir is the root of the Go module that provides the runtime
// packages under the module path given to Translate (this repository,
// for the packs it ships). The package is built in a scratch module
// under workDir that replaces that module path with moduleDir; the
// scratch module is removed afterwards. It needs the go tool.
func CheckBuild(args *Args, res *Result, moduleDir, workDir string) ([]Diagnostic, error) {
	pkg := args.Package
	if pkg == "" {
		pkg = "app"
	}
	root, err := os.MkdirTemp(workDir, "jago-gobuild-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	moduleDir, err = filepath.Abs(moduleDir)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, pkg)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for name, src := range res.Files {
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o644); err != nil {
			return nil, err
		}
	}
	// The scratch module borrows the runtime module's requirements, so
	// nothing is downloaded.
	gomod, err := os.ReadFile(filepath.Join(moduleDir, "go.mod"))
	if err != nil {
		return nil, fmt.Errorf("translate: %s is not a Go module: %w", moduleDir, err)
	}
	var mod bytes.Buffer
	mod.WriteString("module jagocheck\n\n")
	inRequire := false
	for _, line := range strings.Split(string(gomod), "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "go "):
			mod.WriteString(line + "\n\nrequire " + args.Module + " v0.0.0\n\nreplace " + args.Module + " => " + moduleDir + "\n\n")
		case strings.HasPrefix(t, "require ("):
			inRequire = true
			mod.WriteString(line + "\n")
		case inRequire:
			mod.WriteString(line + "\n")
			if t == ")" {
				inRequire = false
			}
		case strings.HasPrefix(t, "require "):
			mod.WriteString(line + "\n")
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), mod.Bytes(), 0o644); err != nil {
		return nil, err
	}
	if sum, err := os.ReadFile(filepath.Join(moduleDir, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(root, "go.sum"), sum, 0o644); err != nil {
			return nil, err
		}
	}
	cmd := child.Command("go", "build", "-gcflags=-e", "./"+pkg)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil, nil
	}
	if _, isExit := err.(*exec.ExitError); !isExit {
		return nil, fmt.Errorf("translate: go build: %w", err)
	}

	// Which Java method each Go function is.
	byGo := map[string]string{}
	for key, s := range res.Symbols.Methods {
		byGo[s.GoName] = key
	}
	type span struct {
		from, to int
		name     string
	}
	spans := map[string][]span{}
	fset := token.NewFileSet()
	for name, src := range res.Files {
		f, perr := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if perr != nil {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				spans[name] = append(spans[name], span{fset.Position(fd.Pos()).Line, fset.Position(fd.End()).Line, fd.Name.Name})
			}
		}
	}
	classOf := map[string]string{}
	for class, s := range res.Symbols.Classes {
		if _, seen := classOf[s.File]; !seen || class < classOf[s.File] {
			classOf[s.File] = class
		}
	}
	lineRe := regexp.MustCompile(`^(?:\./)?` + regexp.QuoteMeta(pkg) + `/([^:]+):(\d+):(?:\d+:)? (.*)$`)
	var diags []Diagnostic
	matched := false
	for _, line := range strings.Split(string(out), "\n") {
		m := lineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		matched = true
		n, _ := strconv.Atoi(m[2])
		d := Diagnostic{File: m[1], Line: n, Class: classOf[m[1]], Kind: "go-build", Message: m[3]}
		for _, s := range spans[m[1]] {
			if n >= s.from && n <= s.to {
				base := strings.TrimSuffix(strings.TrimSuffix(s.name, "__impl"), "__proxy")
				if key, ok := byGo[base]; ok {
					d.Method = key
				} else {
					d.Message += " (in Go func " + s.name + ")"
				}
			}
		}
		diags = append(diags, d)
	}
	if !matched {
		return nil, fmt.Errorf("translate: go build failed:\n%s", out)
	}
	sort.SliceStable(diags, func(i, j int) bool {
		if diags[i].File != diags[j].File {
			return diags[i].File < diags[j].File
		}
		return diags[i].Line < diags[j].Line
	})
	return diags, nil
}
