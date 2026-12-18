// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/child"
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
	Subdir string `yaml:"subdir"`
	// Build is the shell script that builds the service, run in the
	// module directory with JAGO_CACHE naming a private build cache.
	// A recipe that needs another JDK runs Docker itself.
	Build       Script   `yaml:"build"`
	BuildImage  string   `yaml:"build_image"`
	Jar         string   `yaml:"jar"`
	SourceRoots []string `yaml:"source_roots"`
	// ReferenceConfigs are the configurations that must work: a name
	// and the files, relative to the checkout, that make it what it is.
	// The environments measurement reads the names and files; the note
	// beside each is prose for people and is not read. The remaining
	// fields (dependencies, boot, ready) are used by the pilot tooling.
	ReferenceConfigs []ReferenceConfig `yaml:"reference_configs"`
}

// ReferenceConfig is one entry of a recipe's reference_configs.
type ReferenceConfig struct {
	Name  string   `yaml:"name" json:"name"`
	Files []string `yaml:"files" json:"files,omitempty"`
}

// Script is a shell script given as one string or a list of lines.
type Script string

// UnmarshalYAML accepts a string or a sequence of strings.
func (s *Script) UnmarshalYAML(n *yaml.Node) error {
	var one string
	if n.Decode(&one) == nil {
		*s = Script(one)
		return nil
	}
	var many []string
	if err := n.Decode(&many); err != nil {
		return err
	}
	*s = Script(strings.Join(many, "\n"))
	return nil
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
		cmd := child.Command(name, args...)
		cmd.Dir = wd
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdout, cmd.Stderr = log, log
		fmt.Fprintf(log, "\n$ (%s) %s %s\n", wd, name, strings.Join(args, " "))
		return cmd.Run()
	}
	src := filepath.Join(dir, "src")
	head, _ := child.Command("git", "-C", src, "rev-parse", "HEAD").Output()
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
	cache := filepath.Join(dir, "cache")
	// A recipe names its jar relative to the module, or under the
	// cache directory its build step is given as $JAGO_CACHE.
	jar := os.Expand(s.Recipe.Jar, func(name string) string {
		if name == "JAGO_CACHE" {
			return cache
		}
		return "$" + name
	})
	if !filepath.IsAbs(jar) {
		jar = filepath.Join(module, jar)
	}
	if matches, _ := filepath.Glob(jar); len(matches) > 0 {
		return bootJar(matches[0])
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	env := []string{"JAGO_CACHE=" + cache}
	// Some recipes assume a Maven on the PATH, or one unpacked at
	// $JAGO_CACHE/maven. The runner supplies it from <work>/tools/maven
	// when that exists.
	if maven := filepath.Join(work, "tools", "maven"); dirExists(maven) {
		env = append(env, "PATH="+filepath.Join(maven, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
		if link := filepath.Join(cache, "maven"); !fileExists(filepath.Join(link, "bin", "mvn")) {
			if err := os.RemoveAll(link); err != nil {
				return "", err
			}
			if err := copyTree(maven, link); err != nil {
				return "", err
			}
		}
	}
	if os.Getenv("JAVA_HOME") == "" {
		if out, err := child.Command("/usr/libexec/java_home", "-v", "21").Output(); err == nil {
			env = append(env, "JAVA_HOME="+strings.TrimSpace(string(out)))
		}
	}
	if err := run(module, env, "sh", "-ec", string(s.Recipe.Build)); err != nil {
		return "", fmt.Errorf("%s: the build failed (see the log)", s.Name)
	}
	matches, _ := filepath.Glob(jar)
	if len(matches) == 0 {
		return "", fmt.Errorf("%s: the build produced no jar matching %s", s.Name, s.Recipe.Jar)
	}
	return bootJar(matches[0])
}

// bootJar returns the Spring Boot executable jar a recipe's artefact
// stands for. A recipe may name a distribution archive; the jar is
// then the largest executable jar in the directory the build unpacked
// beside it.
func bootJar(path string) (string, error) {
	if strings.HasSuffix(path, ".jar") || strings.HasSuffix(path, ".war") {
		return path, nil
	}
	dir := strings.TrimSuffix(strings.TrimSuffix(path, ".tar.gz"), ".zip")
	best, size := "", int64(0)
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jar") {
			return nil
		}
		zr, err := zip.OpenReader(p)
		if err != nil {
			return nil
		}
		defer zr.Close()
		for _, f := range zr.File {
			if strings.HasPrefix(f.Name, "BOOT-INF/") {
				if info, err := d.Info(); err == nil && info.Size() > size {
					best, size = p, info.Size()
				}
				break
			}
		}
		return nil
	})
	if best == "" {
		return "", fmt.Errorf("%s is not a jar and no Spring Boot executable jar was found under %s", path, dir)
	}
	return best, nil
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func copyTree(src, dst string) error {
	return child.Command("cp", "-R", src, dst).Run()
}

// Checkout is the directory Fetch clones a service into.
func Checkout(work, name string) string { return filepath.Join(work, name, "src") }

// classOutputDirs are the directories, relative to a module, where
// Maven and Gradle leave the classes they compile from the module's
// main sources.
var classOutputDirs = []string{
	"target/classes",
	"build/classes/java/main",
	"build/classes/kotlin/main",
	"build/classes/groovy/main",
}

// ProjectClasses returns the internal names of the classes the build
// compiled from the checkout's own main sources, found in the build
// tools' class output directories at any depth.
func ProjectClasses(checkout string) (map[string]bool, error) {
	out := map[string]bool{}
	err := filepath.WalkDir(checkout, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if d.Name() == ".git" || d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		rel := filepath.ToSlash(p)
		for _, dir := range classOutputDirs {
			if !strings.HasSuffix(rel, "/"+dir) {
				continue
			}
			err := filepath.WalkDir(p, func(q string, e fs.DirEntry, err error) error {
				if err != nil || e.IsDir() {
					return err
				}
				if name, ok := strings.CutSuffix(q, ".class"); ok {
					r, _ := filepath.Rel(p, name)
					out[filepath.ToSlash(r)] = true
				}
				return nil
			})
			if err != nil {
				return err
			}
			return filepath.SkipDir
		}
		return nil
	})
	return out, err
}

// OwnModule reports whether a dependency jar is one of the project's
// own modules: every class the application takes from it was compiled
// from the checkout. A third-party jar never qualifies, whatever its
// name or package.
func OwnModule(project map[string]bool) func(jar string, classes []string) bool {
	return func(jar string, classes []string) bool {
		n := 0
		for _, c := range classes {
			if strings.HasSuffix(c, "package-info") {
				continue
			}
			if !project[c] {
				return false
			}
			n++
		}
		return n > 0
	}
}
