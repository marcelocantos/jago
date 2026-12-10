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

	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/rt/config"
)

func init() {
	commands["wiringcheck"] = command{"compare the beans the Go wiring registers with Spring's, by name, type and factory, per witness boot (target T8)", runWiringCheck}
}

func runWiringCheck(args []string) error {
	fs0 := flag.NewFlagSet("wiringcheck", flag.ContinueOnError)
	inputs := inputsFlag(fs0)
	provisional := fs0.Bool("provisional", false, "as jago build -provisional")
	bin := fs0.String("bin", "", "the binary jago build made from the same manifest: compare its --jago.beans (the form that counts); without it the wiring is evaluated in this process, as a convenience")
	out := fs0.String("o", "", "write the comparison as JSON to this file")
	fs0.Usage = func() {
		fmt.Fprintln(fs0.Output(), "Usage: jago wiringcheck [-provisional] [-bin BINARY] [-o FILE] <jago.yaml> <facts.json>...")
		fmt.Fprintln(fs0.Output(), "Each facts file is a witness boot (jago witness) of the manifest's jar; its recorded arguments, with the first reference configuration's environment, configure the Go side. The Go side's startup region check runs first: a configuration it refuses is reported as refused, not compared. Every application bean and every framework bean a pack models that Spring registered is compared with every bean the Go wiring registered, by name, type and the factory that made it.")
		fs0.PrintDefaults()
	}
	if err := fs0.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if err := inputs(); err != nil {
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
	st := res.State
	ix := st.Analysis.Ix
	if *bin != "" {
		out, err := exec.Command(*bin, "--jago.identity").Output()
		if err != nil {
			return fmt.Errorf("wiringcheck: %s --jago.identity: %w", *bin, err)
		}
		if got := strings.TrimSpace(string(out)); got != res.Identity {
			return fmt.Errorf("wiringcheck: %s is build %s, not the build of this manifest (%s)", *bin, got, res.Identity)
		}
	}
	resources := fstest.MapFS{}
	for p, data := range st.App.Resources {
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
	empty, err := os.MkdirTemp("", "jago-wiringcheck-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(empty)

	var cases []build.WiringCase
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
		c := build.WiringCase{Facts: path, Args: appArgs}
		var goRows []build.BeanRow
		if *bin != "" {
			c.Source = "binary --jago.beans"
			cmd := exec.Command(*bin, append(append([]string{}, appArgs...), "--jago.beans")...)
			cmd.Env = append(os.Environ(), environ...)
			cmd.Dir = empty
			var stderr strings.Builder
			cmd.Stderr = &stderr
			outp, err := cmd.Output()
			if err != nil {
				c.Refused = strings.TrimSpace(stderr.String())
				for _, line := range strings.Split(c.Refused, "\n") {
					if strings.Contains(line, "refusing to start") {
						c.Refused = strings.TrimSpace(line)
					}
				}
				if c.Refused == "" {
					c.Refused = err.Error()
				}
			}
			for _, line := range strings.Split(strings.TrimSpace(string(outp)), "\n") {
				parts := strings.Split(line, "\t")
				if len(parts) >= 2 {
					r := build.BeanRow{Name: parts[0], Type: parts[1]}
					if len(parts) > 2 {
						r.Factory = parts[2]
					}
					if len(parts) > 3 {
						r.Concrete = parts[3]
					}
					goRows = append(goRows, r)
				}
			}
		} else {
			c.Source = "in-process evaluation (a convenience; the binary's --jago.beans is the form that counts)"
			env, err := config.Load(&config.Args{Dir: empty, Classpath: fs.FS(resources), Environ: environ, Args: appArgs})
			if err != nil {
				c.Refused = err.Error()
			} else {
				rows, refusal := build.InProcessBeans(res, env)
				c.Refused, goRows = refusal, rows
			}
		}
		if c.Refused != "" {
			c.Verdict = "refused"
		} else {
			build.CompareBeans(&c, ix, st.Model, plan, f, goRows)
		}
		allEqual = allEqual && c.Verdict != "differs"
		cases = append(cases, c)
		fmt.Printf("%-8s %s: Spring %d in scope, Go %d, equal %d, differences %d %s\n", c.Verdict, path, c.Spring, c.Go, c.Equal, len(c.Differences), c.Refused)
		for _, d := range c.Differences {
			fmt.Printf("         %s: %s\n", d.Name, d.Why)
		}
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
