//go:build ignore

// Print the maker's claimed sites so an independent reader can check each one.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/census"
	"github.com/marcelocantos/jago/internal/closure"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

func run() error {
	app, err := appjar.Load(os.Args[1], nil)
	if err != nil {
		return err
	}
	own, err := census.ProjectClasses(os.Args[2])
	if err != nil {
		return err
	}
	app.AdoptModules(census.OwnModule(own))
	if os.Args[3] == "--operations" {
		ix := spring.Index{App: app}
		return json.NewEncoder(os.Stdout).Encode(ix.Operations())
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		return err
	}
	model, err := packs.LoadModel()
	if err != nil {
		return err
	}
	arguments := os.Args[3:]
	if arguments[0] == "--type-only" {
		if len(arguments) < 3 {
			return fmt.Errorf("--type-only requires a type and an operation index")
		}
		if _, exists := model.Types[arguments[1]]; exists {
			return fmt.Errorf("type already modelled: %s", arguments[1])
		}
		model.Types[arguments[1]] = packs.ModelType{}
		arguments = arguments[2:]
	}
	analysis := closure.New(app, cat, model)
	ops := analysis.Ix.Operations()
	enc := json.NewEncoder(os.Stdout)
	for _, arg := range arguments {
		i, err := strconv.Atoi(arg)
		if err != nil || i < 0 || i >= len(ops) {
			return fmt.Errorf("invalid index %q", arg)
		}
		if err := enc.Encode(analysis.Analyze(ops[i])); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
