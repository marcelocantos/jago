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

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/census"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["census"] = command{"measure what stands between each corpus service and conversion", runCensus}
}

func runCensus(args []string) error {
	fs := flag.NewFlagSet("census", flag.ContinueOnError)
	corpusPath := fs.String("corpus", "corpus/corpus.yaml", "the frozen corpus file")
	work := fs.String("work", "", "directory for checkouts and builds (required; use a directory under scratch-root)")
	out := fs.String("o", "docs/census", "directory for the report")
	jarFlag := fs.String("jar", "", "measure this one built jar and print its census (no corpus)")
	projectFlag := fs.String("project", "", "with -jar: the built checkout the jar came from; dependency jars compiled from it count as the application's own modules")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		return err
	}
	model, err := packs.LoadModel()
	if err != nil {
		return err
	}
	if *jarFlag != "" {
		app, err := appjar.Load(*jarFlag, nil)
		if err != nil {
			return err
		}
		var modules []string
		if *projectFlag != "" {
			project, err := census.ProjectClasses(*projectFlag)
			if err != nil {
				return err
			}
			modules = app.AdoptModules(census.OwnModule(project))
		}
		m := census.Measure(filepath.Base(*jarFlag), app, cat, model)
		m.Modules = modules
		data, _ := json.MarshalIndent(m, "", " ")
		fmt.Println(string(data))
		return nil
	}
	if *work == "" {
		return fmt.Errorf("census: -work is required")
	}
	corpus, err := census.LoadCorpus(*corpusPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(*out, "services"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(*work, 0o755); err != nil {
		return err
	}
	rep := &census.Report{NotMeasured: map[string]string{}}
	for i := range corpus.Services {
		s := &corpus.Services[i]
		if s.HeldOut {
			rep.HeldOut = append(rep.HeldOut, s.Name)
			continue
		}
		log, err := os.Create(filepath.Join(*work, s.Name+".log"))
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "census: %s\n", s.Name)
		jar, err := census.Fetch(s, *work, log)
		log.Close()
		if err != nil {
			rep.NotMeasured[s.Name] = err.Error()
			fmt.Fprintf(os.Stderr, "census: %s: not measured: %v\n", s.Name, err)
			continue
		}
		app, err := appjar.Load(jar, nil)
		if err != nil {
			rep.NotMeasured[s.Name] = err.Error()
			continue
		}
		project, err := census.ProjectClasses(census.Checkout(*work, s.Name))
		if err != nil {
			rep.NotMeasured[s.Name] = err.Error()
			continue
		}
		modules := app.AdoptModules(census.OwnModule(project))
		m := census.Measure(s.Name, app, cat, model)
		m.Modules = modules
		m.BootMajor = s.BootMajor
		rep.Services = append(rep.Services, m)
		data, _ := json.MarshalIndent(m, "", " ")
		if err := os.WriteFile(filepath.Join(*out, "services", s.Name+".json"), append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	sort.Slice(rep.Services, func(i, j int) bool { return rep.Services[i].Name < rep.Services[j].Name })
	sort.Strings(rep.HeldOut)
	census.Aggregate(rep)
	// The summary file leaves the per-service detail to services/.
	summary := *rep
	summary.Services = nil
	data, _ := json.MarshalIndent(summary, "", " ")
	if err := os.WriteFile(filepath.Join(*out, "report.json"), append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "report.md"), []byte(rep.Markdown(version, len(model.Types))), 0o644); err != nil {
		return err
	}
	fmt.Println(rep.Verdict.Statement)
	if len(rep.NotMeasured) > 0 {
		return fmt.Errorf("census: %d services could not be measured (listed in the report)", len(rep.NotMeasured))
	}
	return nil
}
