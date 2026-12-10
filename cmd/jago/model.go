// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
)

func init() {
	commands["model"] = command{"build the typed model of an application and report what it could not attach", runModel}
}

// modelReport is what `jago model` prints.
type modelReport struct {
	Classes           int                `json:"classes"`
	ClassesWithSource int                `json:"classes_with_source"`
	Methods           int                `json:"methods"`
	MethodsWithTree   int                `json:"methods_with_tree"`
	MethodsImplicit   int                `json:"methods_compiler_generated"`
	MethodsBytecode   int                `json:"methods_bytecode_only"`
	Frontend          *frontend.Summary  `json:"frontend,omitempty"`
	CallsCrossChecked int                `json:"source_calls_cross_checked"`
	CallsNotInClass   []string           `json:"source_calls_not_in_bytecode"`
	Diagnostics       []model.Diagnostic `json:"diagnostics"`
}

func runModel(args []string) error {
	fs := flag.NewFlagSet("model", flag.ContinueOnError)
	cpFile := fs.String("classpath-file", "", "file listing the compile class path (needed with sources)")
	work := fs.String("work", "", "work directory for the exported trees (required with sources)")
	release := fs.String("release", "", "javac --release value")
	var javacArgs multiFlag
	fs.Var(&javacArgs, "javac-arg", "an extra javac argument the application's build uses (repeatable), such as -Amapstruct.defaultComponentModel=spring")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago model [flags] <app.jar> [source root ...]")
		fmt.Fprintln(fs.Output(), "With no source roots the model is built from class files alone.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() < 1 {
		fs.Usage()
		return fmt.Errorf("model: no application given")
	}
	m, sum, err := buildModel(fs.Arg(0), fs.Args()[1:], *cpFile, *work, *release, javacArgs)
	if err != nil {
		return err
	}
	rep := modelReport{Classes: len(m.Names), Frontend: sum, Diagnostics: m.Diagnostics}
	for _, n := range m.Names {
		c := m.Classes[n]
		if c.Tree != nil {
			rep.ClassesWithSource++
		}
		for _, meth := range c.Methods {
			rep.Methods++
			switch {
			case meth.Tree != nil:
				rep.MethodsWithTree++
			case meth.Implicit:
				rep.MethodsImplicit++
			default:
				rep.MethodsBytecode++
			}
		}
	}
	rep.CallsCrossChecked, rep.CallsNotInClass = m.CrossCheck()
	if rep.CallsNotInClass == nil {
		rep.CallsNotInClass = []string{}
	}
	if rep.Diagnostics == nil {
		rep.Diagnostics = []model.Diagnostic{}
	}
	data, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(data))
	if sum != nil && len(sum.Unresolved) > 0 {
		return fmt.Errorf("model: javac left %d expressions or calls unresolved", len(sum.Unresolved))
	}
	if n := m.Errors(); n > 0 {
		return fmt.Errorf("model: %d diagnostics are errors", n)
	}
	if len(rep.CallsNotInClass) > 0 {
		return fmt.Errorf("model: %d source calls are not in the compiled classes", len(rep.CallsNotInClass))
	}
	return nil
}

// buildModel loads the application and, when source roots are given,
// runs the front end over them.
func buildModel(jar string, roots []string, cpFile, work, release string, javacArgs []string) (*model.Model, *frontend.Summary, error) {
	app, err := appjar.Load(jar, nil)
	if err != nil {
		return nil, nil, err
	}
	if len(roots) == 0 {
		return model.Build(app, nil), nil, nil
	}
	if release == "" {
		// Compile for the Java release the application was built for:
		// javac resolves overloads against that release's class
		// library, and a newer one can pick a method the built jar
		// does not call.
		major := 0
		for _, name := range app.AppClasses() {
			if v := int(app.Classes[name].Class.Major); v > major {
				major = v
			}
		}
		if major >= 52 {
			release = fmt.Sprint(major - 44)
		}
	}
	if work == "" {
		return nil, nil, fmt.Errorf("a -work directory is required with sources")
	}
	var cp []string
	if cpFile != "" {
		if cp, err = readClasspath(cpFile); err != nil {
			return nil, nil, err
		}
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return nil, nil, err
	}
	trees := work + "/trees"
	sum, err := frontend.Export(&frontend.Args{SourceRoots: roots, Classpath: cp, OutDir: trees, WorkDir: work, Release: release, JavacArgs: javacArgs})
	if err != nil {
		return nil, nil, err
	}
	units, err := frontend.Load(trees)
	if err != nil {
		return nil, nil, err
	}
	return model.Build(app, units), sum, nil
}

// multiFlag is a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string { return fmt.Sprint([]string(*m)) }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
