// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestConfigTree(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tree", "service"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"service.token": "  value with whitespace  \n",
		"service/url":   "https://example.test\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "tree", name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name, location string
		url, token     string
		missing        bool
	}{
		{"optional missing", "optional:configtree:./absent/", "fallback", "", false},
		{"required missing", "configtree:./absent/", "", "", true},
		{"optional present", "optional:configtree:./tree/", "https://example.test", "  value with whitespace  ", false},
		{"required present", "configtree:./tree/", "https://example.test", "  value with whitespace  ", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := fstest.MapFS{"application.properties": {Data: []byte("service.url=fallback\nspring.config.import=" + tt.location + "\n")}}
			env, err := Load(&Args{Dir: dir, Classpath: files})
			if tt.missing {
				var unsupported *UnsupportedError
				if err == nil || errors.As(err, &unsupported) || !strings.Contains(err.Error(), "cannot be found") {
					t.Fatalf("missing tree: got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{"service.url": tt.url, "service.token": tt.token} {
				if got, found, err := env.Lookup(key); err != nil || got != want || found != (want != "") {
					t.Errorf("Lookup(%q) = %q, %v, %v; want %q", key, got, found, err, want)
				}
			}
		})
	}
}
