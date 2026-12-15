// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command importcases writes the inputs (case.json and the files) of the
// spring.config.import fixtures, rt/config/testdata/fixtures/imp-*. It
// writes no expected.json: the recorder does that, by running real Spring
// Boot (see ../../README.md, "Re-recording"). The scenario list below was
// fixed before any of them was recorded; a scenario is never changed to
// make it pass.
//
//	go run ./rt/config/testdata/importcases [-fixtures DIR]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type scenario struct {
	name        string
	desc        string
	work        map[string]string // files under work/ (the working directory)
	cp          map[string]string // files under classpath/
	root        map[string]string // files beside work/ and classpath/, in the case directory
	beside      map[string]string // files in the jar's own directory (jar: true)
	jar         bool              // the class path is a jar
	args        []string
	environ     []string
	defaults    map[string]string
	queries     []string
	unsupported string
}

func pr(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// files is a path-to-content map built from alternating arguments.
func files(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

// kfile is a properties file that sets k and file to its own name.
func kfile(name string, extra ...string) string {
	return pr(append([]string{"k=" + name, "file=" + name}, extra...)...)
}

// app is an application.properties that declares an import.
func app(imp string, extra ...string) string {
	return pr(append([]string{"k=base", "spring.config.import=" + imp}, extra...)...)
}

var all []scenario

func add(s scenario) { all = append(all, s) }

func main() {
	fixtures := flag.String("fixtures", "rt/config/testdata/fixtures", "fixtures directory")
	flag.Parse()
	sort.SliceStable(all, func(i, j int) bool { return all[i].name < all[j].name })
	for _, s := range all {
		if err := write(*fixtures, s); err != nil {
			fmt.Fprintln(os.Stderr, "importcases:", s.name, err)
			os.Exit(1)
		}
	}
	fmt.Println("wrote", len(all), "cases")
}

func write(fixtures string, s scenario) error {
	dir := filepath.Join(fixtures, s.name)
	if err := os.RemoveAll(filepath.Join(dir, "work")); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, "classpath")); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	put := func(base string, m map[string]string) error {
		for p, content := range m {
			full := filepath.Join(dir, base, p)
			if strings.HasSuffix(p, "/") {
				return fmt.Errorf("file path %q ends in a slash", p)
			}
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	if err := os.RemoveAll(filepath.Join(dir, "beside-jar")); err != nil {
		return err
	}
	for base, m := range map[string]map[string]string{"work": s.work, "classpath": s.cp, ".": s.root, "beside-jar": s.beside} {
		if err := put(base, m); err != nil {
			return err
		}
	}
	queries := append([]string{"k", "file"}, s.queries...)
	c := map[string]any{"description": s.desc, "queries": queries}
	if len(s.args) > 0 {
		c["args"] = s.args
	}
	if len(s.environ) > 0 {
		c["environ"] = s.environ
	}
	if len(s.defaults) > 0 {
		c["defaults"] = s.defaults
	}
	if s.unsupported != "" {
		c["unsupported"] = s.unsupported
	}
	if s.jar {
		c["classpath_jar"] = true
	}
	out, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "case.json"), append(out, '\n'), 0o644)
}

func init() {
	// --- A: kinds of location, and what a relative one is relative to ---
	add(scenario{name: "imp-a01-relative-optional", desc: "optional: relative properties file beside the declaring application.properties",
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "from.extra=1"))})
	add(scenario{name: "imp-a02-relative-mandatory", desc: "mandatory relative properties file",
		work: files("application.properties", app("extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-a03-yaml-extension", desc: ".yaml import",
		work: files("application.properties", app("optional:extra.yaml"), "extra.yaml", "k: extra\nfile: extra\nfrom:\n  extra: 1\n")})
	add(scenario{name: "imp-a04-yml-extension", desc: ".yml import",
		work: files("application.properties", app("optional:extra.yml"), "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-a05-file-prefix", desc: "file:./ relative location",
		work: files("application.properties", app("optional:file:./extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-a06-absolute-missing-optional", desc: "optional absolute file location that does not exist",
		work: files("application.properties", app("optional:file:/jago-no-such-dir/extra.properties"))})
	add(scenario{name: "imp-a07-absolute-missing-mandatory", desc: "mandatory absolute file location that does not exist",
		work: files("application.properties", app("file:/jago-no-such-dir/extra.properties"))})
	add(scenario{name: "imp-a08-classpath-prefix", desc: "classpath: location without a slash, declared in a file in the working directory",
		work: files("application.properties", app("optional:classpath:extra.properties"), "extra.properties", kfile("work-extra")),
		cp:   files("extra.properties", kfile("cp-extra"))})
	add(scenario{name: "imp-a09-classpath-slash", desc: "classpath:/ location",
		work: files("application.properties", app("optional:classpath:/extra.properties")),
		cp:   files("extra.properties", kfile("cp-extra"))})
	add(scenario{name: "imp-a10-subdirectory", desc: "relative location in a subdirectory",
		work: files("application.properties", app("optional:sub/extra.properties"), "sub/extra.properties", kfile("sub-extra"))})
	add(scenario{name: "imp-a11-dotdot", desc: "relative location above the working directory",
		work: files("application.properties", app("optional:../outside.properties")),
		root: files("outside.properties", kfile("outside"))})
	add(scenario{name: "imp-a12-file-directory", desc: "file: directory import reads application.properties in it",
		work: files("application.properties", app("optional:file:./extras/"), "extras/application.properties", kfile("extras"))})
	add(scenario{name: "imp-a13-classpath-directory", desc: "classpath: directory import",
		work: files("application.properties", app("optional:classpath:/extras/")),
		cp:   files("extras/application.properties", kfile("cp-extras"))})
	add(scenario{name: "imp-a14-directory-two-formats", desc: "directory import with application.properties and application.yml",
		work: files("application.properties", app("optional:file:./extras/"), "extras/application.properties", kfile("extras-props", "only.props=1"),
			"extras/application.yml", "k: extras-yml\nfile: extras-yml\nonly:\n  yml: 1\n")})
	add(scenario{name: "imp-a15-directory-missing-optional", desc: "optional directory that does not exist",
		work: files("application.properties", app("optional:file:./nodir/"))})
	add(scenario{name: "imp-a16-directory-missing-mandatory", desc: "mandatory directory that does not exist",
		work: files("application.properties", app("file:./nodir/"))})
	add(scenario{name: "imp-a17-directory-without-config", desc: "mandatory file: directory that exists and holds no config file",
		work: files("application.properties", app("file:./extras/"), "extras/readme.txt", "nothing\n")})
	add(scenario{name: "imp-a18-classpath-directory-without-config", desc: "mandatory classpath: directory with no config file",
		work: files("application.properties", app("classpath:/extras/")),
		cp:   files("extras/readme.txt", "nothing\n")})
	add(scenario{name: "imp-a19-hint-properties", desc: "extensionless file with the [.properties] hint",
		work: files("application.properties", app("optional:file:./extra[.properties]"), "extra", kfile("extra"))})
	add(scenario{name: "imp-a20-hint-yaml", desc: "extensionless file with the [.yaml] hint",
		work: files("application.properties", app("optional:extra[.yaml]"), "extra", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-a21-extensionless-mandatory", desc: "mandatory extensionless file with no hint",
		work: files("application.properties", app("extra"), "extra", kfile("extra"))})
	add(scenario{name: "imp-a22-extensionless-optional", desc: "optional extensionless file with no hint",
		work: files("application.properties", app("optional:extra"), "extra", kfile("extra"))})
	add(scenario{name: "imp-a23-resource-prefix", desc: "resource: prefix",
		work: files("application.properties", app("optional:resource:extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-a24-upper-case-extension", desc: "upper case extension",
		work: files("application.properties", app("optional:Extra.PROPERTIES"), "Extra.PROPERTIES", kfile("extra"))})
	add(scenario{name: "imp-a25-xml-properties", desc: "an XML properties file is refused by name",
		unsupported: "XML properties files",
		work: files("application.properties", app("optional:extra.xml"), "extra.xml",
			"<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE properties SYSTEM \"http://java.sun.com/dtd/properties.dtd\">\n<properties>\n<entry key=\"k\">xml</entry>\n</properties>\n")})
	add(scenario{name: "imp-a26-semicolon-group", desc: "two files in one location joined by ;",
		work: files("application.properties", app("optional:extra.properties;second.properties"), "extra.properties", kfile("extra"), "second.properties", kfile("second"))})
	add(scenario{name: "imp-a27-wildcard-file", desc: "file wildcard */ in an import",
		work: files("application.properties", app("optional:file:./config/*/extra.properties"),
			"config/a/extra.properties", kfile("a-extra"), "config/b/extra.properties", kfile("b-extra"))})
	add(scenario{name: "imp-a28-wildcard-directory", desc: "directory wildcard */ in an import",
		work: files("application.properties", app("optional:file:./config/*/"),
			"config/a/application.properties", kfile("a-app"), "config/b/application.properties", kfile("b-app"))})
	add(scenario{name: "imp-a29-classpath-wildcard", desc: "classpath: wildcard is refused by name",
		unsupported: "wildcard class path locations",
		work:        files("application.properties", app("optional:classpath:/config/*/extra.properties")),
		cp:          files("config/a/extra.properties", kfile("cp-a"))})
	add(scenario{name: "imp-a30-directory-without-slash", desc: "optional directory location without the trailing slash",
		work: files("application.properties", app("optional:file:./extras"), "extras/application.properties", kfile("extras"))})
	add(scenario{name: "imp-a31-dot-slash-no-prefix", desc: "./ relative location with no prefix",
		work: files("application.properties", app("optional:./extra.properties"), "extra.properties", kfile("extra"))})

	// --- B: missing locations ---
	add(scenario{name: "imp-b01-optional-missing", desc: "optional file that does not exist",
		work: files("application.properties", app("optional:extra.properties"))})
	add(scenario{name: "imp-b02-mandatory-missing-file", desc: "mandatory file that does not exist",
		work: files("application.properties", app("extra.properties"))})
	add(scenario{name: "imp-b03-mandatory-missing-classpath", desc: "mandatory classpath: resource that does not exist",
		work: files("application.properties", app("classpath:extra.properties"))})
	add(scenario{name: "imp-b04-on-not-found-ignore-arg", desc: "--spring.config.on-not-found=ignore with a mandatory import that is missing",
		args: []string{"--spring.config.on-not-found=ignore"},
		work: files("application.properties", app("extra.properties"))})
	add(scenario{name: "imp-b05-on-not-found-in-file", desc: "on-not-found=ignore in the file that declares the import is not read in time",
		work: files("application.properties", app("extra.properties", "spring.config.on-not-found=ignore"))})
	add(scenario{name: "imp-b06-on-not-found-ignore-directory", desc: "on-not-found=ignore with a mandatory missing directory",
		args: []string{"--spring.config.on-not-found=ignore"},
		work: files("application.properties", app("file:./nodir/"))})
	add(scenario{name: "imp-b07-two-one-missing", desc: "optional file that exists, then a mandatory one that is missing",
		work: files("application.properties", app("optional:a.properties,b.properties"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-b08-empty-value", desc: "spring.config.import with an empty value",
		work: files("application.properties", app(""))})
	add(scenario{name: "imp-b09-optional-then-mandatory-missing", desc: "the same missing file, optional then mandatory",
		work: files("application.properties", app("optional:x.properties,x.properties"))})
	add(scenario{name: "imp-b10-mandatory-then-optional-missing", desc: "the same missing file, mandatory then optional",
		work: files("application.properties", app("x.properties,optional:x.properties"))})
	add(scenario{name: "imp-b11-optional-and-mandatory-present", desc: "the same existing file, optional then mandatory",
		work: files("application.properties", app("optional:x.properties,x.properties"), "x.properties", kfile("x"))})
	add(scenario{name: "imp-b12-on-not-found-ignore-env", desc: "SPRING_CONFIG_ON_NOT_FOUND=ignore",
		environ: []string{"SPRING_CONFIG_ON_NOT_FOUND=ignore"},
		work:    files("application.properties", app("extra.properties"))})
	add(scenario{name: "imp-b13-ignore-keeps-the-rest", desc: "on-not-found=ignore skips a missing mandatory file and loads the next",
		args: []string{"--spring.config.on-not-found=ignore"},
		work: files("application.properties", app("a.properties,optional:b.properties"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-b14-empty-yaml-file", desc: "imported YAML file that is empty",
		work: files("application.properties", app("extra.yml"), "extra.yml", "")})
	add(scenario{name: "imp-b15-empty-properties-file", desc: "imported properties file that is empty",
		work: files("application.properties", app("extra.properties"), "extra.properties", "")})
	add(scenario{name: "imp-b16-mandatory-missing-with-profile", desc: "mandatory file missing with a profile active",
		args: []string{"--spring.profiles.active=dev"},
		work: files("application.properties", app("extra.properties"), "extra-dev.properties", kfile("extra-dev"))})

	// --- C: where the import is declared ---
	add(scenario{name: "imp-c01-in-profile-file", desc: "import declared in application-dev.properties",
		args: []string{"--spring.profiles.active=dev"},
		work: files("application.properties", kfile("base"), "application-dev.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-c02-in-classpath-file", desc: "import declared in a class path application.properties resolves against the class path",
		work: files("extra.properties", kfile("work-extra")),
		cp:   files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("cp-extra"))})
	add(scenario{name: "imp-c03-in-classpath-config", desc: "import declared in classpath:/config/application.properties",
		cp: files("config/application.properties", app("optional:extra.properties"), "config/extra.properties", kfile("cp-config-extra"),
			"extra.properties", kfile("cp-extra"))})
	add(scenario{name: "imp-c04-in-work-config", desc: "import declared in ./config/application.properties",
		work: files("config/application.properties", app("optional:extra.properties"), "config/extra.properties", kfile("config-extra"),
			"extra.properties", kfile("work-extra"))})
	add(scenario{name: "imp-c05-yaml-scalar", desc: "import declared in application.yml as a scalar",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import: optional:extra.yml\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-c06-yaml-list", desc: "import declared in application.yml as a list",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import:\n      - optional:a.yml\n      - optional:b.yml\n",
			"a.yml", "k: a\nfile: a\nonly-a: 1\n", "b.yml", "k: b\nfile: b\nonly-b: 1\n")})
	add(scenario{name: "imp-c07-properties-indexed", desc: "import declared as spring.config.import[0] and [1]",
		work: files("application.properties", pr("k=base", "spring.config.import[0]=optional:a.properties", "spring.config.import[1]=optional:b.properties"),
			"a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c08-comma-separated", desc: "two imports separated by a comma",
		work: files("application.properties", app("optional:a.properties,optional:b.properties"), "a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c09-argument", desc: "--spring.config.import, relative to the working directory",
		args: []string{"--spring.config.import=optional:extra.properties"},
		work: files("extra.properties", kfile("extra"))})
	add(scenario{name: "imp-c10-environment", desc: "SPRING_CONFIG_IMPORT",
		environ: []string{"SPRING_CONFIG_IMPORT=optional:extra.properties"},
		work:    files("extra.properties", kfile("extra"))})
	add(scenario{name: "imp-c11-application-json", desc: "spring.config.import in SPRING_APPLICATION_JSON",
		environ: []string{`SPRING_APPLICATION_JSON={"spring.config.import":"optional:extra.properties"}`},
		work:    files("extra.properties", kfile("extra"))})
	add(scenario{name: "imp-c12-default-properties", desc: "spring.config.import in the SpringApplication default properties",
		defaults: map[string]string{"spring.config.import": "optional:extra.properties"},
		work:     files("extra.properties", kfile("extra"))})
	add(scenario{name: "imp-c13-argument-indexed", desc: "--spring.config.import[0] and [1]",
		args: []string{"--spring.config.import[0]=optional:a.properties", "--spring.config.import[1]=optional:b.properties"},
		work: files("a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c14-environment-indexed", desc: "SPRING_CONFIG_IMPORT_0 and _1",
		environ: []string{"SPRING_CONFIG_IMPORT_0=optional:a.properties", "SPRING_CONFIG_IMPORT_1=optional:b.properties"},
		work:    files("a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c15-application-json-array", desc: "spring.config.import as a JSON array",
		environ: []string{`SPRING_APPLICATION_JSON={"spring":{"config":{"import":["optional:a.properties","optional:b.properties"]}}}`},
		work:    files("a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c16-argument-and-file", desc: "an import from an argument and another from application.properties",
		args: []string{"--spring.config.import=optional:a.properties"},
		work: files("application.properties", app("optional:b.properties"), "a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c17-properties-and-yml-declare", desc: "application.properties and application.yml both declare an import",
		work: files("application.properties", app("optional:a.properties"), "application.yml", "k: yml\nspring:\n  config:\n    import: optional:b.properties\n",
			"a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-c18-root-and-config-declare", desc: "./application.properties and ./config/application.properties both import a.properties",
		work: files("application.properties", app("optional:a.properties"), "a.properties", kfile("work-a"),
			"config/application.properties", app("optional:a.properties"), "config/a.properties", kfile("config-a"))})
	add(scenario{name: "imp-c19-argument-classpath", desc: "--spring.config.import with a classpath: location",
		args: []string{"--spring.config.import=optional:classpath:extra.properties"},
		cp:   files("extra.properties", kfile("cp-extra"))})
	add(scenario{name: "imp-c20-argument-directory", desc: "--spring.config.import with a directory",
		args: []string{"--spring.config.import=optional:file:./extras/"},
		work: files("extras/application.properties", kfile("extras"))})
	add(scenario{name: "imp-c21-argument-sub-chain", desc: "an argument import of sub/a.properties, which imports b.properties",
		args: []string{"--spring.config.import=optional:sub/a.properties"},
		work: files("sub/a.properties", kfile("sub-a", "spring.config.import=optional:b.properties"), "sub/b.properties", kfile("sub-b"), "b.properties", kfile("work-b"))})

	// --- D: precedence, order, chains, cycles ---
	add(scenario{name: "imp-d01-imported-beats-declaring", desc: "the imported file against the file that declares it",
		work: files("application.properties", app("optional:extra.properties", "own=declaring"), "extra.properties", kfile("extra", "own=extra"))})
	add(scenario{name: "imp-d02-imported-vs-profile-file", desc: "an imported file against application-dev.properties",
		args: []string{"--spring.profiles.active=dev"},
		work: files("application.properties", app("optional:extra.properties"), "application-dev.properties", kfile("app-dev"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-d03-argument-beats-imported", desc: "a command line argument against an imported file",
		args: []string{"--k=cli"},
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-d04-environment-beats-imported", desc: "an environment variable against an imported file",
		environ: []string{"K=env"},
		work:    files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-d05-order-of-two", desc: "two imports that set the same key",
		work: files("application.properties", app("optional:a.properties,optional:b.properties"), "a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-d06-order-of-two-yaml", desc: "two YAML imports that set the same key",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import:\n      - optional:a.yml\n      - optional:b.yml\n", "a.yml", "k: a\nfile: a\n", "b.yml", "k: b\nfile: b\n")})
	add(scenario{name: "imp-d07-chain", desc: "application imports a, which imports b, which imports c",
		work: files("application.properties", app("optional:a.properties"),
			"a.properties", kfile("a", "spring.config.import=optional:b.properties"),
			"b.properties", kfile("b", "spring.config.import=optional:c.properties"),
			"c.properties", kfile("c"))})
	add(scenario{name: "imp-d08-cycle", desc: "a imports b and b imports a",
		work: files("application.properties", app("optional:a.properties"),
			"a.properties", kfile("a", "spring.config.import=optional:b.properties"),
			"b.properties", kfile("b", "spring.config.import=optional:a.properties"))})
	add(scenario{name: "imp-d09-self-import", desc: "a file that imports itself",
		work: files("application.properties", app("optional:a.properties"), "a.properties", kfile("a", "spring.config.import=optional:a.properties"))})
	add(scenario{name: "imp-d10-same-file-twice", desc: "the same file listed twice",
		work: files("application.properties", app("optional:a.properties,optional:a.properties"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-d11-two-spellings", desc: "the same file as a.properties and ./a.properties",
		work: files("application.properties", app("optional:a.properties,optional:./a.properties"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-d12-shared-import-of-two-files", desc: "c.properties imported by a.properties and by application.yml",
		work: files("application.properties", app("optional:a.properties"), "application.yml", "yml: 1\nspring:\n  config:\n    import: optional:c.properties\n",
			"a.properties", kfile("a", "spring.config.import=optional:c.properties"), "c.properties", kfile("c"))})
	add(scenario{name: "imp-d13-custom-location", desc: "an import in a file read through spring.config.location",
		args: []string{"--spring.config.location=file:./custom/"},
		work: files("custom/application.properties", app("optional:extra.properties"), "custom/extra.properties", kfile("custom-extra"),
			"extra.properties", kfile("work-extra"))})
	add(scenario{name: "imp-d14-additional-location", desc: "an imported file against spring.config.additional-location",
		args: []string{"--spring.config.additional-location=file:./add/"},
		work: files("application.properties", app("optional:a.properties"), "add/application.properties", kfile("add"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-d15-default-properties", desc: "an imported file against default properties",
		defaults: map[string]string{"k": "default", "only.default": "1"},
		work:     files("application.properties", app("optional:a.properties"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-d16-relative-to-the-importing-file", desc: "a file in sub/ imports b.properties: sub/b.properties, not ./b.properties",
		work: files("application.properties", app("optional:sub/a.properties"), "sub/a.properties", kfile("sub-a", "spring.config.import=optional:b.properties"),
			"sub/b.properties", kfile("sub-b"), "b.properties", kfile("work-b"))})
	add(scenario{name: "imp-d17-dotdot-from-imported", desc: "a file in sub/ imports ../c.properties",
		work: files("application.properties", app("optional:sub/a.properties"), "sub/a.properties", kfile("sub-a", "spring.config.import=optional:../c.properties"),
			"c.properties", kfile("work-c"))})
	add(scenario{name: "imp-d18-classpath-chain", desc: "a class path file in sub/ imports b.properties",
		cp: files("application.properties", app("optional:classpath:sub/a.properties"),
			"sub/a.properties", kfile("cp-sub-a", "spring.config.import=optional:b.properties"),
			"sub/b.properties", kfile("cp-sub-b"), "b.properties", kfile("cp-b"))})
	add(scenario{name: "imp-d19-file-to-classpath", desc: "a file import that imports a classpath: location",
		work: files("application.properties", app("optional:a.properties"), "a.properties", kfile("a", "spring.config.import=optional:classpath:b.properties")),
		cp:   files("b.properties", kfile("cp-b"))})
	add(scenario{name: "imp-d20-classpath-to-file", desc: "a class path import that imports a file: location",
		cp:   files("application.properties", app("optional:a.properties"), "a.properties", kfile("cp-a", "spring.config.import=optional:file:./b.properties")),
		work: files("b.properties", kfile("work-b"))})
	add(scenario{name: "imp-d21-directory-chain", desc: "a directory import whose application.properties imports more.properties",
		work: files("application.properties", app("optional:file:./extras/"), "extras/application.properties", kfile("extras", "spring.config.import=optional:more.properties"),
			"extras/more.properties", kfile("extras-more"), "more.properties", kfile("work-more"))})
	add(scenario{name: "imp-d22-three-levels", desc: "application imports a and b; a imports a1 and a2; b imports b1",
		work: files("application.properties", app("optional:a.properties,optional:b.properties"),
			"a.properties", kfile("a", "spring.config.import=optional:a1.properties,optional:a2.properties"),
			"b.properties", kfile("b", "spring.config.import=optional:b1.properties"),
			"a1.properties", kfile("a1"), "a2.properties", kfile("a2"), "b1.properties", kfile("b1"))})
	add(scenario{name: "imp-d23-two-documents-import", desc: "two YAML documents, each importing a file",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import: optional:a.yml\n---\nk2: second\nspring:\n  config:\n    import: optional:b.yml\n",
			"a.yml", "k: a\nfile: a\n", "b.yml", "k: b\nfile: b\n")})

	// --- E: profiles ---
	dev := []string{"--spring.profiles.active=dev"}
	add(scenario{name: "imp-e01-profile-variant", desc: "extra-dev.properties beside extra.properties with profile dev",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "only.base=1"), "extra-dev.properties", kfile("extra-dev", "only.dev=1"))})
	add(scenario{name: "imp-e02-default-profile-variant", desc: "extra-default.properties with no profile active",
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"), "extra-default.properties", kfile("extra-default"))})
	add(scenario{name: "imp-e03-variant-vs-application-profile-file", desc: "extra-dev.properties against application-dev.properties",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "application-dev.properties", kfile("app-dev"),
			"extra.properties", kfile("extra"), "extra-dev.properties", kfile("extra-dev"))})
	add(scenario{name: "imp-e04-variant-yaml", desc: "extra-dev.yml beside extra.yml",
		args: dev,
		work: files("application.properties", app("optional:extra.yml"), "extra.yml", "k: extra\nfile: extra\n", "extra-dev.yml", "k: extra-dev\nfile: extra-dev\n")})
	add(scenario{name: "imp-e05-variant-only-optional", desc: "only the profile variant exists; the optional base file does not",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "extra-dev.properties", kfile("extra-dev"))})
	add(scenario{name: "imp-e06-variant-only-mandatory", desc: "only the profile variant exists; the mandatory base file does not",
		args: dev,
		work: files("application.properties", app("extra.properties"), "extra-dev.properties", kfile("extra-dev"))})
	add(scenario{name: "imp-e07-profile-from-imported-file", desc: "an imported file activates a profile that has an application file",
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "spring.profiles.active=dev"),
			"application-dev.properties", kfile("app-dev"), "extra-dev.properties", kfile("extra-dev"))})
	add(scenario{name: "imp-e08-variant-activates-profile", desc: "a profile variant that sets spring.profiles.active is invalid",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"), "extra-dev.properties", kfile("extra-dev", "spring.profiles.active=prod"))})
	add(scenario{name: "imp-e09-include-from-imported-file", desc: "an imported file includes a profile",
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "spring.profiles.include=inc"),
			"application-inc.properties", kfile("app-inc"), "extra-inc.properties", kfile("extra-inc"))})
	add(scenario{name: "imp-e10-on-profile-document-imports", desc: "a document for profile dev declares the import",
		args: dev,
		work: files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:extra.yml\nk2: in-dev-document\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-e11-on-profile-document-inactive", desc: "the same layout with profile prod: the import is not made",
		args: []string{"--spring.profiles.active=prod"},
		work: files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:extra.yml\nk2: in-dev-document\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-e12-imported-multidocument", desc: "an imported YAML file with a document for dev and one for prod",
		args: dev,
		work: files("application.properties", app("optional:extra.yml"),
			"extra.yml", "k: extra\nfile: extra\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\nk: extra-dev-doc\n---\nspring:\n  config:\n    activate:\n      on-profile: prod\nk: extra-prod-doc\n")})
	add(scenario{name: "imp-e13-first-document-imports", desc: "the first of two documents imports; the second sets keys",
		work: files("application.yml", "spring:\n  config:\n    import: optional:extra.yml\nk: first\n---\nk: second\nfile: second\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-e14-profile-group", desc: "a profile group: variants of both members of the group are read",
		args: []string{"--spring.profiles.active=a", "--spring.profiles.group.a=b"},
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"),
			"extra-a.properties", kfile("extra-a"), "extra-b.properties", kfile("extra-b"))})
	add(scenario{name: "imp-e15-imported-document-activation", desc: "an imported properties file that applies only to dev",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "spring.config.activate.on-profile=dev"))})
	add(scenario{name: "imp-e16-imported-document-activation-inactive", desc: "the same file with profile prod",
		args: []string{"--spring.profiles.active=prod"},
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "spring.config.activate.on-profile=dev"))})
	add(scenario{name: "imp-e17-negated-profile-document", desc: "a document for !dev declares the import",
		args: []string{"--spring.profiles.active=prod"},
		work: files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-profile: \"!dev\"\n    import: optional:extra.yml\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-e18-default-profile-file-imports", desc: "application-default.properties declares the import",
		work: files("application.properties", kfile("base"), "application-default.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-e19-directory-profile-variant", desc: "a directory import with a profile: extras/application-dev.properties",
		args: dev,
		work: files("application.properties", app("optional:file:./extras/"), "extras/application.properties", kfile("extras"), "extras/application-dev.properties", kfile("extras-dev"))})
	add(scenario{name: "imp-e20-two-profiles-order", desc: "profiles a and b: extra-a then extra-b",
		args: []string{"--spring.profiles.active=a,b"},
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"), "extra-a.properties", kfile("extra-a"), "extra-b.properties", kfile("extra-b"))})
	add(scenario{name: "imp-e21-variant-imports-further", desc: "extra-dev.properties declares an import of its own",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"),
			"extra-dev.properties", kfile("extra-dev", "spring.config.import=optional:more.properties"), "more.properties", kfile("more"))})
	add(scenario{name: "imp-e22-chain-with-variants", desc: "a imports b; application, a and b all have dev variants",
		args: dev,
		work: files("application.properties", app("optional:a.properties"), "application-dev.properties", kfile("app-dev"),
			"a.properties", kfile("a", "spring.config.import=optional:b.properties"), "a-dev.properties", kfile("a-dev"),
			"b.properties", kfile("b"), "b-dev.properties", kfile("b-dev"))})
	add(scenario{name: "imp-e23-classpath-variant", desc: "a class path import with a dev variant",
		args: dev,
		work: files("application.properties", app("optional:classpath:extra.properties")),
		cp:   files("extra.properties", kfile("cp-extra"), "extra-dev.properties", kfile("cp-extra-dev"))})
	add(scenario{name: "imp-e24-legacy-profiles-in-imported", desc: "an imported file with the pre-2.4 spring.profiles key",
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "spring.profiles=dev"))})
	add(scenario{name: "imp-e25-profile-activated-in-first-import-document", desc: "an import in a document that is inactive until an imported file activates a profile",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import: optional:a.properties\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:b.properties\n",
			"a.properties", kfile("a", "spring.profiles.active=dev"), "b.properties", kfile("b"))})

	// --- F: placeholders in the import value ---
	add(scenario{name: "imp-f01-placeholder-same-file", desc: "a placeholder resolved from the declaring file",
		work: files("application.properties", pr("k=base", "imp.name=extra", "spring.config.import=optional:${imp.name}.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f02-placeholder-environment", desc: "a placeholder resolved from an environment variable",
		environ: []string{"IMP_NAME=extra"},
		work:    files("application.properties", app("optional:${imp.name}.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f03-placeholder-argument", desc: "a placeholder resolved from an argument",
		args: []string{"--imp.name=extra"},
		work: files("application.properties", app("optional:${imp.name}.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f04-placeholder-from-profile-file", desc: "a placeholder defined only in a profile file, which is not read yet",
		args: dev,
		work: files("application.properties", app("optional:${imp.name}.properties"), "application-dev.properties", kfile("app-dev", "imp.name=extra"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f05-placeholder-from-imported-file", desc: "a placeholder defined only in a file the same line imports",
		work: files("application.properties", app("optional:a.properties,optional:${imp.name}.properties"), "a.properties", kfile("a", "imp.name=extra"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f06-placeholder-default", desc: "a placeholder with a default that applies",
		work: files("application.properties", app("optional:${nope:extra}.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f07-placeholder-unresolvable", desc: "an unresolvable placeholder in an optional import",
		work: files("application.properties", app("optional:${nope}.properties"))})
	add(scenario{name: "imp-f08-placeholder-empty", desc: "a placeholder that resolves to empty",
		work: files("application.properties", app("${IMP:}"))})
	add(scenario{name: "imp-f09-placeholder-directory", desc: "a placeholder in a directory import",
		work: files("application.properties", pr("k=base", "dir.name=extras", "spring.config.import=optional:file:./${dir.name}/"), "extras/application.properties", kfile("extras"))})
	add(scenario{name: "imp-f10-placeholder-profile", desc: "spring.profiles.active inside the import value",
		args: dev,
		work: files("application.properties", app("optional:extra-${spring.profiles.active:none}.properties"), "extra-dev.properties", kfile("extra-dev"), "extra-none.properties", kfile("extra-none"))})
	add(scenario{name: "imp-f11-placeholder-in-imported-import", desc: "a placeholder in the import an imported file declares",
		work: files("application.properties", app("optional:a.properties"), "a.properties", kfile("a", "next=b", "spring.config.import=optional:${next}.properties"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-f12-placeholder-from-sibling-yml", desc: "a placeholder defined in application.yml, imported by application.properties",
		work: files("application.properties", app("optional:${imp.name}.properties"), "application.yml", "imp:\n  name: extra\n", "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f13-placeholder-from-inactive-document", desc: "a placeholder defined only in a document that does not apply",
		work: files("application.properties", app("optional:${imp.name}.properties"),
			"application.yml", "---\nspring:\n  config:\n    activate:\n      on-profile: prod\nimp:\n  name: extra\n", "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f14-placeholder-default-properties", desc: "a placeholder resolved from default properties",
		defaults: map[string]string{"imp.name": "extra"},
		work:     files("application.properties", app("optional:${imp.name}.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-f15-placeholder-in-argument-import", desc: "a placeholder in an imported value from an argument",
		args: []string{"--spring.config.import=optional:${imp.name}.properties", "--imp.name=extra"},
		work: files("extra.properties", kfile("extra"))})

	// --- G: kinds that stay refused by name ---
	refused := func(name, imp, feature string, optional bool) {
		loc := imp
		if optional {
			loc = "optional:" + imp
		}
		add(scenario{name: name, desc: "import of " + loc + " is refused by name", unsupported: feature,
			work: files("application.properties", app(loc))})
	}
	add(scenario{name: "imp-g01-configtree-optional", desc: "a missing optional config tree contributes nothing", work: files("application.properties", app("optional:configtree:./tree/"))})
	add(scenario{name: "imp-g02-configtree-mandatory", desc: "a missing mandatory config tree fails", work: files("application.properties", app("configtree:./tree/"))})
	refused("imp-g03-secretmanager-optional", "sm://my-secret", "spring.config.import", true)
	refused("imp-g04-secretmanager-mandatory", "sm://my-secret", "spring.config.import", false)
	refused("imp-g05-vault-optional", "vault://secret/app", "spring.config.import", true)
	refused("imp-g06-vault-mandatory", "vault://secret/app", "spring.config.import", false)
	refused("imp-g07-consul", "consul:", "spring.config.import", true)
	refused("imp-g08-zookeeper", "zookeeper:", "spring.config.import", true)
	refused("imp-g09-configserver", "configserver:http://localhost:8888", "spring.config.import", true)
	refused("imp-g10-nacos", "nacos:app.yaml", "spring.config.import", true)
	refused("imp-g11-aws-parameterstore", "aws-parameterstore:/config/app/", "spring.config.import", true)
	refused("imp-g12-aws-secretsmanager", "aws-secretsmanager:app-secret", "spring.config.import", true)
	refused("imp-g13-kubernetes", "kubernetes:", "spring.config.import", true)
	refused("imp-g14-unknown-prefix", "custom:thing", "spring.config.import", true)
	refused("imp-g15-http", "http://localhost:1/extra.properties", "URL config locations", true)
	refused("imp-g16-https", "https://localhost:1/extra.yml", "URL config locations", true)
	// Recorded as accepted by mistake of the scenario's author: Boot stops on classpath*:
	// whoever declares it (README, rev-12), so it is an ordinary error case, not a refusal.
	add(scenario{name: "imp-g17-classpath-star", desc: "classpath*: is an error in Boot too",
		work: files("application.properties", app("optional:classpath*:extra.properties"))})
	refused("imp-g18-jar-url", "jar:file:./x.jar!/extra.properties", "URL config locations", true)
	add(scenario{name: "imp-g19-yaml-list-with-refused", desc: "a refused kind inside a YAML list after a good import", unsupported: "spring.config.import",
		work: files("application.yml", "spring:\n  config:\n    import:\n      - optional:a.yml\n      - optional:vault://secret/app\n", "a.yml", "k: a\nfile: a\n")})
	add(scenario{name: "imp-g20-argument", desc: "a refused kind in --spring.config.import", unsupported: "spring.config.import",
		args: []string{"--spring.config.import=optional:sm://my-secret"}})
	add(scenario{name: "imp-g21-environment", desc: "a refused kind in SPRING_CONFIG_IMPORT", unsupported: "spring.config.import",
		environ: []string{"SPRING_CONFIG_IMPORT=optional:vault://secret/app"}})
	add(scenario{name: "imp-g22-application-json", desc: "a refused kind in SPRING_APPLICATION_JSON", unsupported: "spring.config.import",
		environ: []string{`SPRING_APPLICATION_JSON={"spring.config.import":"optional:consul:"}`}})
	add(scenario{name: "imp-g23-in-imported-file", desc: "a refused kind declared by an imported file", unsupported: "spring.config.import",
		work: files("application.properties", app("optional:a.properties"), "a.properties", kfile("a", "spring.config.import=optional:vault://secret/app"))})
	add(scenario{name: "imp-g24-inactive-document", desc: "a refused kind in a document that does not apply is accepted, as Boot accepts it",
		work: files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-profile: never\n    import: optional:vault://secret/app\n")})
	add(scenario{name: "imp-g25-second-part-of-group", desc: "a refused kind as the second part of a ; group", unsupported: "spring.config.import",
		work: files("application.properties", app("optional:a.properties;optional:vault://secret/app"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-g26-after-resource-prefix", desc: "a refused kind behind the resource: prefix", unsupported: "spring.config.import",
		work: files("application.properties", app("optional:resource:vault://secret/app"))})
	add(scenario{name: "imp-g27-configtree-in-argument", desc: "a config tree imported by argument",
		args: []string{"--spring.config.import=optional:configtree:./tree/"}})
	add(scenario{name: "imp-g28-in-profile-file", desc: "a refused kind in application-dev.properties", unsupported: "spring.config.import",
		args: dev,
		work: files("application.properties", kfile("base"), "application-dev.properties", app("optional:sm://my-secret"))})
	add(scenario{name: "imp-g29-refused-wins-over-missing-files", desc: "a refused kind after a missing mandatory file", unsupported: "spring.config.import",
		work: files("application.properties", app("missing.properties,optional:nacos:app.yaml"))})

	// --- H: the pilot's shape: a jar's application.properties imports optional:oidc.properties ---
	pilot := pr("server.port=8080", "spring.application.name=pilot", "oidc.issuer=${OIDC_ISSUER:https://issuer.example}", "spring.config.import=optional:oidc.properties")
	oidc := func(where string) string { return pr("oidc.client-id=" + where) }
	pq := []string{"oidc.client-id", "oidc.issuer", "server.port", "spring.application.name"}
	add(scenario{name: "imp-h01-pilot-nowhere", desc: "the pilot: no oidc.properties anywhere", jar: true, queries: pq,
		cp: files("application.properties", pilot)})
	add(scenario{name: "imp-h02-pilot-working-directory", desc: "the pilot: oidc.properties in the working directory", jar: true, queries: pq,
		cp: files("application.properties", pilot), work: files("oidc.properties", oidc("working-directory"))})
	add(scenario{name: "imp-h03-pilot-beside-jar", desc: "the pilot: oidc.properties in the jar's own directory", jar: true, queries: pq,
		cp: files("application.properties", pilot), work: files("keep.txt", "the working directory\n"), beside: files("oidc.properties", oidc("beside-jar"))})
	add(scenario{name: "imp-h04-pilot-classpath", desc: "the pilot: oidc.properties inside the jar", jar: true, queries: pq,
		cp: files("application.properties", pilot, "oidc.properties", oidc("classpath"))})
	add(scenario{name: "imp-h05-pilot-config-directory", desc: "the pilot: oidc.properties under ./config/", jar: true, queries: pq,
		cp: files("application.properties", pilot), work: files("config/oidc.properties", oidc("work-config"))})
	add(scenario{name: "imp-h06-pilot-all-five", desc: "the pilot: oidc.properties in all five places", jar: true, queries: pq,
		cp:   files("application.properties", pilot, "oidc.properties", oidc("classpath")),
		work: files("oidc.properties", oidc("working-directory"), "config/oidc.properties", oidc("work-config")), beside: files("oidc.properties", oidc("beside-jar"))})
	add(scenario{name: "imp-h07-pilot-mandatory-nowhere", desc: "the pilot with the import mandatory and no file", jar: true, queries: pq,
		cp: files("application.properties", strings.Replace(pilot, "optional:", "", 1))})
	add(scenario{name: "imp-h08-pilot-mandatory-classpath", desc: "the pilot with the import mandatory and the file in the jar", jar: true, queries: pq,
		cp: files("application.properties", strings.Replace(pilot, "optional:", "", 1), "oidc.properties", oidc("classpath"))})
	add(scenario{name: "imp-h09-pilot-profile-variant", desc: "the pilot with profile dev and oidc-dev.properties in the jar", jar: true, queries: pq, args: dev,
		cp: files("application.properties", pilot, "oidc.properties", oidc("classpath"), "oidc-dev.properties", oidc("classpath-dev"))})
	add(scenario{name: "imp-h10-pilot-explicit-file-and-classpath", desc: "the pilot declaring file:./ and the class path import both", jar: true, queries: pq,
		cp:   files("application.properties", strings.Replace(pilot, "optional:oidc.properties", "optional:file:./oidc.properties,optional:oidc.properties", 1), "oidc.properties", oidc("classpath")),
		work: files("oidc.properties", oidc("working-directory"))})
	add(scenario{name: "imp-h11-pilot-config-in-jar", desc: "the pilot's import declared in config/application.properties inside the jar", jar: true, queries: pq,
		cp: files("config/application.properties", pilot, "config/oidc.properties", oidc("classpath-config"), "oidc.properties", oidc("classpath"))})
	add(scenario{name: "imp-h12-pilot-work-application-overrides", desc: "the pilot with ./application.properties overriding the jar's keys", jar: true, queries: pq,
		cp:   files("application.properties", pilot, "oidc.properties", oidc("classpath")),
		work: files("application.properties", pr("server.port=9090", "oidc.client-id=work-application"))})
	add(scenario{name: "imp-h13-pilot-explicit-file-only", desc: "the pilot imported as file:./oidc.properties with the file in the working directory", jar: true, queries: pq,
		cp:   files("application.properties", strings.Replace(pilot, "optional:oidc.properties", "optional:file:./oidc.properties", 1)),
		work: files("oidc.properties", oidc("working-directory"))})
	add(scenario{name: "imp-h14-pilot-argument", desc: "the pilot with --spring.config.import=optional:oidc.properties added: relative to the working directory", jar: true, queries: pq,
		args: []string{"--spring.config.import=optional:oidc.properties"},
		cp:   files("application.properties", pilot), work: files("oidc.properties", oidc("working-directory"))})

	// --- I: other shapes ---
	add(scenario{name: "imp-i01-env-location", desc: "an env: location as an import",
		environ: []string{"EXTRA_PROPS=k=from-env-var\nfile=env"},
		work:    files("application.properties", app("optional:env:EXTRA_PROPS"))})
	add(scenario{name: "imp-i02-env-location-yaml-hint", desc: "an env: location with a [.yaml] hint",
		environ: []string{"EXTRA_YAML=k: from-env-yaml\nfile: env-yaml"},
		work:    files("application.properties", app("optional:env:EXTRA_YAML[.yaml]"))})
	add(scenario{name: "imp-i03-config-name", desc: "a directory import with spring.config.name=app",
		args: []string{"--spring.config.name=app"},
		work: files("app.properties", app("optional:file:./extras/"), "extras/app.properties", kfile("extras-app"), "extras/application.properties", kfile("extras-application"))})
	add(scenario{name: "imp-i04-declared-in-wildcard-file", desc: "a file found through ./config/*/ declares a relative import",
		work: files("config/a/application.properties", app("optional:extra.properties"), "config/a/extra.properties", kfile("a-extra"),
			"config/b/application.properties", kfile("b-app"))})
	add(scenario{name: "imp-i05-hint-encoding", desc: "an import with an [encoding=ISO-8859-1] hint",
		work: files("application.properties", app("optional:extra.properties[encoding=ISO-8859-1]"), "extra.properties", "k=caf\xe9\nfile=latin1\n")})
	add(scenario{name: "imp-i06-imported-sets-location", desc: "an imported file that sets spring.config.location and additional-location (read at start only)",
		work: files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra", "spring.config.location=file:./x/", "spring.config.additional-location=file:./y/"),
			"x/application.properties", kfile("x"), "y/application.properties", kfile("y"))})
	add(scenario{name: "imp-i07-imported-multidocument-properties", desc: "an imported properties file with #--- documents, the second for dev",
		args: dev,
		work: files("application.properties", app("optional:extra.properties"), "extra.properties",
			"k=extra\nfile=extra\n#---\nspring.config.activate.on-profile=dev\nk=extra-dev-doc\n")})
	add(scenario{name: "imp-i08-on-cloud-platform", desc: "a document that applies only on kubernetes declares an import",
		work: files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-cloud-platform: kubernetes\n    import: optional:extra.yml\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-i09-on-cloud-platform-active", desc: "the same on kubernetes",
		environ: []string{"KUBERNETES_SERVICE_HOST=10.0.0.1", "KUBERNETES_SERVICE_PORT=443"},
		work:    files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-cloud-platform: kubernetes\n    import: optional:extra.yml\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-i10-import-key-cased-differently", desc: "spring.config.import written spring.config.Import and spring.Config.import",
		work: files("application.properties", pr("k=base", "spring.config.Import=optional:a.properties"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-i11-import-with-whitespace", desc: "an import value with spaces around it and its elements",
		work: files("application.properties", app("  optional:a.properties , optional:b.properties  "), "a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-i12-yaml-imports-properties-and-back", desc: "a YAML file imports a properties file that imports a YAML file",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import: optional:a.properties\n", "a.properties", kfile("a", "spring.config.import=optional:b.yml"), "b.yml", "k: b\nfile: b\n")})

	// --- K: a second batch, fixed before it was recorded: relative paths from other kinds of
	// location, directory variants, deeper chains with profiles ---
	add(scenario{name: "imp-k01-classpath-dotdot", desc: "a class path file in sub/ imports ../c.properties",
		cp: files("application.properties", app("optional:classpath:sub/a.properties"), "sub/a.properties", kfile("cp-sub-a", "spring.config.import=optional:../c.properties"), "c.properties", kfile("cp-c"))})
	add(scenario{name: "imp-k02-absolute-from-classpath", desc: "a class path file imports an absolute path that does not exist",
		cp: files("application.properties", app("optional:/jago-none/x.properties"))})
	add(scenario{name: "imp-k03-space-in-name", desc: "a file name with a space",
		work: files("application.properties", app("optional:extra file.properties"), "extra file.properties", kfile("spaced"))})
	add(scenario{name: "imp-k04-unicode-name", desc: "a file name with a non-ASCII letter",
		work: files("application.properties", app("optional:caf\u00e9.properties"), "caf\u00e9.properties", kfile("unicode"))})
	add(scenario{name: "imp-k05-two-locations-each-imports", desc: "two config locations, each file importing extra.properties beside itself",
		args: []string{"--spring.config.location=optional:file:./one/;optional:file:./two/"},
		work: files("one/application.properties", app("optional:extra.properties"), "one/extra.properties", kfile("one-extra"),
			"two/application.properties", app("optional:extra.properties"), "two/extra.properties", kfile("two-extra"))})
	add(scenario{name: "imp-k06-location-file-imports", desc: "spring.config.location names one file, which imports a sibling",
		args: []string{"--spring.config.location=file:./custom.properties"},
		work: files("custom.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"))})
	add(scenario{name: "imp-k07-additional-location-imports", desc: "a file in spring.config.additional-location imports a sibling",
		args: []string{"--spring.config.additional-location=file:./add/"},
		work: files("add/application.properties", app("optional:extra.properties"), "add/extra.properties", kfile("add-extra"), "extra.properties", kfile("work-extra"))})
	add(scenario{name: "imp-k08-directory-without-prefix", desc: "a relative directory import with no prefix",
		work: files("application.properties", app("optional:extras/"), "extras/application.properties", kfile("extras"))})
	add(scenario{name: "imp-k09-directory-variants-and-subdirectory", desc: "a directory import with a profile variant and a subdirectory",
		args: dev,
		work: files("application.properties", app("optional:file:./extras/"), "extras/application.properties", kfile("extras"), "extras/application-dev.properties", kfile("extras-dev"),
			"extras/sub/application.properties", kfile("extras-sub"))})
	add(scenario{name: "imp-k10-classpath-directory-variant", desc: "a class path directory import with a profile variant",
		args: dev,
		work: files("application.properties", app("optional:classpath:/extras/")),
		cp:   files("extras/application.properties", kfile("cp-extras"), "extras/application-dev.properties", kfile("cp-extras-dev"))})
	add(scenario{name: "imp-k11-two-config-names-directory", desc: "a directory import with spring.config.name=app,common",
		args: []string{"--spring.config.name=app,common"},
		work: files("app.properties", app("optional:file:./extras/"), "extras/app.properties", kfile("extras-app"), "extras/common.properties", kfile("extras-common"))})
	add(scenario{name: "imp-k12-same-file-through-dotdot", desc: "config/../a.properties and a.properties are one file",
		work: files("application.properties", app("optional:config/../a.properties,optional:a.properties"), "a.properties", kfile("a"))})
	add(scenario{name: "imp-k13-profile-expression-document", desc: "a document for 'dev & !prod' declares the import",
		args: dev,
		work: files("application.yml", "k: base\n---\nspring:\n  config:\n    activate:\n      on-profile: \"dev & !prod\"\n    import: optional:extra.yml\n", "extra.yml", "k: extra\nfile: extra\n")})
	add(scenario{name: "imp-k14-imported-document-imports", desc: "a document of an imported file, for dev, declares an import",
		args: dev,
		work: files("application.properties", app("optional:extra.yml"), "extra.yml", "k: extra\nfile: extra\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:more.yml\n",
			"more.yml", "k: more\nfile: more\n")})
	add(scenario{name: "imp-k15-imported-document-imports-inactive", desc: "the same with profile prod",
		args: []string{"--spring.profiles.active=prod"},
		work: files("application.properties", app("optional:extra.yml"), "extra.yml", "k: extra\nfile: extra\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:more.yml\n",
			"more.yml", "k: more\nfile: more\n")})
	add(scenario{name: "imp-k16-include-and-variants", desc: "spring.profiles.include in the declaring file with variants of the import",
		work: files("application.properties", app("optional:extra.properties", "spring.profiles.include=inc"), "extra.properties", kfile("extra"), "extra-inc.properties", kfile("extra-inc"))})
	add(scenario{name: "imp-k17-declared-in-profile-file-with-variants", desc: "application-dev.properties imports a file that has a dev variant",
		args: dev,
		work: files("application.properties", kfile("base"), "application-dev.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"), "extra-dev.properties", kfile("extra-dev"))})
	add(scenario{name: "imp-k18-profile-from-environment", desc: "SPRING_PROFILES_ACTIVE=dev with an import and its variant",
		environ: []string{"SPRING_PROFILES_ACTIVE=dev"},
		work:    files("application.properties", app("optional:extra.properties"), "extra.properties", kfile("extra"), "extra-dev.properties", kfile("extra-dev"))})
	add(scenario{name: "imp-k19-null-import-then-document", desc: "a null import in one YAML document and an import in the next",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import:\n---\nspring:\n  config:\n    import: optional:a.yml\n", "a.yml", "k: a\nfile: a\n")})
	add(scenario{name: "imp-k20-semicolons", desc: "empty parts and a trailing ; in an import",
		work: files("application.properties", app("optional:a.properties;;optional:b.properties;"), "a.properties", kfile("a"), "b.properties", kfile("b"))})
	add(scenario{name: "imp-k21-resource-prefix-directory", desc: "resource: with a directory",
		work: files("application.properties", app("optional:resource:extras/"), "extras/application.properties", kfile("extras"))})
	add(scenario{name: "imp-k22-directory-imports-file-prefixed-directory", desc: "a directory import's file imports file:./inner/, which is fixed to the working directory",
		work: files("application.properties", app("optional:file:./extras/"), "extras/application.properties", kfile("extras", "spring.config.import=optional:file:./inner/"),
			"extras/inner/application.properties", kfile("extras-inner"), "inner/application.properties", kfile("work-inner"))})
	add(scenario{name: "imp-k23-dotdot-from-wildcard-file", desc: "a file found through ./config/*/ imports ../shared.properties",
		work: files("config/a/application.properties", app("optional:../shared.properties"), "config/shared.properties", kfile("shared"))})
	add(scenario{name: "imp-k24-three-levels-with-two-profiles", desc: "application imports a, which imports b; profiles x,y; every file has both variants",
		args: []string{"--spring.profiles.active=x,y"},
		work: files("application.properties", app("optional:a.properties"), "application-x.properties", kfile("app-x"), "application-y.properties", kfile("app-y"),
			"a.properties", kfile("a", "spring.config.import=optional:b.properties"), "a-x.properties", kfile("a-x"), "a-y.properties", kfile("a-y"),
			"b.properties", kfile("b"), "b-x.properties", kfile("b-x"), "b-y.properties", kfile("b-y"))})
	add(scenario{name: "imp-k25-classpath-profile-file-imports", desc: "a class path config/application-dev.properties imports extra.properties",
		args: dev,
		cp:   files("application.properties", kfile("cp-base"), "config/application-dev.properties", app("optional:extra.properties"), "config/extra.properties", kfile("cp-config-extra"), "extra.properties", kfile("cp-extra"))})
	add(scenario{name: "imp-k26-mandatory-missing-in-imported", desc: "an imported file imports a mandatory file that is missing",
		work: files("application.properties", app("optional:a.properties"), "a.properties", kfile("a", "spring.config.import=missing.properties"))})
	add(scenario{name: "imp-k27-two-yaml-docs-each-with-variants", desc: "two documents import files that both have dev variants",
		args: dev,
		work: files("application.yml", "spring:\n  config:\n    import: optional:a.yml\n---\nspring:\n  config:\n    import: optional:b.yml\n",
			"a.yml", "k: a\nfile: a\n", "a-dev.yml", "k: a-dev\nfile: a-dev\n", "b.yml", "k: b\nfile: b\n", "b-dev.yml", "k: b-dev\nfile: b-dev\n")})
	add(scenario{name: "imp-k29-unicode-name-from-yaml", desc: "a file name with a non-ASCII letter, declared in a YAML file (a properties file is read as ISO-8859-1, so imp-k04 does not name the file it means to)",
		work: files("application.yml", "k: base\nspring:\n  config:\n    import: optional:caf\u00e9.yml\n", "caf\u00e9.yml", "k: unicode\nfile: unicode\n")})
	add(scenario{name: "imp-k28-variant-of-argument-import", desc: "an argument import has dev variants",
		args: []string{"--spring.config.import=optional:extra.properties", "--spring.profiles.active=dev"},
		work: files("extra.properties", kfile("extra"), "extra-dev.properties", kfile("extra-dev"))})
}
