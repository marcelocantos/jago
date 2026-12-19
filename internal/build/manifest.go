// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package build is the pipeline: from a built application, its
// reference configurations and its decisions file to a Go module and
// a statement of the supported configuration region. The output is a
// pure function of those inputs and the transpiler version.
package build

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"

	"gopkg.in/yaml.v3"
)

// Manifest names the inputs of a build (docs/design/principles.md
// section 2). Paths are relative to the manifest file, and may name
// environment variables as ${NAME} (the pilots root theirs at
// ${JAGO_INPUTS}).
type Manifest struct {
	// Name of the application; also the Go binary's name.
	Name string `yaml:"name"`
	// Jar is the built application: its classes, dependency jars and
	// packaged resources.
	Jar string `yaml:"jar"`
	// JPAWitness selects the closed, witnessed repository read lane.
	JPAWitness string `yaml:"jpa_witness"`
	// SourceRoots and ClasspathFile give the source front end what it
	// needs. Without them nothing can take the faithful source lane.
	SourceRoots   []string `yaml:"source_roots"`
	ClasspathFile string   `yaml:"classpath_file"`
	Release       string   `yaml:"release"`
	// JavacArgs are the javac options the application's own build
	// passes that change what is compiled (annotation-processor
	// options).
	JavacArgs []string `yaml:"javac_args"`
	// ExternalCode declares anything outside the jar that can supply
	// code at run time: plugin directories, scripts, remote class
	// loading. It must be stated; "none" is a statement. Anything
	// listed is refused until a pack or a decision brings it in.
	ExternalCode []string `yaml:"external_code"`
	// ReferenceConfigs are configurations that must work. The build
	// fails if one falls outside the supported region.
	ReferenceConfigs []ReferenceConfig `yaml:"reference_configs"`
	// Decisions is the decisions file.
	Decisions string `yaml:"decisions"`
	// Suite is the oracle suite directory (suite.yaml and reference/)
	// that the measurements behind participant assertions must replay
	// in full. Without it no such assertion is accepted.
	Suite string `yaml:"suite"`
	// Output is the directory the Go module is written to, and
	// GoModule its module path.
	Output   string `yaml:"output"`
	GoModule string `yaml:"go_module"`
	// Facts is the directory holding one witness report per reference
	// configuration (<name>.json), written by `jago witness`.
	Facts string `yaml:"facts"`
	// Modules are the project's own modules among the jar's dependency
	// jars (BOOT-INF/lib), as file-name patterns ("shop-core-*.jar"):
	// their classes are the application's code in every stage
	// (internal/gen/DECISIONS.md G24). Each pattern must match a jar.
	Modules []string `yaml:"modules"`
	// Describe names JSON types (canonical Java names) that converted
	// code writes as JSON where no handler signature says so: a value
	// an advice method stores in a ProblemDetail property, say. The
	// witness describes them when told to (`jago witness -describe`),
	// and the build keeps them in the mapper it generates. A listed
	// type the facts do not describe stops the build; one rt/json
	// cannot write stops the generated program's start, by name.
	Describe []string `yaml:"describe"`

	dir string
}

// ReferenceConfig is one configuration the application must run with:
// the arguments and environment that select it.
type ReferenceConfig struct {
	Name string            `yaml:"name"`
	Args []string          `yaml:"args"`
	Env  map[string]string `yaml:"env"`
	// Dir is the working directory whose ./application.* and ./config/
	// files apply, relative to the manifest; empty for none.
	Dir string `yaml:"dir"`
}

// LoadManifest reads and checks a manifest.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := &Manifest{}
	dec := yaml.NewDecoder(bytesReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	m.dir = filepath.Dir(path)
	// Paths may name ${VARIABLE}s (the pilots' ${JAGO_INPUTS}): a
	// manifest is then relative to roots given by the environment, and
	// an unset variable is an error, not an empty string.
	var missing []string
	expand := func(p string) string {
		return os.Expand(p, func(v string) string {
			val, ok := os.LookupEnv(v)
			if !ok || val == "" {
				missing = append(missing, v)
			}
			return val
		})
	}
	m.JPAWitness = expand(m.JPAWitness)
	m.Jar, m.ClasspathFile, m.Decisions, m.Output, m.Facts = expand(m.Jar), expand(m.ClasspathFile), expand(m.Decisions), expand(m.Output), expand(m.Facts)
	for i := range m.SourceRoots {
		m.SourceRoots[i] = expand(m.SourceRoots[i])
	}
	for i := range m.ReferenceConfigs {
		m.ReferenceConfigs[i].Dir = expand(m.ReferenceConfigs[i].Dir)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s: the manifest's paths name %s, which the environment does not set (jago build -inputs DIR sets JAGO_INPUTS)", path, strings.Join(dedupeSorted(missing), ", "))
	}
	switch {
	case m.Name == "":
		return nil, fmt.Errorf("%s: name is required", path)
	case m.Jar == "":
		return nil, fmt.Errorf("%s: jar is required", path)
	case m.ExternalCode == nil:
		return nil, fmt.Errorf("%s: external_code must be stated; write `external_code: [none]` if nothing outside the jar can supply code", path)
	case len(m.ReferenceConfigs) == 0:
		return nil, fmt.Errorf("%s: at least one reference configuration is required", path)
	case m.Output == "" || m.GoModule == "":
		return nil, fmt.Errorf("%s: output and go_module are required", path)
	}
	if len(m.ExternalCode) == 1 && m.ExternalCode[0] == "none" {
		m.ExternalCode = []string{}
	}
	if len(m.ExternalCode) > 0 {
		return nil, fmt.Errorf("%s: external code sources are declared (%v) and nothing brings them into the build: refused", path, m.ExternalCode)
	}
	if m.Decisions == "" {
		m.Decisions = "decisions.yaml"
	}
	seen := map[string]bool{}
	for _, rc := range m.ReferenceConfigs {
		if rc.Name == "" || seen[rc.Name] {
			return nil, fmt.Errorf("%s: reference configurations need distinct names", path)
		}
		seen[rc.Name] = true
	}
	return m, nil
}

// Path resolves a manifest-relative path.
func (m *Manifest) Path(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(m.dir, p)
}

// adoptModules marks the classes of the jars the manifest names as the
// project's own modules as application code (appjar.App.AdoptModules,
// as the census does from a checkout: docs/judgement-calls.md J24). A
// pattern that matches no jar is an error: a typo must not silently
// leave a module's code to be treated as a library.
func adoptModules(app *appjar.App, m *Manifest) error {
	if len(m.Modules) == 0 {
		return nil
	}
	matched := map[string]bool{}
	app.AdoptModules(func(jar string, _ []string) bool {
		for _, p := range m.Modules {
			if ok, _ := filepath.Match(p, jar); ok {
				matched[p] = true
				return true
			}
		}
		return false
	})
	for _, p := range m.Modules {
		if !matched[p] {
			return fmt.Errorf("manifest: module pattern %q matches no dependency jar of %s", p, m.Jar)
		}
	}
	return nil
}
