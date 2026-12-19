// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/marcelocantos/jago/internal/build"
	"github.com/marcelocantos/jago/internal/child"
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
	base := fs0.String("base", "", "the reference configuration whose directory and environment a facts file of another configuration was booted in (default: the only one)")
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
	if *bin != "" {
		out, err := child.Command(*bin, "--jago.identity").Output()
		if err != nil {
			return fmt.Errorf("wiringcheck: %s --jago.identity: %w", *bin, err)
		}
		if got := strings.TrimSpace(string(out)); got != res.Identity {
			return fmt.Errorf("wiringcheck: %s is build %s, not the build of this manifest (%s)", *bin, got, res.Identity)
		}
	}
	cases, failed, err := build.CheckWiring(&build.CheckWiringArgs{Result: res, Manifest: m, Facts: fs0.Args()[1:], Bin: *bin, Base: *base})
	if err != nil {
		return err
	}
	for _, c := range cases {
		fmt.Printf("%-8s %s: Spring %d in scope, Go %d, equal %d, differences %d %s\n", c.Verdict, c.Facts, c.Spring, c.Go, c.Equal, len(c.Differences), c.Refused)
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
	if failed != "" {
		return fmt.Errorf("wiringcheck: %s", failed)
	}
	return nil
}
