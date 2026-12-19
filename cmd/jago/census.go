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
	"sync"
	"time"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/census"
	"github.com/marcelocantos/jago/packs"
)

func init() {
	commands["census"] = command{"measure what stands between each corpus service and conversion", runCensus}
}

func runCensus(args []string) error {
	fs := flag.NewFlagSet("census", flag.ContinueOnError)
	corpusPath := fs.String("corpus", "corpus/corpus.yaml", "the frozen corpus file") // config:ok: the corpus file
	work := fs.String("work", "", "directory for checkouts and builds (required; use a directory under scratch-root)")
	out := fs.String("o", "docs/census", "directory for the report")
	jarFlag := fs.String("jar", "", "measure this one built jar and print its census (no corpus)")
	parallel := fs.Int("j", defaultCensusParallel, "how many services to measure at once")
	onlyFlag := fs.String("only", "", "measure only these corpus services (comma-separated), print each one's census and write no report")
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
			modules = app.AdoptClasses(func(class string) bool { return project[class] })
		}
		m := census.Measure(filepath.Base(*jarFlag), app, cat, model, nil)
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
	if *onlyFlag != "" {
		return runCensusOnly(corpus, strings.Split(*onlyFlag, ","), *work)
	}
	if err := os.MkdirAll(filepath.Join(*out, "services"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(*work, 0o755); err != nil {
		return err
	}
	rep := &census.Report{NotMeasured: map[string]string{}}
	// Fetching builds services and is done one at a time; measuring is
	// independent per service and runs several at once.
	type fetched struct {
		svc *census.CorpusService
		jar string
	}
	var ready []fetched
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
		fmt.Fprintf(os.Stderr, "census: fetch %s\n", s.Name)
		jar, err := census.Fetch(s, *work, log)
		log.Close()
		if err != nil {
			rep.NotMeasured[s.Name] = err.Error()
			fmt.Fprintf(os.Stderr, "census: %s: not measured: %v\n", s.Name, err)
			continue
		}
		ready = append(ready, fetched{s, jar})
	}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		slots    = make(chan struct{}, *parallel)
		writeErr error
	)
	for _, f := range ready {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			started := time.Now()
			m, err := measureService(f.svc, f.jar, *work)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				rep.NotMeasured[f.svc.Name] = err.Error()
				fmt.Fprintf(os.Stderr, "census: %s: not measured: %v\n", f.svc.Name, err)
				return
			}
			fmt.Fprintf(os.Stderr, "census: measured %s in %s\n", f.svc.Name, time.Since(started).Round(time.Second))
			rep.Services = append(rep.Services, m)
			data, _ := json.MarshalIndent(m, "", " ")
			if err := os.WriteFile(filepath.Join(*out, "services", f.svc.Name+".json"), append(data, '\n'), 0o644); err != nil && writeErr == nil {
				writeErr = err
			}
		}()
	}
	wg.Wait()
	if writeErr != nil {
		return writeErr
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

// defaultCensusParallel is how many services the census measures at
// once: each holds a parsed application in memory (several gigabytes
// for the largest).
const defaultCensusParallel = 4

// measureService loads one built service and measures it. It loads
// its own catalogue and model so that services measured at the same
// time share nothing.
func measureService(s *census.CorpusService, jar, work string) (*census.Service, error) {
	cat, err := packs.LoadCatalog()
	if err != nil {
		return nil, err
	}
	model, err := packs.LoadModel()
	if err != nil {
		return nil, err
	}
	app, err := appjar.Load(jar, nil)
	if err != nil {
		return nil, err
	}
	project, err := census.ProjectClasses(census.Checkout(work, s.Name))
	if err != nil {
		return nil, err
	}
	modules := app.AdoptClasses(func(class string) bool { return project[class] })
	var refs []census.ReferenceConfig
	if s.Recipe != nil {
		refs = s.Recipe.ReferenceConfigs
	}
	m := census.Measure(s.Name, app, cat, model, refs)
	m.Modules = modules
	m.BootMajor = s.BootMajor
	return m, nil
}

// runCensusOnly measures the named services and prints their census.
// Nothing is written: it is for looking at one service.
func runCensusOnly(corpus *census.Corpus, names []string, work string) error {
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		var svc *census.CorpusService
		for i := range corpus.Services {
			if corpus.Services[i].Name == name {
				svc = &corpus.Services[i]
			}
		}
		if svc == nil || svc.HeldOut {
			return fmt.Errorf("census: %s is not a measured corpus service", name)
		}
		log, err := os.Create(filepath.Join(work, name+".log"))
		if err != nil {
			return err
		}
		jar, err := census.Fetch(svc, work, log)
		log.Close()
		if err != nil {
			return err
		}
		m, err := measureService(svc, jar, work)
		if err != nil {
			return err
		}
		data, _ := json.MarshalIndent(m, "", " ")
		fmt.Println(string(data))
	}
	return nil
}
