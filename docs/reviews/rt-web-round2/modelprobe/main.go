//go:build jagoreview

// Command modelprobe translates review2.Wide with the frozen jago
// translator and reports whether the emitted Go builds, plus which
// modelled members the class referenced.
//
//	GOWORK=off go run -tags jagoreview . -lib <recorder install lib> -src <review2 dir> -out <dir>
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/packs"
)

func main() {
	lib := flag.String("lib", "", "recorder install lib directory")
	src := flag.String("src", "", "directory of review2/*.java")
	out := flag.String("out", "", "work directory")
	flag.Parse()
	if *lib == "" || *src == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "need -lib, -src and -out")
		os.Exit(2)
	}
	jars, err := filepath.Glob(filepath.Join(*lib, "*.jar"))
	if err != nil || len(jars) == 0 {
		fail(fmt.Errorf("no jars in %s: %v", *lib, err))
	}
	sort.Strings(jars)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	trees := filepath.Join(*out, "trees")
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{*src},
		Classpath:   jars,
		OutDir:      trees,
		WorkDir:     filepath.Join(*out, "javac"),
		Release:     "17",
	})
	if err != nil {
		fail(err)
	}
	if len(sum.Unresolved) > 0 {
		fmt.Printf("unresolved %d\n", len(sum.Unresolved))
		for _, u := range sum.Unresolved {
			fmt.Printf("  unresolved %s\n", u)
		}
	}
	units, err := frontend.Load(trees)
	if err != nil {
		fail(err)
	}
	app, err := appjar.Load(filepath.Join(*out, "javac", "classes"), jars)
	if err != nil {
		fail(err)
	}
	m := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		fail(err)
	}
	var classes []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, "review2/") && m.Classes[n].Tree != nil {
			classes = append(classes, n)
		}
	}
	sort.Strings(classes)
	fmt.Printf("classes %s\n", strings.Join(classes, " "))
	args := &translate.Args{Model: m, Packs: pm, Module: "github.com/marcelocantos/jago", Classes: classes}
	res, err := translate.Translate(args)
	if err != nil {
		fail(err)
	}
	for _, d := range res.Diagnostics {
		fmt.Printf("diagnostic %s\n", d)
	}
	root, err := filepath.Abs(".")
	if err != nil {
		fail(err)
	}
	diags, err := translate.CheckBuild(args, res, root, *out)
	if err != nil {
		fail(err)
	}
	for _, d := range diags {
		fmt.Printf("build %s\n", d)
	}
	used := map[string]bool{}
	for _, n := range classes {
		entry := app.Classes[n]
		if entry == nil || entry.Class == nil {
			continue
		}
		for _, meth := range entry.Class.Methods {
			if meth.Code == nil {
				continue
			}
			for _, ref := range meth.Code.Refs {
				owner := ref.Member.Owner
				if owner == "" {
					continue
				}
				if strings.Contains(owner, "springframework") || strings.Contains(owner, "jackson") || strings.Contains(owner, "servlet") {
					used[owner+"."+ref.Member.Name] = true
				}
			}
		}
	}
	names := make([]string, 0, len(used))
	for n := range used {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("members %d\n", len(names))
	for _, n := range names {
		fmt.Printf("  %s\n", n)
	}
	if len(res.Diagnostics) > 0 || len(diags) > 0 {
		os.Exit(1)
	}
	fmt.Println("MODELPROBE_OK")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
