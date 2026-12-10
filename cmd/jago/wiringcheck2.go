// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/wiring"
)

func init() {
	commands["wiringcheck"] = command{"compare the guarded wiring's registered beans with Spring's, per witness boot (target T8)", runWiringCheck}
}

// wiringCase is one configuration's comparison.
type wiringCase struct {
	Facts string   `json:"facts"`
	Args  []string `json:"args"`
	// Candidates are the names the wiring emits; Go and Spring the
	// subsets each registered; the two lists below the differences.
	Candidates int      `json:"candidates"`
	Go         int      `json:"go_registered"`
	Spring     int      `json:"spring_registered"`
	OnlyGo     []string `json:"only_go"`
	OnlySpring []string `json:"only_spring"`
	Equal      bool     `json:"equal"`
	Refused    string   `json:"go_refused,omitempty"`
	Source     string   `json:"go_side"`
}

func runWiringCheck(args []string) error {
	fs0 := flag.NewFlagSet("wiringcheck", flag.ContinueOnError)
	provisional := fs0.Bool("provisional", false, "as jago build -provisional")
	bin := fs0.String("bin", "", "the generated binary: compare its --jago.beans (default: evaluate the wiring here, as the binary does, with the witness answering every condition class)")
	out := fs0.String("o", "", "write the comparison as JSON to this file")
	fs0.Usage = func() {
		fmt.Fprintln(fs0.Output(), "Usage: jago wiringcheck [-provisional] [-bin BINARY] [-o FILE] <jago.yaml> <facts.json>...")
		fmt.Fprintln(fs0.Output(), "Each facts file is a witness boot (jago witness) of the manifest's jar; its recorded arguments, with the first reference configuration's environment, configure the Go side.")
		fs0.PrintDefaults()
	}
	if err := fs0.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs0.NArg() < 2 {
		fs0.Usage()
		return fmt.Errorf("wiringcheck: a manifest and at least one facts file are required")
	}
	m, err := build.LoadManifest(fs0.Arg(0))
	if err != nil {
		return err
	}
	res, err := build.Build(m, &build.Options{Version: version, Provisional: *provisional, WiringOnly: true})
	if err != nil {
		return err
	}
	plan := res.Wiring
	names := map[string]bool{}
	for _, c := range plan.Included {
		names[c.Name] = true
	}
	app, err := appjar.Load(m.Path(m.Jar), nil)
	if err != nil {
		return err
	}
	resources := fstest.MapFS{}
	for p, data := range app.Resources {
		if !strings.HasPrefix(p, "BOOT-INF/") && p != "META-INF/MANIFEST.MF" {
			resources[p] = &fstest.MapFile{Data: data}
		}
	}
	rc := m.ReferenceConfigs[0]
	var environ []string
	for k, v := range rc.Env {
		environ = append(environ, k+"="+os.ExpandEnv(v))
	}
	sort.Strings(environ)
	var cases []wiringCase
	allEqual := true
	for _, path := range fs0.Args()[1:] {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f := &witness.Facts{}
		if err := json.Unmarshal(data, f); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		var appArgs []string
		for _, a := range f.Args {
			if !strings.HasPrefix(a, "--server.port=") {
				appArgs = append(appArgs, a)
			}
		}
		c := wiringCase{Facts: path, Args: appArgs, Candidates: len(names)}
		goReg := map[string]bool{}
		if *bin != "" {
			c.Source = "binary --jago.beans"
			cmd := exec.Command(*bin, append(append([]string{}, appArgs...), "--jago.beans")...)
			cmd.Env = append(os.Environ(), environ...)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			outp, err := cmd.Output()
			if err != nil {
				c.Refused = strings.TrimSpace(stderr.String())
				if c.Refused == "" {
					c.Refused = err.Error()
				}
				outp = nil
			}
			for _, line := range strings.Split(strings.TrimSpace(string(outp)), "\n") {
				if line != "" {
					goReg[line] = true
				}
			}
		} else {
			c.Source = "in-process evaluation (the binary's code path; conditions answered by the witness)"
			env, err := config.Load(&config.Args{Dir: os.TempDir(), Classpath: fs.FS(resources), Environ: environ, Args: appArgs})
			if err != nil {
				return err
			}
			conds := build.WitnessConditions(plan.Universe, f, res.State)
			ctx := &wiring.Context{Env: env, WebApplication: plan.Universe.WebApplication, Conditions: conds, Gates: plan.Gates}
			if _, err := ctx.Evaluate(plan.Included); err != nil {
				c.Refused = err.Error()
			}
			for _, n := range ctx.Registered() {
				goReg[n] = true
			}
		}
		springReg := map[string]bool{}
		for n := range f.Beans {
			if names[n] {
				springReg[n] = true
			}
		}
		for n := range goReg {
			if !springReg[n] {
				c.OnlyGo = append(c.OnlyGo, n)
			}
		}
		for n := range springReg {
			if !goReg[n] {
				c.OnlySpring = append(c.OnlySpring, n)
			}
		}
		sort.Strings(c.OnlyGo)
		sort.Strings(c.OnlySpring)
		c.Go, c.Spring = len(goReg), len(springReg)
		c.Equal = len(c.OnlyGo) == 0 && len(c.OnlySpring) == 0 && c.Refused == ""
		allEqual = allEqual && (c.Equal || c.Refused != "")
		cases = append(cases, c)
		verdict := fmt.Sprint(c.Equal)
		if c.Refused != "" {
			verdict = "refused"
		}
		fmt.Printf("%-7s %s: %d candidates, Go %d, Spring %d; only Go %v; only Spring %v %s\n", verdict, path, c.Candidates, c.Go, c.Spring, c.OnlyGo, c.OnlySpring, c.Refused)
	}
	if *out != "" {
		data, _ := json.MarshalIndent(cases, "", "  ")
		if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	if !allEqual {
		return fmt.Errorf("wiringcheck: the registered beans differ for at least one configuration")
	}
	return nil
}
