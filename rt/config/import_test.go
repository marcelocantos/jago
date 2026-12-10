// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// The kinds of spring.config.import location that stay refused: each is
// refused by name, wherever the import is declared. The recorded cases are
// imp-g01 to imp-g29; this test states the contract in one place and does
// not depend on the files on disk.
func TestImportRefusedKindsFailByName(t *testing.T) {
	kinds := []struct {
		location string
		feature  string
	}{
		{"configtree:/run/secrets/", "config trees"},
		{"sm://my-secret", propImport},
		{"vault://secret/app", propImport},
		{"consul:", propImport},
		{"zookeeper:", propImport},
		{"configserver:http://localhost:8888", propImport},
		{"nacos:app.yaml", propImport},
		{"aws-parameterstore:/config/app/", propImport},
		{"aws-secretsmanager:app-secret", propImport},
		{"kubernetes:", propImport},
		{"custom:thing", propImport},
		{"http://localhost/x.properties", "URL config locations"},
		{"https://localhost/x.yml", "URL config locations"},
		{"classpath:/config/*/x.properties", "wildcard class path locations"},
	}
	for _, k := range kinds {
		for _, optional := range []string{"optional:", ""} {
			value := optional + k.location
			declarations := map[string]*Args{
				"application.properties": {Classpath: fstest.MapFS{"application.properties": {Data: []byte("spring.config.import=" + value + "\n")}}, Dir: t.TempDir()},
				"application.yml (list)": {Classpath: fstest.MapFS{"application.yml": {Data: []byte("spring:\n  config:\n    import:\n      - \"" + value + "\"\n")}}, Dir: t.TempDir()},
				"argument":               {Args: []string{"--spring.config.import=" + value}, Dir: t.TempDir()},
				"environment":            {Environ: []string{"SPRING_CONFIG_IMPORT=" + value}, Dir: t.TempDir()},
				"default properties":     {Defaults: map[string]string{"spring.config.import": value}, Dir: t.TempDir()},
			}
			for where, args := range declarations {
				_, err := Load(args)
				var ue *UnsupportedError
				if !errors.As(err, &ue) {
					t.Errorf("%s as %s: want an UnsupportedError, got %v", value, where, err)
					continue
				}
				if !strings.Contains(err.Error(), k.feature) {
					t.Errorf("%s as %s: the refusal names %q, want %q", value, where, ue.Feature, k.feature)
				}
			}
		}
	}
}

// An import that is not made does not refuse: a document that does not
// apply, and an empty value.
func TestImportNotMadeIsNotRefused(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"inactive document": {"application.yml": {Data: []byte("spring:\n  config:\n    activate:\n      on-profile: never\n    import: optional:vault://secret/app\n")}},
		"empty":             {"application.properties": {Data: []byte("spring.config.import=\n")}},
	} {
		if _, err := Load(&Args{Classpath: files, Dir: t.TempDir()}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A relative import in a class path file is relative to that file's
// directory in the class path, not to the working directory (the pilot's
// shape).
func TestImportRelativeToTheDeclaringFile(t *testing.T) {
	cp := fstest.MapFS{
		"application.properties": {Data: []byte("spring.config.import=optional:oidc.properties\n")},
		"oidc.properties":        {Data: []byte("oidc.client-id=classpath\n")},
	}
	dir := t.TempDir()
	env, err := Load(&Args{Classpath: cp, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok, err := env.Lookup("oidc.client-id"); err != nil || !ok || v != "classpath" {
		t.Fatalf("oidc.client-id = %q, %v, %v", v, ok, err)
	}
}
