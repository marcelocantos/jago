// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command gen writes the round-2 review fixtures from pre-run.md.
// It transcribes that list. It does not record Spring and it does not
// call config.Load.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root := "docs/reviews/rt-config-import-r2/fixtures"
	if len(os.Args) == 2 {
		root = os.Args[1]
	}
	absWork := map[string]string{}
	for _, s := range scenarios() {
		dir := filepath.Join(root, s.ID)
		if err := os.RemoveAll(dir); err != nil {
			fatal(err)
		}
		for path, body := range s.Files {
			path = strings.TrimPrefix(path, "fixture/")
			full := filepath.Join(dir, path)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
				fatal(err)
			}
		}
		if err := os.MkdirAll(filepath.Join(dir, "work"), 0o755); err != nil {
			fatal(err)
		}
		if s.Abs != "" {
			work, err := filepath.Abs(filepath.Join(dir, "work"))
			if err != nil {
				fatal(err)
			}
			absWork[s.ID] = work
			p := filepath.Join(dir, "work", "application.properties")
			b, err := os.ReadFile(p)
			if err != nil {
				fatal(err)
			}
			if err := os.WriteFile(p, []byte(strings.ReplaceAll(string(b), "__ABS__", work)), 0o644); err != nil {
				fatal(err)
			}
		}
		if s.Symlink {
			if err := os.Symlink("real.properties", filepath.Join(dir, "work", "link.properties")); err != nil {
				fatal(err)
			}
		}
		c := map[string]any{
			"description": s.Desc,
			"queries":     []string{"k", "spring.config.import", "spring.profiles.active"},
		}
		if len(s.Args) > 0 {
			c["args"] = s.Args
		}
		if len(s.Environ) > 0 {
			c["environ"] = s.Environ
		}
		if len(s.Defaults) > 0 {
			c["defaults"] = s.Defaults
		}
		if len(s.Exprs) > 0 {
			c["profile_exprs"] = s.Exprs
		}
		if s.Jar {
			c["classpath_jar"] = true
		}
		out, err := json.MarshalIndent(c, "", " ")
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "case.json"), append(out, '\n'), 0o644); err != nil {
			fatal(err)
		}
		fmt.Println("wrote", s.ID)
	}
	if len(absWork) > 0 {
		b, _ := json.MarshalIndent(absWork, "", " ")
		if err := os.WriteFile(filepath.Join(root, "..", "absolute-paths.json"), append(b, '\n'), 0o644); err != nil {
			fatal(err)
		}
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func p(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

type scenario struct {
	ID, Desc string
	Jar      bool
	Symlink  bool
	Abs      string // "__ABS__" in work/application.properties is replaced
	Args     []string
	Environ  []string
	Exprs    []string
	Defaults map[string]string
	Files    map[string]string
}

func scenarios() []scenario {
	y04 := "yml: 1\n---\nspring:\n  config:\n    activate:\n      on-profile: extra\n    import: optional:sub/b.properties\nk: from-extra-doc\n"
	y05 := "yml: config\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:../outside.properties\nk: from-dev-doc\n"
	y06 := "k: base\nspring:\n  config:\n    import: optional:a.properties\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:b.properties\nk: from-dev-doc\n---\nspring:\n  config:\n    activate:\n      on-profile: extra\n    import: optional:c.properties\nk: from-extra-doc\n"
	y32 := "name: extra\nk: doc0\n---\nspring:\n  config:\n    import: optional:${name}.properties\nk: doc1\n"
	y40 := "k: base\nspring:\n  config:\n    import:\n      - optional:a.properties\n      - null\n      - optional:b.properties\n"
	y44 := "name: more\nk: base\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: optional:${name}.properties\nk: devdoc\n"
	return []scenario{
		{ID: "r2-01-all-sites", Desc: "imports declared in the class path, the working file, the profile file, defaults, JSON, the environment and an argument",
			Args: []string{"--spring.profiles.active=dev", "--spring.config.import=optional:from-arg.properties", "--k=from-arg-key"},
			Environ: []string{
				"SPRING_CONFIG_IMPORT=optional:from-env.properties",
				`SPRING_APPLICATION_JSON={"spring.config.import":"optional:from-json.properties","marker.json":"1"}`,
			},
			Defaults: map[string]string{"spring.config.import": "optional:from-defaults.properties", "marker.defaults": "1"},
			Exprs:    []string{"dev"},
			Files: map[string]string{
				"classpath/application.properties": p("k=cp", "spring.config.import=optional:from-cp.properties", "marker.cp=1"),
				"classpath/from-cp.properties":     p("k=from-cp", "only.cp=1"),
				"work/from-cp.properties":          p("k=from-cp-work", "only.cp-work=1"),
				"work/application.properties":      p("k=work", "spring.config.import=optional:from-work.properties", "marker.work=1"),
				"work/from-work.properties":        p("k=from-work", "only.work=1"),
				"work/application-dev.properties":  p("k=devfile", "spring.config.import=optional:from-dev.properties", "marker.devfile=1"),
				"work/from-dev.properties":         p("k=from-dev", "only.dev=1"),
				"work/from-defaults.properties":    p("k=from-defaults", "only.defaults=1"),
				"work/from-json.properties":        p("k=from-json", "only.json=1"),
				"work/from-env.properties":         p("k=from-env", "only.env=1"),
				"work/from-arg.properties":         p("k=from-arg", "only.arg=1"),
			}},
		{ID: "r2-02-relaxed-env-spellings", Desc: "SPRING_CONFIG_IMPORT, the trailing underscore, the dotted name and the index, together",
			Environ: []string{
				"SPRING_CONFIG_IMPORT=optional:from-plain.properties",
				"SPRING_CONFIG_IMPORT_=optional:from-trail.properties",
				"SPRING.CONFIG.IMPORT=optional:from-dotted.properties",
				"SPRING_CONFIG_IMPORT_0=optional:from-index.properties",
			},
			Files: map[string]string{
				"work/from-plain.properties":  p("k=plain", "only.plain=1"),
				"work/from-trail.properties":  p("k=trail", "only.trail=1"),
				"work/from-dotted.properties": p("k=dotted", "only.dotted=1"),
				"work/from-index.properties":  p("k=index", "only.index=1"),
				"work/application.properties": p("marker.file=1"),
			}},
		{ID: "r2-03-indexed-versus-scalar", Desc: "indexed import in the file, a scalar in the environment, an index in an argument",
			Args:    []string{"--spring.config.import[0]=optional:from-arg0.properties"},
			Environ: []string{"SPRING_CONFIG_IMPORT=optional:from-env.properties"},
			Files: map[string]string{
				"work/application.properties": p("spring.config.import[0]=optional:from-file0.properties", "spring.config.import[1]=optional:from-file1.properties"),
				"work/from-file0.properties":  p("k=file0", "only.file0=1"),
				"work/from-file1.properties":  p("k=file1", "only.file1=1"),
				"work/from-env.properties":    p("k=env", "only.env=1"),
				"work/from-arg0.properties":   p("k=arg0", "only.arg0=1"),
			}},
		{ID: "r2-39-indexed-and-scalar-same-file", Desc: "a comma scalar and indexed keys in the same file",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:from-scalar.properties", "spring.config.import[0]=optional:from-index0.properties", "spring.config.import[1]=optional:from-index1.properties"),
				"work/from-scalar.properties": p("k=scalar", "only.scalar=1"),
				"work/from-index0.properties": p("k=index0", "only.index0=1"),
				"work/from-index1.properties": p("k=index1", "only.index1=1"),
			}},
		{ID: "r2-04-include-activates-later-import", Desc: "an imported file includes a profile whose document then imports",
			Exprs: []string{"extra"},
			Files: map[string]string{
				"work/application.properties":     p("k=base", "spring.config.import=optional:a.properties"),
				"work/a.properties":               p("k=from-a", "spring.profiles.include=extra"),
				"work/application.yml":            y04,
				"work/sub/b.properties":           p("k=from-b", "only.b=1"),
				"work/application-extra.properties": p("k=from-app-extra", "only.app-extra=1"),
			}},
		{ID: "r2-05-subdir-profile-then-dotdot", Desc: "a file under config/ activates dev, and the dev document imports ../outside.properties",
			Exprs: []string{"dev"},
			Files: map[string]string{
				"work/config/application.properties":     p("k=from-config", "spring.config.import=optional:a.properties"),
				"work/config/a.properties":               p("k=from-a", "spring.profiles.active=dev"),
				"work/config/application.yml":            y05,
				"work/outside.properties":                p("k=from-outside", "only.outside=1"),
				"work/config/application-dev.properties": p("k=from-config-dev", "only.config-dev=1"),
			}},
		{ID: "r2-06-import-from-profile-doc-sets-include", Desc: "a file imported from a profile document sets spring.profiles.include",
			Exprs: []string{"dev", "extra"},
			Files: map[string]string{
				"work/application.yml":            y06,
				"work/a.properties":               p("k=from-a", "spring.profiles.active=dev"),
				"work/b.properties":               p("k=from-b", "spring.profiles.include=extra"),
				"work/c.properties":               p("k=from-c", "only.c=1"),
				"work/application-extra.properties": p("k=from-app-extra", "only.app-extra=1"),
				"work/b-extra.properties":         p("k=from-b-extra", "only.b-extra=1"),
			}},
		{ID: "r2-07-group-in-imported", Desc: "spring.profiles.group defined in the imported file",
			Args:  []string{"--spring.profiles.active=prod"},
			Exprs: []string{"prod", "db", "cache"},
			Files: map[string]string{
				"work/application.properties":      p("k=base", "spring.config.import=optional:imp.properties"),
				"work/imp.properties":              p("k=imp", "spring.profiles.group.prod=db,cache"),
				"work/imp-prod.properties":         p("k=imp-prod", "only.imp-prod=1"),
				"work/imp-db.properties":           p("k=imp-db", "only.imp-db=1"),
				"work/imp-cache.properties":        p("k=imp-cache", "only.imp-cache=1"),
				"work/application-prod.properties": p("k=app-prod", "only.app-prod=1"),
				"work/application-db.properties":   p("k=app-db", "only.app-db=1"),
				"work/application-cache.properties": p("k=app-cache", "only.app-cache=1"),
			}},
		{ID: "r2-08-unreadable-mandatory", Desc: "mandatory import of a file with mode 000",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=secret.properties"),
				"work/secret.properties":      p("k=secret"),
			}},
		{ID: "r2-09-unreadable-optional", Desc: "optional import of a file with mode 000",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:secret.properties"),
				"work/secret.properties":      p("k=secret"),
			}},
		{ID: "r2-11-path-is-directory", Desc: "import extra.properties where that path is a directory",
			Files: map[string]string{
				"work/application.properties":   p("k=base", "spring.config.import=extra.properties"),
				"work/extra.properties/inside.txt": "not config\n",
			}},
		{ID: "r2-11b-slash-on-file", Desc: "import extras/ where that path is a file",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:extras/"),
				"work/extras":                 p("k=from-file", "only.file=1"),
			}},
		{ID: "r2-12a-group-second-missing", Desc: "semicolon group whose second file is missing",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=present.properties;missing.properties"),
				"work/present.properties":     p("k=present", "only.present=1"),
			}},
		{ID: "r2-12b-jar-mandatory-missing", Desc: "mandatory relative import inside a jar, file absent",
			Jar: true,
			Files: map[string]string{
				"classpath/application.properties": p("k=base", "spring.config.import=no-such.properties"),
			}},
		{ID: "r2-12c-on-not-found-json", Desc: "spring.config.on-not-found=ignore from SPRING_APPLICATION_JSON",
			Environ: []string{`SPRING_APPLICATION_JSON={"spring.config.on-not-found":"ignore"}`},
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=missing.properties,present.properties"),
				"work/present.properties":     p("k=present", "only.present=1"),
			}},
		{ID: "r2-12d-on-not-found-defaults", Desc: "spring.config.on-not-found=ignore from default properties",
			Defaults: map[string]string{"spring.config.on-not-found": "ignore"},
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=missing.properties,present.properties"),
				"work/present.properties":     p("k=present", "only.present=1"),
			}},
		{ID: "r2-13a-optional-group-first-missing", Desc: "optional: on the first part of a semicolon group whose first file is missing",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:missing.properties;present.properties"),
				"work/present.properties":     p("k=present", "only.present=1"),
			}},
		{ID: "r2-13b-group-mandatory-then-optional-missing", Desc: "semicolon group, mandatory file then optional missing file",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=present.properties;optional:missing.properties"),
				"work/present.properties":     p("k=present", "only.present=1"),
			}},
		{ID: "r2-13c-optional-group-second-missing", Desc: "optional: on the first part only, and the second file is missing",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:present.properties;missing.properties"),
				"work/present.properties":     p("k=present", "only.present=1"),
			}},
		{ID: "r2-14-comments-whitespace", Desc: "import a comments-only properties file, a whitespace YAML file, and a lone #---",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:comments.properties,optional:whitespace.yaml,optional:separator.properties"),
				"work/comments.properties":    "# only a comment\n",
				"work/whitespace.yaml":        "   \n",
				"work/separator.properties":   "#---\n",
			}},
		{ID: "r2-15-file-scheme-not-relative", Desc: "file:../ and file:./../ from config/ are not resolved against the importing file",
			Files: map[string]string{
				"work/config/application.properties": p("spring.config.import=optional:../rel.properties,optional:file:../file-parent.properties,optional:file:./../file-dot.properties"),
				"work/rel.properties":                p("k=rel", "only.rel=1"),
				"work/file-parent.properties":        p("k=from-work", "only.work=1"),
				"work/config/file-parent.properties": p("k=from-config", "only.config=1"),
				"work/file-dot.properties":           p("k=dot-from-work", "only.dot-work=1"),
				"fixture/file-parent.properties":     p("k=from-parent", "only.parent=1"),
				"fixture/file-dot.properties":        p("k=from-parent-dot", "only.parent-dot=1"),
			}},
		{ID: "r2-16-jar-dotdot", Desc: "relative ../ and ../../ and an escape from a file inside a jar",
			Jar: true,
			Files: map[string]string{
				"classpath/application.properties":   p("spring.config.import=optional:classpath:sub/deep/a.properties"),
				"classpath/sub/deep/a.properties":    p("k=from-a", "spring.config.import=optional:../../c.properties,optional:../peer.properties,optional:../../../escaped.properties"),
				"classpath/c.properties":             p("k=from-c", "only.c=1"),
				"classpath/sub/peer.properties":      p("k=from-peer", "only.peer=1"),
			}},
		{ID: "r2-17a-classpath-dot-forms", Desc: "classpath:./, classpath:/./ and classpath:sub/../",
			Files: map[string]string{
				"work/application.properties":  p("spring.config.import=optional:classpath:./extra.properties,optional:classpath:/./extra.properties,optional:classpath:sub/../extra.properties"),
				"classpath/extra.properties":   p("k=cp-extra", "only.cp=1"),
				"classpath/sub/extra.properties": p("k=cp-sub", "only.sub=1"),
				"work/extra.properties":        p("k=work-extra", "only.work=1"),
			}},
		{ID: "r2-17b-classpath-star-slash", Desc: "mandatory classpath*:/ with a slash",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=classpath*:/extra.properties"),
				"classpath/extra.properties":  p("k=cp-extra"),
			}},
		{ID: "r2-18-location-additional-profile", Desc: "spring.config.location, additional-location, relative imports and a profile, together",
			Args:  []string{"--spring.config.location=file:./custom/base.properties", "--spring.config.additional-location=file:./add/", "--spring.profiles.active=dev"},
			Exprs: []string{"dev"},
			Files: map[string]string{
				"work/custom/base.properties":        p("k=base", "spring.config.import=optional:peer.properties,optional:../sibling/other.properties"),
				"work/custom/peer.properties":        p("k=peer", "only.peer=1"),
				"work/sibling/other.properties":      p("k=sibling", "only.sibling=1"),
				"work/custom/base-dev.properties":    p("k=base-dev", "only.base-dev=1"),
				"work/add/application.properties":    p("k=add", "spring.config.import=optional:local.properties"),
				"work/add/local.properties":          p("k=local", "only.local=1"),
				"work/add/application-dev.properties": p("k=add-dev", "only.add-dev=1"),
				"work/application.properties":        p("k=from-root", "only.root=1"),
			}},
		{ID: "r2-27-dir-classpath-dedup", Desc: "directory class path: classpath:/a.properties and file:../classpath/a.properties are the same file",
			Files: map[string]string{
				"classpath/application.properties": p("k=from-app", "spring.config.import=optional:classpath:/a.properties,optional:classpath:/b.properties"),
				"classpath/a.properties":           p("k=from-a", "only.a=1"),
				"classpath/b.properties":           p("k=from-b", "spring.config.import=optional:file:../classpath/a.properties"),
				"work/marker.properties":           p("marker.work=1"),
			}},
		{ID: "r2-19-wildcard-order", Desc: "directory wildcard with conflicting keys, a dot-directory and a plain file",
			Files: map[string]string{
				"work/application.properties":              p("spring.config.import=optional:file:./mods/*/"),
				"work/mods/a/application.properties":       p("shared=a", "k=a"),
				"work/mods/b/application.properties":       p("shared=b", "k=b"),
				"work/mods/c/application.properties":       p("shared=c", "k=c"),
				"work/mods/.hidden/application.properties": p("shared=hidden", "k=hidden"),
				"work/mods/not-a-dir.properties":           p("shared=file", "k=file"),
			}},
		{ID: "r2-20-wildcard-nested-profile", Desc: "wildcard of nested directories with profile variants",
			Args:  []string{"--spring.profiles.active=dev"},
			Exprs: []string{"dev"},
			Files: map[string]string{
				"work/application.properties":                 p("spring.config.import=optional:file:./mods/*/cfg/"),
				"work/mods/a/cfg/application.properties":       p("shared=a", "k=a"),
				"work/mods/a/cfg/application-dev.properties":   p("shared=a-dev", "k=a-dev"),
				"work/mods/b/cfg/application.properties":       p("shared=b", "k=b"),
				"work/mods/b/cfg/application-dev.properties":   p("shared=b-dev", "k=b-dev"),
			}},
		{ID: "r2-21-hint-misleading-profile", Desc: "a [.yaml] hint on a .properties name, with profile-variant candidates",
			Args: []string{"--spring.profiles.active=dev"},
			Files: map[string]string{
				"work/application.properties":   p("spring.config.import=optional:fake.properties[.yaml],optional:raw[.yaml]"),
				"work/fake.properties":          "k=from-fake.properties\n",
				"work/fake.properties.yaml":     "k=from-fake.properties.yaml\n",
				"work/fake.yaml":                "k=from-fake.yaml\n",
				"work/fake-dev.properties":      "k=from-fake-dev.properties\n",
				"work/fake-dev.yaml":            "k=from-fake-dev.yaml\n",
				"work/fake.properties-dev":      "k=from-fake.properties-dev\n",
				"work/fake.properties-dev.yaml": "k=from-fake.properties-dev.yaml\n",
				"work/raw":                      "k=from-raw\n",
				"work/raw.yaml":                 "k=from-raw.yaml\n",
				"work/raw-dev.yaml":             "k=from-raw-dev.yaml\n",
				"work/raw-dev":                  "k=from-raw-dev\n",
			}},
		{ID: "r2-22-hint-utf16", Desc: "an import with [encoding=UTF-16]",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:extra.properties[encoding=UTF-16]"),
				"work/extra.properties":       p("k=extra"),
			}},
		{ID: "r2-41-backslash", Desc: "an import path containing a backslash, with both the slash path and the literal name present",
			Files: map[string]string{
				"work/application.properties":     "spring.config.import=optional:sub\\\\extra.properties\nk=base\n",
				"work/sub/extra.properties":       p("k=slash", "only.slash=1"),
				"work/sub\\extra.properties":      p("k=backslash", "only.backslash=1"),
			}},
		{ID: "r2-42-bom", Desc: "imported properties and YAML files that start with a UTF-8 BOM",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:bom.properties,optional:bom.yaml"),
				"work/bom.properties":         "\uFEFFk=bom-props\n",
				"work/bom.yaml":               "\uFEFFk: bom-yaml\n",
			}},
		{ID: "r2-23-properties-doc-placeholder", Desc: "a #--- document imports using a key from the earlier document",
			Files: map[string]string{
				"work/application.properties": "name=extra\nk=doc0\n#---\nspring.config.import=optional:${name}.properties\nk=doc1\n",
				"work/extra.properties":       p("k=from-extra", "only.extra=1"),
			}},
		{ID: "r2-24-imported-properties-doc-imports", Desc: "an imported properties file's dev document imports, using a placeholder from its first document",
			Args: []string{"--spring.profiles.active=dev"},
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:extra.properties"),
				"work/extra.properties":       "k=base\nname=more\n#---\nspring.config.activate.on-profile=dev\nspring.config.import=optional:${name}.properties\n",
				"work/more.properties":        p("k=from-more", "only.more=1"),
			}},
		{ID: "r2-24b-imported-properties-doc-inactive", Desc: "the same imported properties file with the dev document inactive",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:extra.properties"),
				"work/extra.properties":       "k=base\nname=more\n#---\nspring.config.activate.on-profile=dev\nspring.config.import=optional:${name}.properties\n",
				"work/more.properties":        p("k=from-more", "only.more=1"),
			}},
		{ID: "r2-32-placeholder-earlier-yaml-doc", Desc: "a later YAML document imports using a key from the earlier document",
			Files: map[string]string{
				"work/application.yml":  y32,
				"work/extra.properties": p("k=from-extra", "only.extra=1"),
			}},
		{ID: "r2-44-imported-yaml-doc-placeholder", Desc: "an imported YAML file's dev document imports using a key from its first document",
			Args: []string{"--spring.profiles.active=dev"},
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:extra.yml"),
				"work/extra.yml":              y44,
				"work/more.properties":        p("k=from-more", "only.more=1"),
			}},
		{ID: "r2-40a-only-commas", Desc: "spring.config.import set to only commas",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=,,,"),
			}},
		{ID: "r2-40b-yaml-null-item", Desc: "a YAML import list with a null item between two locations",
			Files: map[string]string{
				"work/application.yml": y40,
				"work/a.properties":    p("k=a", "only.a=1"),
				"work/b.properties":    p("k=b", "only.b=1"),
			}},
		{ID: "r2-25-cycle-three", Desc: "a three-file import cycle",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:a.properties"),
				"work/a.properties":           p("k=a", "spring.config.import=optional:b.properties"),
				"work/b.properties":           p("k=b", "spring.config.import=optional:c.properties"),
				"work/c.properties":           p("k=c", "spring.config.import=optional:a.properties"),
			}},
		{ID: "r2-26-four-spellings", Desc: "one file imported as four spellings, including file: and sub/../",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:extra.properties,optional:./extra.properties,optional:file:./extra.properties,optional:sub/../extra.properties"),
				"work/extra.properties":       p("k=extra", "only.extra=1"),
			}},
		{ID: "r2-28-symlink", Desc: "the same file imported through its name and through a symlink",
			Symlink: true,
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:real.properties,optional:link.properties"),
				"work/real.properties":        p("k=real", "only.real=1"),
			}},
		{ID: "r2-29-absolute-existing", Desc: "file: and bare imports of an absolute path that exists",
			Abs: "work",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:file:__ABS__/abs-extra.properties,optional:__ABS__/abs-bare.properties"),
				"work/abs-extra.properties":   p("k=abs-extra", "only.abs-extra=1"),
				"work/abs-bare.properties":    p("k=abs-bare", "only.abs-bare=1"),
			}},
		{ID: "r2-30-placeholder-default-scheme", Desc: "placeholder defaults that contain a colon and a scheme",
			Files: map[string]string{
				"work/application.properties":    p("spring.config.import=optional:${missing.file:file:./extra.properties},optional:${missing.cp:classpath:/cp-extra.properties},optional:${missing.short:sub/dir}/a.properties"),
				"work/extra.properties":          p("k=from-file-default", "only.file=1"),
				"classpath/cp-extra.properties":  p("k=from-cp-default", "only.cp=1"),
				"work/sub/dir/a.properties":      p("k=from-short", "only.short=1"),
			}},
		{ID: "r2-31a-placeholder-comma-list", Desc: "a placeholder that resolves to a comma-separated list",
			Files: map[string]string{
				"work/application.properties":      p("where=a.properties,b.properties", "spring.config.import=optional:${where}"),
				"work/a.properties":                p("k=a", "only.a=1"),
				"work/b.properties":                p("k=b", "only.b=1"),
				"work/a.properties,b.properties":   p("k=literal-comma", "only.literal=1"),
			}},
		{ID: "r2-31b-placeholder-to-vault", Desc: "a placeholder that resolves to optional:vault://secret/app",
			Files: map[string]string{
				"work/application.properties": p("k=base", "where=optional:vault://secret/app", "spring.config.import=${where}"),
			}},
		{ID: "r2-33a-placeholder-nested-env", Desc: "a nested placeholder whose leaf comes from the environment",
			Environ: []string{"LEAF=nested"},
			Files: map[string]string{
				"work/application.properties": p("prefix=sub", "outer=${prefix}/${leaf}.properties", "spring.config.import=optional:${outer}"),
				"work/sub/nested.properties":  p("k=nested", "only.nested=1"),
			}},
		{ID: "r2-33b-placeholder-from-json", Desc: "the import is in the file and the placeholder's value is only in JSON",
			Environ: []string{`SPRING_APPLICATION_JSON={"target.file":"from-json.properties"}`},
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:${target.file}"),
				"work/from-json.properties":   p("k=from-json", "only.json=1"),
			}},
		{ID: "r2-33c-import-in-json-placeholder-from-file", Desc: "the import is in JSON and its placeholder is defined in the file",
			Environ: []string{`SPRING_APPLICATION_JSON={"spring.config.import":"optional:${target.file}"}`},
			Files: map[string]string{
				"work/application.properties": p("target.file=from-file.properties", "k=base"),
				"work/from-file.properties":   p("k=from-file", "only.file=1"),
			}},
		{ID: "r2-34-placeholder-circular", Desc: "a circular placeholder in an import",
			Files: map[string]string{
				"work/application.properties": p("k=base", "imp=${imp}", "spring.config.import=optional:${imp}"),
			}},
		{ID: "r2-37-env-content-imports", Desc: "an env: value that itself contains spring.config.import",
			Environ: []string{"EXTRA_PROPS=k=from-env\nspring.config.import=optional:more.properties"},
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:env:EXTRA_PROPS"),
				"work/more.properties":        p("k=from-more", "only.more=1"),
			}},
		{ID: "r2-35a-uppercase-file", Desc: "FILE: in upper case",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:FILE:./a.properties"),
				"work/a.properties":           p("k=from-a"),
			}},
		{ID: "r2-35b-uppercase-classpath", Desc: "CLASSPATH: in upper case",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:CLASSPATH:/a.properties"),
				"classpath/a.properties":      p("k=from-cp"),
				"work/a.properties":           p("k=from-work"),
			}},
		{ID: "r2-35c-uppercase-configtree", Desc: "CONFIGTREE: in upper case",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:CONFIGTREE:/run/secrets/"),
			}},
		{ID: "r2-35d-uppercase-http", Desc: "HTTP: in upper case",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:HTTP://127.0.0.1/x.properties"),
			}},
		{ID: "r2-35e-uppercase-optional", Desc: "OPTIONAL:vault:// with no lowercase optional: prefix",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=OPTIONAL:vault://secret/app"),
			}},
		{ID: "r2-35f-uppercase-env", Desc: "ENV: in upper case",
			Environ: []string{"MY_CFG=k=from-env"},
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:ENV:MY_CFG"),
			}},
		{ID: "r2-35g-semicolon-configtree", Desc: "configtree: as the second part of a semicolon group in an import",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:a.properties;configtree:/run/secrets/"),
				"work/a.properties":           p("k=a"),
			}},
		{ID: "r2-35h-aws-parameterstore", Desc: "optional:aws-parameterstore:my-param",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:aws-parameterstore:my-param"),
			}},
		{ID: "r2-36a-file-percent", Desc: "file: location with a percent escape, and both the decoded and the literal names present",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:file:./a%20b.properties"),
				"work/a b.properties":         p("k=space"),
				"work/a%20b.properties":       p("k=literal"),
			}},
		{ID: "r2-36b-file-fragment", Desc: "file: location with a fragment",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:file:./a.properties#frag"),
				"work/a.properties":           p("k=a"),
			}},
		{ID: "r2-36c-file-host", Desc: "file: location that names a host",
			Files: map[string]string{
				"work/application.properties": p("k=base", "spring.config.import=optional:file://localhost/tmp/jago-no-such"),
			}},
		{ID: "r2-36d-file-triple-slash", Desc: "file:// plus an absolute path of a file that exists",
			Abs: "work",
			Files: map[string]string{
				"work/application.properties": p("spring.config.import=optional:file://__ABS__/triple.properties"),
				"work/triple.properties":      p("k=triple"),
			}},
	}
}
