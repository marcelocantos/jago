// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/appjar/appjartest"
)

// Whether spring.factories' EnableAutoConfiguration key registers
// anything is read from the packaged Boot's own selector: Boot 2.7 asks
// SpringFactoriesLoader for it, Boot 4 does not. With no selector the
// answer is the cautious one. The selectors are the published Spring Boot
// class files (Maven Central; Boot 4 is the one PetClinic packages).
func TestFactoriesAutoConfigurationIsReadOnlyByABootThatAsksForIt(t *testing.T) {
	const selector = "org/springframework/boot/autoconfigure/AutoConfigurationImportSelector.class"
	home, _ := os.UserHomeDir()
	boot27 := filepath.Join(home, ".m2/repository/org/springframework/boot/spring-boot-autoconfigure/2.7.18/spring-boot-autoconfigure-2.7.18.jar")
	boot4 := os.Getenv("JAGO_PETCLINIC_JAR")
	if boot4 == "" {
		boot4 = "/Volumes/Storage/worktrees/jago-census/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
	}
	for _, tc := range []struct {
		name  string
		class func(t *testing.T) []byte // nil: no selector packaged
		read  bool
	}{
		{"Boot 2.7.18", func(t *testing.T) []byte { return jarEntry(t, boot27, "", selector) }, true},
		{"Boot 4", func(t *testing.T) []byte {
			return jarEntry(t, boot4, "BOOT-INF/lib/spring-boot-autoconfigure-", selector)
		}, false},
		{"no selector", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := map[string][]byte{"com/acme/Prov.class": appjartest.ClassBytes("com/acme/Prov", "a")}
			if tc.class != nil {
				lib[selector] = tc.class(t)
			}
			app, err := appjar.LoadArchive(appjartest.BootArchive(t, true, lib))
			if err != nil {
				t.Fatal(err)
			}
			c := &registrationChannels{ix: &Index{App: app}}
			if got := c.factoriesAutoConfigurationRead(); got != tc.read {
				t.Fatalf("factoriesAutoConfigurationRead = %v, want %v", got, tc.read)
			}
		})
	}
}

// jarEntry reads entry from the jar at path. With nested set, the entry is
// read from the first jar inside path whose name starts with nested.
func jarEntry(t *testing.T, path, nested, entry string) []byte {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Skip(err)
	}
	defer r.Close()
	read := func(f *zip.File) []byte {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, f := range r.File {
		switch {
		case nested == "" && f.Name == entry:
			return read(f)
		case nested != "" && len(f.Name) > len(nested) && f.Name[:len(nested)] == nested:
			data := read(f)
			inner, err := zip.NewReader(bytesReaderAt(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			for _, g := range inner.File {
				if g.Name == entry {
					return read(g)
				}
			}
		}
	}
	t.Fatalf("%s has no %s%s", path, nested, entry)
	return nil
}

type bytesReaderAt []byte

func (b bytesReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(b)) {
		return 0, io.EOF
	}
	n := copy(p, b[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
