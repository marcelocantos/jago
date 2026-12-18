// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/jparead"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/jpa"
)

func init() {
	commands["jpa-read"] = command{"generate a standalone module for named witnessed GET reads", runJPA}
}

func runJPA(args []string) error {
	fs := flag.NewFlagSet("jpa-read", flag.ContinueOnError)
	facts := fs.String("witness", "", "Spring/Hibernate read witness for this jar")
	out := fs.String("out", "", "destination module")
	paths := fs.String("paths", "", "comma-separated GET paths, or METHOD /path for a witnessed write (each must resolve)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 || *facts == "" || *out == "" || *paths == "" {
		return fmt.Errorf("usage: jago jpa-read -witness FILE -paths PATH,... -out DIR APP.jar")
	}
	jar := fs.Arg(0)
	app, err := appjar.Load(jar, nil)
	if err != nil {
		return err
	}
	model, err := jparead.Load(app, jar, *facts)
	if err != nil {
		return err
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		return err
	}
	supported, err := packs.LoadModel()
	if err != nil {
		return err
	}
	analysis := closure.New(app, cat, supported)
	analysis.JPA = model
	closed := map[string]bool{}
	blocked := map[string]string{}
	for _, op := range analysis.Ix.Operations() {
		key := op.Path
		if op.HTTPMethod != "GET" {
			key = op.HTTPMethod + " " + op.Path
			if _, ok := model.Writes[key]; !ok {
				continue
			}
		} else if _, ok := model.Reads[op.Path]; !ok {
			continue
		}
		res := analysis.Analyze(op)
		if res.Closes {
			closed[key] = true
		} else {
			blocked[key] = res.First.Name
		}
	}
	var reads []jpa.Read
	var writes []jpa.Write
	seen := map[string]bool{}
	for _, path := range strings.Split(*paths, ",") {
		if seen[path] {
			return fmt.Errorf("duplicate path %q", path)
		}
		seen[path] = true
		if strings.Contains(path, " ") {
			write, ok := model.Writes[path]
			if !ok {
				reason := model.WriteDenied[path]
				if reason == "" {
					reason = "no witnessed write"
				}
				return fmt.Errorf("%s: %s", path, reason)
			}
			if !closed[path] || blocked[path] != "" {
				return fmt.Errorf("%s does not close: %s", path, blocked[path])
			}
			writes = append(writes, write)
			continue
		}
		read, ok := model.Reads[path]
		if !ok {
			reason := model.Denied[path]
			if reason == "" {
				reason = "no witnessed read"
			}
			return fmt.Errorf("GET %s: %s", path, reason)
		}
		if !closed[path] || blocked[path] != "" {
			return fmt.Errorf("GET %s does not close: %s", path, blocked[path])
		}
		reads = append(reads, read)
	}
	output := gen.NewOutput()
	if err := gen.EmitJPA(output, "generated", model.Digest, "", reads, writes); err != nil {
		return err
	}
	return output.Write(*out)
}
