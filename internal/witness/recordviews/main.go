// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Recordviews records what a Spring application's views were rendered
// from and the bytes it sent (witness.RecordViews), for the fixtures of
// rt/view:
//
//	go run ./internal/witness/recordviews -jar app.jar -cases cases.json -out dir
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/marcelocantos/jago/internal/witness"
)

func main() {
	jar := flag.String("jar", "", "the application's executable jar")
	cases := flag.String("cases", "", "the requests to send (locales and steps)")
	out := flag.String("out", "", "the directory written to")
	flag.Parse()
	if err := run(*jar, *cases, *out); err != nil {
		fmt.Fprintln(os.Stderr, "recordviews:", err)
		os.Exit(1)
	}
}

func run(jar, cases, out string) error {
	if jar == "" || cases == "" || out == "" {
		return fmt.Errorf("-jar, -cases and -out are required")
	}
	data, err := os.ReadFile(cases)
	if err != nil {
		return err
	}
	args := &witness.ViewArgs{}
	if err := json.Unmarshal(data, args); err != nil {
		return fmt.Errorf("%s: %w", cases, err)
	}
	work, err := os.MkdirTemp("", "recordviews.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	args.Jar, args.WorkDir, args.OutDir = jar, work, out
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	return witness.RecordViews(ctx, args)
}
