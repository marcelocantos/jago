// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/jparead"
	"github.com/marcelocantos/jago/rt/jpa"
)

func init() {
	commands["jpa-read"] = command{"generate a standalone module for named witnessed GET reads", runJPA}
}

func runJPA(args []string) error {
	fs := flag.NewFlagSet("jpa-read", flag.ContinueOnError)
	facts := fs.String("witness", "", "Spring/Hibernate read witness for this jar")
	out := fs.String("out", "", "destination module")
	paths := fs.String("paths", "", "comma-separated GET paths (each must resolve)")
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
	var reads []jpa.Read
	seen := map[string]bool{}
	for _, path := range strings.Split(*paths, ",") {
		if seen[path] {
			return fmt.Errorf("duplicate path %q", path)
		}
		seen[path] = true
		read, ok := model.Reads[path]
		if !ok {
			reason := model.Denied[path]
			if reason == "" {
				reason = "no witnessed read"
			}
			return fmt.Errorf("GET %s: %s", path, reason)
		}
		reads = append(reads, read)
	}
	output := gen.NewOutput()
	if err := gen.EmitReads(output, "generated", model.Digest, "", reads); err != nil {
		return err
	}
	return output.Write(*out)
}
