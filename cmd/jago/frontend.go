// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

func init() {
	commands["frontend"] = command{"export javac's attributed trees for an application's sources", runFrontend}
}

// readClasspath reads a class path file as Maven's
// dependency:build-classpath writes it: one line, entries separated by
// the path-list separator; newlines also separate.
func readClasspath(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == os.PathListSeparator }) {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, e)
		}
	}
	return out, nil
}

func runFrontend(args []string) error {
	fs := flag.NewFlagSet("frontend", flag.ContinueOnError)
	out := fs.String("o", "", "directory for the exported trees (required)")
	cpFile := fs.String("classpath-file", "", "file listing the compile class path")
	work := fs.String("work", "", "work directory (default: <o>/.work)")
	release := fs.String("release", "", "javac --release value")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: jago frontend -o DIR -classpath-file FILE <source root> ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if *out == "" || fs.NArg() == 0 {
		fs.Usage()
		return fmt.Errorf("frontend: an output directory and at least one source root are required")
	}
	var cp []string
	if *cpFile != "" {
		var err error
		if cp, err = readClasspath(*cpFile); err != nil {
			return err
		}
	}
	if *work == "" {
		*work = *out + ".work"
	}
	if err := os.MkdirAll(*work, 0o755); err != nil {
		return err
	}
	sum, err := frontend.Export(&frontend.Args{SourceRoots: fs.Args(), Classpath: cp, OutDir: *out, WorkDir: *work, Release: *release})
	if err != nil {
		return err
	}
	data, _ := json.MarshalIndent(sum, "", "  ")
	fmt.Println(string(data))
	if len(sum.Unresolved) > 0 {
		return fmt.Errorf("frontend: %d expressions or calls were left unresolved by javac", len(sum.Unresolved))
	}
	return nil
}
