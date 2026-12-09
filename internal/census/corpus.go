// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Corpus is corpus/corpus.yaml, the frozen list the clerk owns.
type Corpus struct {
	Services []CorpusService `yaml:"services"`
	Excluded []struct {
		Name   string `yaml:"name"`
		Repo   string `yaml:"repo"`
		Reason string `yaml:"reason"`
	} `yaml:"excluded"`
}

// CorpusService is one listed service.
type CorpusService struct {
	Name      string          `yaml:"name"`
	Family    string          `yaml:"family"`
	Repo      string          `yaml:"repo"`
	Rev       string          `yaml:"rev"`
	BootMajor int             `yaml:"boot_major"`
	Features  map[string]bool `yaml:"features"`
	BuildTool string          `yaml:"build_tool"`
	JDK       string          `yaml:"jdk"`
	HeldOut   bool            `yaml:"held_out"`
	Pilot     bool            `yaml:"pilot"`
	Recipe    *Recipe         `yaml:"recipe"`
}

// Recipe says how to build and boot a service that is not held out.
type Recipe struct {
	Subdir      string   `yaml:"subdir"`
	Build       []string `yaml:"build"`
	BuildImage  string   `yaml:"build_image"`
	Jar         string   `yaml:"jar"`
	SourceRoots []string `yaml:"source_roots"`
	// The remaining fields (dependencies, boot, ready,
	// reference_configs) are used by the pilot tooling, not by the
	// census, and are read loosely.
	ReferenceConfigs []struct {
		Name string `yaml:"name"`
	} `yaml:"reference_configs"`
}

// LoadCorpus reads the corpus file.
func LoadCorpus(path string) (*Corpus, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Corpus{}
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Fetch clones a service at its pinned revision under work and builds
// it by its recipe, returning the path of the built jar. A checkout
// that already holds the built jar at the right revision is reused.
func Fetch(s *CorpusService, work string, log *os.File) (string, error) {
	if s.HeldOut {
		return "", fmt.Errorf("%s is held out: makers do not fetch it", s.Name)
	}
	if s.Recipe == nil {
		return "", fmt.Errorf("%s has no recipe", s.Name)
	}
	dir := filepath.Join(work, s.Name)
	run := func(wd string, env []string, name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir = wd
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdout, cmd.Stderr = log, log
		fmt.Fprintf(log, "\n$ (%s) %s %s\n", wd, name, strings.Join(args, " "))
		return cmd.Run()
	}
	src := filepath.Join(dir, "src")
	head, _ := exec.Command("git", "-C", src, "rev-parse", "HEAD").Output()
	if strings.TrimSpace(string(head)) != s.Rev {
		if err := os.RemoveAll(src); err != nil {
			return "", err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		if err := run(dir, nil, "git", "clone", "--quiet", s.Repo, "src"); err != nil {
			return "", fmt.Errorf("%s: clone failed", s.Name)
		}
		if err := run(src, nil, "git", "checkout", "--quiet", s.Rev); err != nil {
			return "", fmt.Errorf("%s: revision %s not found", s.Name, s.Rev)
		}
	}
	module := filepath.Join(src, s.Recipe.Subdir)
	jar := filepath.Join(module, s.Recipe.Jar)
	if matches, _ := filepath.Glob(jar); len(matches) > 0 {
		return matches[0], nil
	}
	cache := filepath.Join(dir, "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	for _, line := range s.Recipe.Build {
		var err error
		if s.Recipe.BuildImage != "" {
			sub := s.Recipe.Subdir
			if sub == "" {
				sub = "."
			}
			err = run(src, nil, "docker", "run", "--rm", "--label", "jago-census=1",
				"-v", src+":/src", "-v", cache+":/cache", "-e", "JAGO_CACHE=/cache", "-w", filepath.Join("/src", sub),
				s.Recipe.BuildImage, "sh", "-c", line)
		} else {
			err = run(module, []string{"JAGO_CACHE=" + cache}, "sh", "-c", line)
		}
		if err != nil {
			return "", fmt.Errorf("%s: build step failed: %s", s.Name, line)
		}
	}
	matches, _ := filepath.Glob(jar)
	if len(matches) == 0 {
		return "", fmt.Errorf("%s: the build produced no jar matching %s", s.Name, s.Recipe.Jar)
	}
	return matches[0], nil
}
