// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package packs holds the data that describes replaced frameworks: the
// catalogue of framework families, the JVM primitives the sweep looks
// for, and the model entries each runtime pack declares.
package packs

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed catalog.yaml models
var files embed.FS

// Framework is one replaced framework family.
type Framework struct {
	Name     string   `yaml:"name"`
	Prefixes []string `yaml:"prefixes"`
}

// Primitive is one JVM method through which code can enter by name.
type Primitive struct {
	Owner    string `yaml:"owner"`
	Name     string `yaml:"name"`
	Category string `yaml:"category"`
	Static   string `yaml:"static"`
}

// Catalog is packs/catalog.yaml.
type Catalog struct {
	Frameworks      []Framework         `yaml:"frameworks"`
	ExtensionPoints map[string][]string `yaml:"extension_points"`
	Primitives      []Primitive         `yaml:"primitives"`
	KnownBootstraps []string            `yaml:"known_bootstraps"`
}

// ModelType is the model entry for one framework type.
type ModelType struct {
	// AllMembers models every member of the type (annotations, plain
	// value types). Otherwise only the members listed are modelled.
	AllMembers bool `yaml:"all_members"`
	// Go is the Go type that stands for this type in translated code
	// (docs/design/encoding.md), empty when the type never appears as
	// a value (an annotation).
	Go string `yaml:"go"`
	// Members is keyed by name+descriptor, or by bare name to model
	// every overload.
	Members map[string]ModelMember `yaml:"members"`
}

// ModelMember is the model entry for one member.
type ModelMember struct {
	// Dynamic lists the argument positions that can name code (a class
	// name, a bean name, an expression). A call whose dynamic argument
	// is not a constant is an open site.
	Dynamic []int `yaml:"dynamic"`
	// Go is the template the translator emits for a use of the member.
	Go string `yaml:"go"`
	// Thread marks a member that reads or writes thread-bound state
	// and so takes the logical-thread token.
	Thread bool `yaml:"thread"`
}

// Model is the union of every pack's model file.
type Model struct {
	// Types is keyed by internal class name.
	Types map[string]ModelType
	// Pack records which pack file declared each type.
	Pack map[string]string
	// Imports maps the Go package qualifiers that templates use to
	// package paths under the output module ("jdbc" -> "rt/jdbc").
	Imports map[string]string
}

type modelFile struct {
	Pack    string               `yaml:"pack"`
	Imports map[string]string    `yaml:"imports"`
	Types   map[string]ModelType `yaml:"types"`
}

// LoadCatalog returns the embedded catalogue.
func LoadCatalog() (*Catalog, error) {
	data, err := files.ReadFile("catalog.yaml")
	if err != nil {
		return nil, err
	}
	c := &Catalog{}
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("packs/catalog.yaml: %w", err)
	}
	return c, nil
}

// LoadModel returns the union of the embedded model files.
func LoadModel() (*Model, error) {
	m := &Model{Types: map[string]ModelType{}, Pack: map[string]string{}, Imports: map[string]string{}}
	entries, err := fs.ReadDir(files, "models")
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := files.ReadFile("models/" + e.Name())
		if err != nil {
			return nil, err
		}
		var mf modelFile
		if err := yaml.Unmarshal(data, &mf); err != nil {
			return nil, fmt.Errorf("packs/models/%s: %w", e.Name(), err)
		}
		for q, path := range mf.Imports {
			if prev, dup := m.Imports[q]; dup && prev != path {
				return nil, fmt.Errorf("packs/models/%s: import qualifier %s already means %s", e.Name(), q, prev)
			}
			m.Imports[q] = path
		}
		for name, t := range mf.Types {
			name = strings.ReplaceAll(name, ".", "/")
			if prev, dup := m.Pack[name]; dup {
				return nil, fmt.Errorf("packs/models/%s: type %s already modelled by pack %s", e.Name(), name, prev)
			}
			m.Types[name] = t
			m.Pack[name] = mf.Pack
		}
	}
	return m, nil
}

// FrameworkOf returns the framework family a class in a dependency jar
// belongs to, or "" when it is kept code.
func (c *Catalog) FrameworkOf(class string) string {
	best, bestLen := "", 0
	for _, f := range c.Frameworks {
		for _, p := range f.Prefixes {
			if len(p) > bestLen && strings.HasPrefix(class, p) {
				best, bestLen = f.Name, len(p)
			}
		}
	}
	return best
}
