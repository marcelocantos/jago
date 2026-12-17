// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command jago converts Spring Boot applications to Go.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"runtime/debug"
	"sort"
)

// version is the transpiler version. Generated output is a function of
// it, so it changes whenever what the pipeline emits can change.
const version = "0.1.0-dev"

// revision is the git commit the binary was built from. go build
// records it (vcs.revision). -X main.revision overrides that.
var revision = "unknown"

// revisionModified is set when the build tree was dirty.
var revisionModified bool

func init() {
	if revision != "unknown" && revision != "" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			if s.Value != "" {
				revision = s.Value
			}
		case "vcs.modified":
			revisionModified = s.Value == "true"
		}
	}
}

func toolVersion() string {
	s := version + " " + revision
	if revisionModified {
		s += " dirty"
	}
	return s
}

//go:embed help-agent.md
var agentGuide string

type command struct {
	summary string
	run     func(args []string) error
}

var commands = map[string]command{}

func usage() string {
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	out := "jago converts Spring Boot applications to Go.\n\nUsage: jago <command> [flags]\n\nCommands:\n"
	for _, n := range names {
		out += fmt.Sprintf("  %-10s %s\n", n, commands[n].summary)
	}
	out += "\nFlags:\n  --version      print the version\n  --help         print this help\n  --help-agent   print this help and the guide for coding agents\n\nRun jago <command> --help for a command's flags.\n"
	return out
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage())
		os.Exit(2)
	}
	switch os.Args[1] {
	case "--version", "-version":
		fmt.Println("jago " + toolVersion())
		return
	case "--help", "-help", "-h", "help":
		fmt.Print(usage())
		return
	case "--help-agent", "-help-agent":
		fmt.Print(usage())
		fmt.Print("\n" + agentGuide)
		return
	}
	cmd, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "jago: unknown command %q\n\n%s", os.Args[1], usage())
		os.Exit(2)
	}
	if err := cmd.run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "jago: "+err.Error())
		os.Exit(1)
	}
}
