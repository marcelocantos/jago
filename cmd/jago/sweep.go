// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["sweep"] = command{"list every point where code can enter or be chosen by name", runSweep}
}

func runSweep(args []string) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	out := fs.String("o", "", "write the report to this file (default: standard output)")
	summary := fs.Bool("summary", false, "print only the summary")
	strict := fs.Bool("strict-lifecycle", false, "after writing the report, fail on missing or uncertain evidence, unresolved hosts or observed lifecycle mismatches (requires -facts)")
	strictScheduled := fs.Bool("strict-scheduled", false, "after writing the report, fail on missing or incomplete schedule evidence or unmatched registrations (requires -facts)")
	anyBuild := fs.Bool("facts-from-another-build", false, "accept witness facts recorded from a jar with a different SHA-256 (another build of the same revision); the report is then only as good as that claim")
	var facts stringList
	fs.Var(&facts, "facts", "witness facts of a boot of this jar (repeatable). Keep witnessed-only classes and compare lifecycle registrations with static participants")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago sweep [flags] <app.jar | classes directory> [dependency.jar ...]")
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
		return fmt.Errorf("sweep: no application given")
	}
	if *strict && len(facts) == 0 {
		return fmt.Errorf("sweep: -strict-lifecycle requires -facts")
	}
	if *strictScheduled && len(facts) == 0 {
		return fmt.Errorf("sweep: -strict-scheduled requires -facts")
	}
	witnessed, err := witnessedBeans(facts, fs.Arg(0), *anyBuild)
	if err != nil {
		return err
	}
	rep, err := sweepApp(fs.Arg(0), fs.Args()[1:], witnessed)
	if err != nil {
		return err
	}
	var v any = rep
	if *summary {
		v = rep.Summary
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(data)
	} else {
		err = os.WriteFile(*out, data, 0o644)
	}
	if err == nil && *strict {
		for _, boot := range rep.Summary.Lifecycle {
			if boot.Mismatches+boot.Problems+boot.Unresolved+boot.Uncertain > 0 {
				return fmt.Errorf("sweep: lifecycle %s has %d mismatches, %d problems, %d uncertain rows and %d unresolved hosts", boot.Config, boot.Mismatches, boot.Problems, boot.Uncertain, boot.Unresolved)
			}
		}
	}
	if err == nil && *strictScheduled {
		for _, boot := range rep.Summary.Scheduled {
			if boot.Mismatches+boot.Problems+boot.Unresolved > 0 {
				return fmt.Errorf("sweep: scheduled %s has %d mismatches, %d problems and %d unresolved hosts", boot.Config, boot.Mismatches, boot.Problems, boot.Unresolved)
			}
		}
	}
	return err
}

// stringList is a repeatable string flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

// Keep each boot separate, even if it recorded no beans or predates
// lifecycle recording.
func witnessedBeans(files []string, jar string, anyBuild bool) (*sweep.Facts, error) {
	out := &sweep.Facts{}
	digest := ""
	if len(files) > 0 && !anyBuild {
		info, err := os.Stat(jar)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			digest, err = witness.JarSHA256(jar)
			if err != nil {
				return nil, err
			}
		}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var facts witness.Facts
		if err := json.Unmarshal(data, &facts); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		// Facts describe the jar they were recorded from.
		if digest != "" && facts.JarSHA256 == "" {
			return nil, fmt.Errorf("%s has no jar SHA-256: boot this jar with jago witness, or pass -facts-from-another-build", file)
		}
		if digest != "" && facts.JarSHA256 != digest {
			return nil, fmt.Errorf("%s was recorded from a jar with SHA-256 %s, not from %s (%s): boot this jar with jago witness, or pass -facts-from-another-build", file, facts.JarSHA256, jar, digest)
		}
		config := facts.Config
		if config == "" {
			config = filepath.Base(file)
		}
		out.Boots = append(out.Boots, sweep.Boot{Config: config, Lifecycle: facts.Lifecycle, Scheduled: facts.Scheduled})
		internal := func(class string) string { return strings.ReplaceAll(class, ".", "/") }
		names := make([]string, 0, len(facts.Beans))
		for name := range facts.Beans {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			bean := facts.Beans[name]
			w := sweep.Witnessed{Config: config, Bean: name, Type: internal(bean.Type)}
			w.ProductClassArgument = bean.ProductClassArgument
			if bean.DefinitionClass != "" && bean.DefinitionClass != bean.Type {
				w.DefinitionClass = internal(bean.DefinitionClass)
			}
			if factory, ok := facts.Beans[bean.FactoryBean]; ok {
				w.FactoryType = internal(factory.Type)
			}
			out.Beans = append(out.Beans, w)
		}
	}
	return out, nil
}

func sweepApp(path string, extra []string, witnessed *sweep.Facts) (*sweep.Report, error) {
	app, err := appjar.Load(path, extra)
	if err != nil {
		return nil, err
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		return nil, err
	}
	model, err := packs.LoadModel()
	if err != nil {
		return nil, err
	}
	return sweep.RunWithFacts(app, cat, model, *witnessed), nil
}
