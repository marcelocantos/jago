//go:build jagoreview

// Command gen generates the reviewer's static spring.config.import fixture
// input directories under docs/reviews/rt-config-import/fixtures/.
// It never writes expected*.json; only the real Spring Boot recorder does.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type caseSpec struct {
	name         string
	description  string
	args         []string
	environ      []string
	defaults     map[string]string
	queries      []string
	subs         []string
	profileExprs []string
	classpathJar bool
	work         map[string]string
	classpath    map[string]string
	besideJar    map[string]string
}

type caseJSON struct {
	Description  string            `json:"description"`
	Args         []string          `json:"args,omitempty"`
	Environ      []string          `json:"environ,omitempty"`
	Defaults     map[string]string `json:"defaults,omitempty"`
	Queries      []string          `json:"queries,omitempty"`
	Subs         []string          `json:"subs,omitempty"`
	ProfileExprs []string          `json:"profile_exprs,omitempty"`
	ClasspathJar bool              `json:"classpath_jar,omitempty"`
}

func main() {
	outDir := "docs/reviews/rt-config-import/fixtures"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	specs := allSpecs()
	for _, s := range specs {
		dir := filepath.Join(outDir, s.name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		cj := caseJSON{
			Description:  s.description,
			Args:         s.args,
			Environ:      s.environ,
			Defaults:     s.defaults,
			Queries:      s.queries,
			Subs:         s.subs,
			ProfileExprs: s.profileExprs,
			ClasspathJar: s.classpathJar,
		}
		data, err := json.MarshalIndent(cj, "", " ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(dir, "case.json"), append(data, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeTree(filepath.Join(dir, "work"), s.work)
		writeTree(filepath.Join(dir, "classpath"), s.classpath)
		writeTree(filepath.Join(dir, "beside-jar"), s.besideJar)
	}
	fmt.Printf("generated %d static fixture directories in %s\n", len(specs), outDir)
}

func writeTree(root string, files map[string]string) {
	if len(files) == 0 {
		return
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func allSpecs() []caseSpec {
	return []caseSpec{
		// --- 1. Precedence ---
		{
			name:        "ri-01-prec-matrix-all-layers",
			description: "Full precedence matrix across packaged, external doc1/doc2, profile file, imported file, imported profile variant, env, and CLI arg",
			args:        []string{"--spring.profiles.active=dev", "--k.all=cli"},
			environ:     []string{"K_ALL=env", "K_NOARG=env"},
			queries:     []string{"k.all", "k.noarg", "k.noenv", "k.imp-vs-prof", "k.imp-vs-doc2", "k.doc2-vs-prof", "k.impprof-vs-appprof", "k.only-cp"},
			subs:        []string{"k"},
			classpath: map[string]string{
				"application.properties": "k.all=cp-base\nk.noarg=cp-base\nk.noenv=cp-base\nk.imp-vs-prof=cp-base\nk.imp-vs-doc2=cp-base\nk.doc2-vs-prof=cp-base\nk.impprof-vs-appprof=cp-base\nk.only-cp=cp-base\n",
			},
			work: map[string]string{
				"application.yml":     "spring:\n  config:\n    import: imp.yaml\nk:\n  all: ext-doc1\n  noarg: ext-doc1\n  noenv: ext-doc1\n  imp-vs-prof: ext-doc1\n  imp-vs-doc2: ext-doc1\n  doc2-vs-prof: ext-doc1\n  impprof-vs-appprof: ext-doc1\n---\nk:\n  all: ext-doc2\n  noarg: ext-doc2\n  noenv: ext-doc2\n  imp-vs-doc2: ext-doc2\n  doc2-vs-prof: ext-doc2\n",
				"application-dev.yml": "k:\n  all: app-dev\n  noarg: app-dev\n  noenv: app-dev\n  imp-vs-prof: app-dev\n  doc2-vs-prof: app-dev\n  impprof-vs-appprof: app-dev\n",
				"imp.yaml":            "k:\n  all: imp\n  noarg: imp\n  noenv: imp\n  imp-vs-prof: imp\n  imp-vs-doc2: imp\n",
				"imp-dev.yaml":        "k:\n  all: imp-dev\n  noarg: imp-dev\n  noenv: imp-dev\n  impprof-vs-appprof: imp-dev\n",
			},
		},
		{
			name:        "ri-02-prec-two-imports-order-ab",
			description: "Two imports a then b setting the same key",
			queries:     []string{"shared", "only.a", "only.b"},
			work: map[string]string{
				"application.properties": "spring.config.import=a.properties,b.properties\nshared=base\n",
				"a.properties":           "shared=a\nonly.a=1\n",
				"b.properties":           "shared=b\nonly.b=2\n",
			},
		},
		{
			name:        "ri-03-prec-two-imports-order-ba",
			description: "Two imports b then a setting the same key",
			queries:     []string{"shared", "only.a", "only.b"},
			work: map[string]string{
				"application.properties": "spring.config.import=b.properties,a.properties\nshared=base\n",
				"a.properties":           "shared=a\nonly.a=1\n",
				"b.properties":           "shared=b\nonly.b=2\n",
			},
		},
		{
			name:        "ri-04-prec-nested-import-vs-first-later-keys",
			description: "Nested import declared in doc1 vs later doc2 keys of the first file",
			queries:     []string{"k1", "k2", "k3"},
			work: map[string]string{
				"application.yml": "spring:\n  config:\n    import: a.yml\nk1: doc1\n---\nk1: doc2\nk2: doc2\n",
				"a.yml":           "spring:\n  config:\n    import: b.yml\nk1: a\nk2: a\nk3: a\n",
				"b.yml":           "k1: b\nk2: b\nk3: b\n",
			},
		},
		{
			name:        "ri-05-prec-profile-file-import-vs-base",
			description: "Import declared in application-dev.properties vs application.properties",
			args:        []string{"--spring.profiles.active=dev"},
			queries:     []string{"k", "base.only", "dev.only", "extra.only"},
			work: map[string]string{
				"application.properties":     "k=base\nbase.only=1\n",
				"application-dev.properties": "spring.config.import=dev-extra.properties\nk=dev\ndev.only=1\n",
				"dev-extra.properties":       "k=dev-extra\nextra.only=1\n",
			},
		},
		{
			name:        "ri-06-prec-multi-level-decl-all-four",
			description: "Imports declared at arg, env, external file, and packaged file simultaneously",
			args:        []string{"--spring.config.import=arg-imp.properties"},
			environ:     []string{"SPRING_CONFIG_IMPORT=env-imp.properties"},
			queries:     []string{"shared", "from.arg", "from.env", "from.ext", "from.cp"},
			classpath: map[string]string{
				"application.properties": "spring.config.import=cp-imp.properties\nshared=cp\n",
				"cp-imp.properties":      "shared=cp-imp\nfrom.cp=1\n",
			},
			work: map[string]string{
				"application.properties": "spring.config.import=ext-imp.properties\nshared=ext\n",
				"ext-imp.properties":     "shared=ext-imp\nfrom.ext=1\n",
				"env-imp.properties":     "shared=env-imp\nfrom.env=1\n",
				"arg-imp.properties":     "shared=arg-imp\nfrom.arg=1\n",
			},
		},
		{
			name:        "ri-07-prec-semicolon-group-order",
			description: "Precedence between two existing files in a semicolon group",
			queries:     []string{"shared", "only.a", "only.b"},
			work: map[string]string{
				"application.properties": "spring.config.import=a.properties;b.properties\nshared=base\n",
				"a.properties":           "shared=a\nonly.a=1\n",
				"b.properties":           "shared=b\nonly.b=2\n",
			},
		},
		{
			name:        "ri-08-prec-env-import-vs-file-import",
			description: "Precedence of file import, env: import, and OS environment variable",
			environ:     []string{"EXTRA_CFG=shared=env-import\nk.env=env-import\n", "K_ENV=os-env"},
			queries:     []string{"shared", "k.env"},
			work: map[string]string{
				"application.properties": "spring.config.import=file:./a.properties,env:EXTRA_CFG\nshared=base\n",
				"a.properties":           "shared=file\nk.env=file\n",
			},
		},
		{
			name:        "ri-09-prec-imported-later-doc-vs-nested-import",
			description: "Imported multi-doc YAML where doc1 imports b.yml and doc2 overrides k",
			queries:     []string{"k", "only.a1", "only.a2", "only.b"},
			work: map[string]string{
				"application.properties": "spring.config.import=a.yml\nk=root\n",
				"a.yml":                  "spring:\n  config:\n    import: b.yml\nk: a1\nonly.a1: 1\n---\nk: a2\nonly.a2: 2\n",
				"b.yml":                  "k: b\nonly.b: 3\n",
			},
		},
		{
			name:        "ri-10-prec-defaults-import-vs-packaged",
			description: "Import declared in defaultProperties vs packaged application.properties",
			defaults:    map[string]string{"spring.config.import": "from-def.properties", "shared": "def"},
			queries:     []string{"shared", "only.cp", "only.def"},
			classpath: map[string]string{
				"application.properties": "shared=cp\nonly.cp=1\n",
			},
			work: map[string]string{
				"from-def.properties": "shared=def-imp\nonly.def=1\n",
			},
		},

		// --- 2. Location Resolution ---
		{
			name:         "ri-11-loc-rel-packaged-jar",
			description:  "Relative import inside a jar from spring.config.location=classpath:/sub/app.properties",
			classpathJar: true,
			args:         []string{"--spring.config.location=classpath:/sub/app.properties"},
			queries:      []string{"k", "peer"},
			classpath: map[string]string{
				"sub/app.properties":  "spring.config.import=peer.properties\nk=app\n",
				"sub/peer.properties": "k=peer\npeer=1\n",
			},
		},
		{
			name:        "ri-12-loc-rel-external-config",
			description: "Relative imports from external ./config/application.properties including subdir and ..",
			queries:     []string{"k", "sub", "root"},
			work: map[string]string{
				"config/application.properties": "spring.config.import=sub/extra.properties,../root-extra.properties\nk=cfg\n",
				"config/sub/extra.properties":   "k=sub\nsub=1\n",
				"root-extra.properties":         "k=root\nroot=1\n",
			},
		},
		{
			name:        "ri-13-loc-rel-spring-config-location",
			description: "Relative imports from a file reached via spring.config.location",
			args:        []string{"--spring.config.location=file:./custom/base.properties"},
			queries:     []string{"k", "peer", "other"},
			work: map[string]string{
				"custom/base.properties":   "spring.config.import=peer.properties,../sibling/other.properties\nk=base\n",
				"custom/peer.properties":   "peer=1\nk=peer\n",
				"sibling/other.properties": "other=1\nk=other\n",
			},
		},
		{
			name:        "ri-14-loc-rel-additional-location",
			description: "Relative and classpath imports from a file reached via spring.config.additional-location",
			args:        []string{"--spring.config.additional-location=file:./add/"},
			queries:     []string{"k", "local", "cp"},
			classpath: map[string]string{
				"cp-only.properties": "cp=1\nk=cp\n",
			},
			work: map[string]string{
				"add/application.properties": "spring.config.import=local.properties,classpath:cp-only.properties\nk=add\n",
				"add/local.properties":       "local=1\nk=local\n",
			},
		},
		{
			name:         "ri-15-loc-rel-classpath-dir",
			description:  "Relative classpath directory import inside a jar chaining to inner relative file",
			classpathJar: true,
			queries:      []string{"k", "inner"},
			classpath: map[string]string{
				"application.properties":     "spring.config.import=sub/\nk=root\n",
				"sub/application.properties": "spring.config.import=inner.properties\nk=sub\n",
				"sub/inner.properties":       "k=inner\ninner=1\n",
			},
		},
		{
			name:        "ri-16-loc-dotdot-chain-and-trailing-slash",
			description: "Directory import via ../../shared/ from a nested spring.config.location",
			args:        []string{"--spring.config.location=file:./a/b/"},
			queries:     []string{"k", "shared"},
			work: map[string]string{
				"a/b/application.properties":    "spring.config.import=../../shared/\nk=ab\n",
				"shared/application.properties": "k=shared\nshared=1\n",
			},
		},
		{
			name:        "ri-17-loc-spaces-and-nonascii-yaml",
			description: "Import path with spaces and non-ASCII UTF-8 characters declared in YAML",
			queries:     []string{"k", "accent"},
			work: map[string]string{
				"application.yml":                 "spring:\n  config:\n    import: \"dir with space/café résumé.yaml\"\nk: base\n",
				"dir with space/café résumé.yaml": "k: unicode-space\naccent: \"é\"\n",
			},
		},
		{
			name:        "ri-18-loc-windows-backslash",
			description: "Import path using Windows-style backslash separator",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=sub\\\\extra.properties\nk=base\n",
				"sub/extra.properties":   "k=from-slash\n",
			},
		},
		{
			name:        "ri-19-loc-hint-extensionless-and-misleading",
			description: "[.yaml] hint on extensionless file and misleading .properties file with active profile dev",
			args:        []string{"--spring.profiles.active=dev"},
			queries:     []string{"k", "raw.val", "fake.base", "fake.variant"},
			subs:        []string{"raw", "fake"},
			work: map[string]string{
				"application.properties": "spring.config.import=rawcfg[.yaml],fake.properties[.yaml]\nk=base\n",
				"rawcfg":                 "raw:\n  val: extless\n",
				"fake.properties":        "fake:\n  base: yaml-in-props\n",
				"fake.properties-dev":    "fake:\n  variant: props-dash-dev\n",
				"fake-dev.properties":    "fake.variant=dash-dev-dot-props\n",
			},
		},
		{
			name:        "ri-20-loc-dir-with-profile-variants",
			description: "Directory import containing base and two profile-specific files (properties and yml)",
			args:        []string{"--spring.profiles.active=dev,prod"},
			queries:     []string{"k", "only.base", "only.dev", "only.prod"},
			work: map[string]string{
				"application.properties":            "spring.config.import=confdir/\nk=root\n",
				"confdir/application.properties":    "k=dir-base\nonly.base=1\n",
				"confdir/application-dev.properties": "k=dir-dev\nonly.dev=1\n",
				"confdir/application-prod.yml":      "k: dir-prod\nonly:\n  prod: 1\n",
			},
		},
		{
			name:        "ri-21-loc-wildcard-order-and-multi",
			description: "*/ wildcard directory import with multiple subdirs (c, a, b, .hidden) checking sort order and dot-dirs",
			queries:     []string{"k", "only.a", "only.b", "only.c", "only.hidden"},
			work: map[string]string{
				"application.properties":            "spring.config.import=mods/*/\nk=root\n",
				"mods/c/application.properties":     "k=c\nonly.c=1\n",
				"mods/a/application.properties":     "k=a\nonly.a=1\n",
				"mods/b/application.properties":     "k=b\nonly.b=1\n",
				"mods/.hidden/application.properties": "k=hidden\nonly.hidden=1\n",
			},
		},

		// --- 3. Activation & Profiles ---
		{
			name:         "ri-24-act-on-profile-importer-and-imported",
			description:  "on-profile on importing documents and inside imported multi-doc YAML",
			args:         []string{"--spring.profiles.active=dev"},
			queries:      []string{"k.dev", "k.notdev", "k.qa", "k.base"},
			profileExprs: []string{"dev", "!dev", "qa"},
			work: map[string]string{
				"application.yml": "k:\n  base: 1\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: imp.yml\n---\nspring:\n  config:\n    activate:\n      on-profile: prod\n    import: missing-prod.yml\n",
				"imp.yml":         "spring:\n  config:\n    activate:\n      on-profile: dev\nk:\n  dev: yes\n---\nspring:\n  config:\n    activate:\n      on-profile: \"!dev\"\nk:\n  notdev: yes\n---\nspring:\n  config:\n    activate:\n      on-profile: qa\nk:\n  qa: yes\n",
			},
		},
		{
			name:        "ri-25-act-on-cloud-platform-both",
			description: "on-cloud-platform on importing docs and inside imported YAML",
			environ:     []string{"KUBERNETES_SERVICE_HOST=10.0.0.1", "KUBERNETES_SERVICE_PORT=443"},
			queries:     []string{"cloud.k8s", "cloud.cf", "cloud.base"},
			work: map[string]string{
				"application.yml": "cloud:\n  base: 1\n---\nspring:\n  config:\n    activate:\n      on-cloud-platform: kubernetes\n    import: k8s.yml\n---\nspring:\n  config:\n    activate:\n      on-cloud-platform: heroku\n    import: missing-heroku.yml\n",
				"k8s.yml":         "spring:\n  config:\n    activate:\n      on-cloud-platform: kubernetes\ncloud:\n  k8s: yes\n---\nspring:\n  config:\n    activate:\n      on-cloud-platform: cloud_foundry\ncloud:\n  cf: yes\n",
			},
		},
		{
			name:        "ri-26-act-import-sets-profiles-active",
			description: "Non-profile imported file sets spring.profiles.active=dev and activates imp-dev.properties",
			queries:     []string{"k", "from.impdev", "from.appdev"},
			work: map[string]string{
				"application.properties":     "spring.config.import=imp.properties\nk=base\n",
				"imp.properties":             "spring.profiles.active=dev\nk=imp\n",
				"imp-dev.properties":         "k=imp-dev\nfrom.impdev=1\n",
				"application-dev.properties": "k=app-dev\nfrom.appdev=1\n",
			},
		},
		{
			name:        "ri-27-act-import-sets-profiles-include",
			description: "Non-profile imported file sets spring.profiles.include=extra and activates imp-extra.properties",
			queries:     []string{"k", "from.impextra", "from.appextra"},
			work: map[string]string{
				"application.properties":       "spring.config.import=imp.properties\nk=base\n",
				"imp.properties":               "spring.profiles.include=extra\nk=imp\n",
				"imp-extra.properties":         "k=imp-extra\nfrom.impextra=1\n",
				"application-extra.properties": "k=app-extra\nfrom.appextra=1\n",
			},
		},
		{
			name:        "ri-28-act-import-sets-profiles-group",
			description: "Non-profile imported file defines spring.profiles.group.prod=db,cache",
			args:        []string{"--spring.profiles.active=prod"},
			queries:     []string{"k", "from.db", "from.cache"},
			work: map[string]string{
				"application.properties": "spring.config.import=imp.properties\nk=base\n",
				"imp.properties":         "spring.profiles.group.prod=db,cache\nk=imp\n",
				"imp-db.properties":      "k=db\nfrom.db=1\n",
				"imp-cache.properties":   "k=cache\nfrom.cache=1\n",
			},
		},
		{
			name:        "ri-29-act-profile-doc-import-sets-active",
			description: "on-profile document imports file that sets spring.profiles.active (Boot rejects)",
			args:        []string{"--spring.profiles.active=dev"},
			queries:     []string{"k"},
			work: map[string]string{
				"application.yml": "k: base\n---\nspring:\n  config:\n    activate:\n      on-profile: dev\n    import: bad.properties\n",
				"bad.properties":  "spring.profiles.active=other\nk=bad\n",
			},
		},
		{
			name:        "ri-30-act-profile-variant-sets-include",
			description: "Profile-specific variant of imported file sets spring.profiles.include (Boot rejects)",
			args:        []string{"--spring.profiles.active=dev"},
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=imp.properties\nk=base\n",
				"imp.properties":         "k=imp\n",
				"imp-dev.properties":     "spring.profiles.include=extra\nk=imp-dev\n",
			},
		},
		{
			name:        "ri-31-act-variant-via-default-profiles",
			description: "Profile variant of imported file activated via spring.profiles.default=fallback",
			queries:     []string{"k", "from.fb", "from.def"},
			work: map[string]string{
				"application.properties": "spring.profiles.default=fallback\nspring.config.import=imp.properties\nk=base\n",
				"imp.properties":         "k=imp\n",
				"imp-fallback.properties": "k=imp-fallback\nfrom.fb=1\n",
				"imp-default.properties":  "k=imp-default\nfrom.def=1\n",
			},
		},

		// --- 4. Placeholders ---
		{
			name:        "ri-32-ph-later-key-same-file",
			description: "Import placeholder referencing key defined later in the same properties file",
			queries:     []string{"k", "target.file"},
			work: map[string]string{
				"application.properties": "spring.config.import=${target.file}\nk=base\ntarget.file=late.properties\n",
				"late.properties":        "k=late\n",
			},
		},
		{
			name:        "ri-33-ph-later-doc-same-yaml",
			description: "Import placeholder in doc1 referencing key defined in unconditional doc2 of same YAML",
			queries:     []string{"k", "target.file"},
			work: map[string]string{
				"application.yml":     "spring:\n  config:\n    import: ${target.file}\nk: doc1\n---\ntarget.file: from-doc2.properties\n",
				"from-doc2.properties": "k=doc2-imp\n",
			},
		},
		{
			name:        "ri-34-ph-from-profile-file",
			description: "Import placeholder with default where target key is only defined in application-dev.properties",
			args:        []string{"--spring.profiles.active=dev"},
			queries:     []string{"k", "from.prof"},
			work: map[string]string{
				"application.properties":     "spring.config.import=optional:${from.prof:fallback.properties}\nk=base\n",
				"application-dev.properties": "from.prof=dev-target.properties\n",
				"fallback.properties":        "k=fallback\n",
				"dev-target.properties":      "k=dev-target\n",
			},
		},
		{
			name:        "ri-35-ph-from-env-and-nested",
			description: "Nested placeholder in import value combining file key and environment variable",
			environ:     []string{"NAME=nested"},
			queries:     []string{"k", "outer"},
			work: map[string]string{
				"application.properties": "spring.config.import=${outer}\nouter=${prefix}/${name}.properties\nprefix=sub\nk=base\n",
				"sub/nested.properties":  "k=nested-ok\n",
			},
		},
		{
			name:        "ri-36-ph-undefined-mandatory",
			description: "Mandatory import with undefined placeholder without default",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=${missing.no.def}\nk=base\n",
			},
		},
		{
			name:        "ri-37-ph-undefined-optional-and-default",
			description: "Optional import with undefined placeholder (no default) and one with default",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:${undef.one},optional:${undef.two:fallback.properties}\nk=base\n",
				"fallback.properties":    "k=fallback-ok\n",
			},
		},

		// --- 5. Failures & Edge Cases ---
		{
			name:        "ri-38a-missing-in-profile-file",
			description: "Missing mandatory import in application-dev.properties",
			args:        []string{"--spring.profiles.active=dev"},
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties":     "k=base\n",
				"application-dev.properties": "spring.config.import=nope.properties\n",
			},
		},
		{
			name:        "ri-38b-missing-in-imported-file",
			description: "Missing mandatory import inside an imported file",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=a.properties\nk=base\n",
				"a.properties":           "spring.config.import=nope.properties\n",
			},
		},
		{
			name:        "ri-38c-missing-in-arg",
			description: "Missing mandatory import via CLI argument",
			args:        []string{"--spring.config.import=nope.properties"},
			queries:     []string{"k"},
		},
		{
			name:        "ri-38d-missing-in-env",
			description: "Missing mandatory import via SPRING_CONFIG_IMPORT environment variable",
			environ:     []string{"SPRING_CONFIG_IMPORT=nope.properties"},
			queries:     []string{"k"},
		},
		{
			name:        "ri-38e-missing-in-json",
			description: "Missing mandatory import via SPRING_APPLICATION_JSON",
			environ:     []string{`SPRING_APPLICATION_JSON={"spring":{"config":{"import":"nope.properties"}}}`},
			queries:     []string{"k"},
		},
		{
			name:        "ri-38f-missing-in-defaults",
			description: "Missing mandatory import via defaultProperties",
			defaults:    map[string]string{"spring.config.import": "nope.properties"},
			queries:     []string{"k"},
		},
		{
			name:        "ri-39-fail-optional-dir-and-wildcard",
			description: "optional: on missing directory and missing wildcard directory",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:missingdir/,optional:missingwild/*/\nk=base\n",
			},
		},
		{
			name:        "ri-40a-group-optional-first-missing",
			description: "Semicolon group optional:missing.properties;present.properties",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:missing.properties;present.properties\nk=base\n",
				"present.properties":     "k=present\n",
			},
		},
		{
			name:        "ri-40b-group-mandatory-first-optional-second-missing",
			description: "Semicolon group present.properties;optional:missing.properties",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=present.properties;optional:missing.properties\nk=base\n",
				"present.properties":     "k=present\n",
			},
		},
		{
			name:        "ri-40c-group-optional-first-second-missing",
			description: "Semicolon group optional:present.properties;missing.properties (second member missing without own optional:)",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:present.properties;missing.properties\nk=base\n",
				"present.properties":     "k=present\n",
			},
		},
		{
			name:        "ri-41a-on-not-found-json",
			description: "spring.config.on-not-found=ignore set in SPRING_APPLICATION_JSON",
			environ:     []string{`SPRING_APPLICATION_JSON={"spring":{"config":{"on-not-found":"ignore"}}}`},
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=nope.properties\nk=base\n",
			},
		},
		{
			name:        "ri-41b-on-not-found-defaults",
			description: "spring.config.on-not-found=ignore set in defaultProperties",
			defaults:    map[string]string{"spring.config.on-not-found": "ignore"},
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=nope.properties\nk=base\n",
			},
		},
		{
			name:        "ri-41c-on-not-found-imported",
			description: "spring.config.on-not-found=ignore set in an imported file before a missing mandatory import",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=a.properties,nope.properties\nk=base\n",
				"a.properties":           "spring.config.on-not-found=ignore\nk=a\n",
			},
		},
		{
			name:        "ri-42-fail-cycle-three-files",
			description: "Three-file import cycle a -> b -> c -> a",
			queries:     []string{"shared", "only.a", "only.b", "only.c"},
			work: map[string]string{
				"application.properties": "spring.config.import=a.properties\nshared=app\n",
				"a.properties":           "spring.config.import=b.properties\nshared=a\nonly.a=1\n",
				"b.properties":           "spring.config.import=c.properties\nshared=b\nonly.b=1\n",
				"c.properties":           "spring.config.import=a.properties\nshared=c\nonly.c=1\n",
			},
		},
		{
			name:        "ri-43-fail-same-file-diff-spellings",
			description: "Same file imported via 5 different path spellings",
			queries:     []string{"k", "mid"},
			work: map[string]string{
				"application.properties": "spring.config.import=extra.properties,./extra.properties,file:./extra.properties,sub/../extra.properties,sub/mid.properties\nk=base\n",
				"extra.properties":       "k=extra\n",
				"sub/mid.properties":     "spring.config.import=../extra.properties\nmid=1\n",
			},
		},
		{
			name:        "ri-44-fail-malformed-yaml-imported",
			description: "Optional import of a malformed YAML file must fail",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:bad.yaml\nk=base\n",
				"bad.yaml":               "a: [unclosed\n",
			},
		},
		{
			name:        "ri-45-fail-malformed-props-imported",
			description: "Import of a malformed .properties file with invalid unicode escape",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=bad.properties\nk=base\n",
				"bad.properties":         "a=\\uZZZZ\n",
			},
		},
		{
			name:        "ri-46-fail-bom-files",
			description: "Imported .properties and .yaml files starting with UTF-8 BOM",
			queries:     []string{"k", "bom.prop", "after.bom", "bom.yaml"},
			work: map[string]string{
				"application.properties": "spring.config.import=bom.properties,bom.yaml\nk=base\n",
				"bom.properties":         "\xef\xbb\xbfbom.prop=from-prop\nafter.bom=ok\n",
				"bom.yaml":               "\xef\xbb\xbfbom:\n  yaml: from-yaml\n",
			},
		},
		{
			name:        "ri-47a-only-commas",
			description: "spring.config.import containing only commas",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=,,,\nk=base\n",
			},
		},
		{
			name:        "ri-47b-spaces-around-commas",
			description: "spring.config.import with spaces around commas",
			queries:     []string{"k", "a", "b"},
			work: map[string]string{
				"application.properties": "spring.config.import= optional:a.properties , optional:b.properties \nk=base\n",
				"a.properties":           "a=1\nk=a\n",
				"b.properties":           "b=1\nk=b\n",
			},
		},
		{
			name:        "ri-47c-yaml-list-with-null",
			description: "YAML list import containing a null element between two valid imports",
			queries:     []string{"k", "a", "b"},
			work: map[string]string{
				"application.yml": "spring:\n  config:\n    import:\n      - optional:a.properties\n      - null\n      - optional:b.properties\nk: base\n",
				"a.properties":    "a=1\nk=a\n",
				"b.properties":    "b=1\nk=b\n",
			},
		},

		// --- 6. Refusals — Unusual Spellings & Sites ---
		{
			name:        "ri-49-ref-uppercase-vault",
			description: "Uppercase scheme optional:VAULT://secret/app",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:VAULT://secret/app\nk=base\n",
			},
		},
		{
			name:        "ri-50-ref-uppercase-configtree",
			description: "Uppercase scheme optional:CONFIGTREE:/run/secrets/",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:CONFIGTREE:/run/secrets/\nk=base\n",
			},
		},
		{
			name:        "ri-51-ref-uppercase-http",
			description: "Uppercase scheme optional:HTTP://localhost/x.properties",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:HTTP://localhost/x.properties\nk=base\n",
			},
		},
		{
			name:        "ri-52a-ref-uppercase-file",
			description: "Uppercase scheme optional:FILE:./a.properties",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:FILE:./a.properties\nk=base\n",
				"a.properties":           "k=a\n",
			},
		},
		{
			name:        "ri-52b-ref-uppercase-classpath",
			description: "Uppercase scheme optional:CLASSPATH:/a.properties",
			queries:     []string{"k"},
			classpath: map[string]string{
				"a.properties": "k=a\n",
			},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:CLASSPATH:/a.properties\nk=base\n",
			},
		},
		{
			name:        "ri-52c-ref-uppercase-env",
			description: "Uppercase scheme optional:ENV:MY_CFG",
			environ:     []string{"MY_CFG=k=env\n"},
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:ENV:MY_CFG\nk=base\n",
			},
		},
		{
			name:        "ri-52d-ref-uppercase-resource",
			description: "Uppercase prefix optional:RESOURCE:vault://secret/app",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:RESOURCE:vault://secret/app\nk=base\n",
			},
		},
		{
			name:        "ri-52e-ref-uppercase-optional",
			description: "Uppercase OPTIONAL:vault://secret/app",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=OPTIONAL:vault://secret/app\nk=base\n",
			},
		},
		{
			name:        "ri-53-ref-prefix-relative-path",
			description: "Refused prefix followed by a relative path (optional:vault:relative/path)",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:vault:relative/path\nk=base\n",
			},
		},
		{
			name:        "ri-54-ref-double-optional",
			description: "Double optional prefix optional:optional:vault://secret/app",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:optional:vault://secret/app\nk=base\n",
			},
		},
		{
			name:        "ri-55-ref-group-second-configtree",
			description: "configtree: as the second member of a semicolon group",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:a.properties;configtree:/run/secrets/\nk=base\n",
				"a.properties":           "k=a\n",
			},
		},
		{
			name:        "ri-56-ref-group-second-http",
			description: "http:// as the second member of a semicolon group",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:a.properties;http://localhost/x.properties\nk=base\n",
				"a.properties":           "k=a\n",
			},
		},
		{
			name:        "ri-57-ref-group-second-vault",
			description: "vault:// as the second member of a semicolon group",
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:a.properties;vault://secret/app\nk=base\n",
				"a.properties":           "k=a\n",
			},
		},
		{
			name:        "ri-58a-ref-inside-optional-import",
			description: "Refused kind declared inside an imported file that is itself optional",
			queries:     []string{"k", "sub"},
			work: map[string]string{
				"application.properties": "spring.config.import=optional:sub.properties\nk=base\n",
				"sub.properties":         "spring.config.import=optional:aws-secretsmanager:my-secret\nsub=1\n",
			},
		},
		{
			name:        "ri-58b-ref-in-defaults",
			description: "Refused kind optional:sm://my-secret declared in defaultProperties",
			defaults:    map[string]string{"spring.config.import": "optional:sm://my-secret"},
			queries:     []string{"k"},
			work: map[string]string{
				"application.properties": "k=base\n",
			},
		},

		// --- 7. Pilot's Shape — Additional Placements ---
		{
			name:         "ri-59-pilot-config-wildcard-dir",
			description:  "Pilot shape with oidc.properties only under ./config/*/ (./config/oidc/oidc.properties)",
			classpathJar: true,
			queries:      []string{"oidc.client-id", "app"},
			classpath: map[string]string{
				"application.properties": "spring.config.import=optional:oidc.properties\napp=jar\n",
			},
			work: map[string]string{
				"config/oidc/oidc.properties": "oidc.client-id=config-wildcard\n",
			},
		},
		{
			name:         "ri-60-pilot-classpath-config-subdir",
			description:  "Pilot shape with oidc.properties only inside the jar at classpath:/config/oidc.properties",
			classpathJar: true,
			queries:      []string{"oidc.client-id", "app"},
			classpath: map[string]string{
				"application.properties": "spring.config.import=optional:oidc.properties\napp=jar\n",
				"config/oidc.properties": "oidc.client-id=jar-config-subdir\n",
			},
		},
	}
}
