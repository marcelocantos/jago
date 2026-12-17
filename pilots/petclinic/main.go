// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command petclinic generates the pinned pilot's Go-only /vets stand.
// The template supplies the explicitly modelled controller and getters.
// This is not evidence for any other operation or arbitrary JPA code.
package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"

	"log"
	"os"
	"path/filepath"
	"text/template"

	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/jparead"
)

//go:embed vets.go.tmpl
var source string

// The pilot's method bodies, advisors, naming strategy, Spring Framework,
// pgjdbc and Hibernate generation are only established for this artifact.
const pin = "7a040d9390df0162cae21585d1030a0eae524ffd5d71c09adf2b39afc1735a90"

type facts struct {
	Root, RootID, First, Last  string
	RootAlias, RoleAlias       string
	Link, OwnerKey, ElementKey string
	Child, ChildID, Name       string
	Batch                      int
}

func generate(mapping []byte, src string) (*gen.Output, error) {
	var f facts
	dec := json.NewDecoder(bytes.NewReader(mapping))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if !json.Valid(mapping) {
		return nil, fmt.Errorf("invalid witness")
	}
	// The pinned configuration admits no overrides to the loader or its
	// physical mapping. Re-witness and review before extending this region.
	if f != (facts{RootAlias: "v", RoleAlias: "s",
		Root: "vets", RootID: "id", First: "first_name", Last: "last_name",
		Link: "vet_specialties", OwnerKey: "vet_id", ElementKey: "specialty_id",
		Child: "specialties", ChildID: "id", Name: "name", Batch: 16,
	}) {
		return nil, fmt.Errorf("unsupported VetRepository.findAll() witness: %+v", f)
	}
	plan, err := jparead.FindAll(jparead.Mapping{
		Root: f.Root, RootID: f.RootID, Fields: []string{f.First, f.Last}, RootAlias: f.RootAlias,
		Link: f.Link, OwnerKey: f.OwnerKey, ElementKey: f.ElementKey, RoleAlias: f.RoleAlias,
		Child: f.Child, ChildID: f.ChildID, ChildFields: []string{f.Name}, Batch: f.Batch,
	})
	if err != nil {
		return nil, err
	}
	t, err := template.New("vetRepository").Parse(src)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, plan); err != nil {
		return nil, err
	}
	output := gen.NewOutput()
	if err := output.AddGo("main.go", b.String()); err != nil {
		return nil, err
	}
	if err := output.AddRuntime("petclinic", []string{"config", "java", "jdbc", "jpa", "tx"}); err != nil {
		return nil, err
	}
	return output, nil
}

func main() {
	jar := flag.String("jar", "", "corpus Spring PetClinic jar")
	check := flag.Bool("check", false, "check the artifact before starting the JVM")
	out := flag.String("out", "", "directory with fresh mapping.json")
	flag.Parse()
	if *jar == "" || (!*check && *out == "") {
		log.Fatal("need -jar and -out")
	}
	artifact, err := os.ReadFile(*jar)
	if err != nil {
		log.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(artifact)) != pin {
		log.Fatalf("unsupported PetClinic artifact, need corpus jar SHA-256 %s", pin)
	}
	if *check {
		return
	}
	mapping, err := os.ReadFile(filepath.Join(*out, "mapping.json"))
	if err != nil {
		log.Fatal(err)
	}
	program, err := generate(mapping, source)
	if err != nil {
		log.Fatal(err)
	}
	if err := program.Write(filepath.Join(*out, "candidate")); err != nil {
		log.Fatal(err)
	}
}
