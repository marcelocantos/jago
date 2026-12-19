// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/appjar/appjartest"
)

// Every test that builds loads the application's archive again, and
// parsing the Spring jars inside it was about two fifths of this
// package's CPU. A test binary parses each archive once, keyed by its
// contents (a rebuilt jar can have the same size and mtime), and
// hands each build its own clone: the build adopts modules into what it
// loads, and a clone shares only what nothing changes after loading.
func init() { loadApp = cachedLoad }

var loaded = struct {
	mu sync.Mutex
	m  map[[sha256.Size]byte]*loadEntry
}{m: map[[sha256.Size]byte]*loadEntry{}}

type loadEntry struct {
	once sync.Once
	app  *appjar.App
	err  error
}

func cachedLoad(path string, extra []string) (*appjar.App, error) {
	if len(extra) != 0 {
		return appjar.Load(path, extra)
	}
	data, err := os.ReadFile(path)
	if err != nil { // Directories and path errors go through the real loader.
		return appjar.Load(path, extra)
	}
	key := sha256.Sum256(data)
	loaded.mu.Lock()
	e := loaded.m[key]
	if e == nil {
		e = &loadEntry{}
		loaded.m[key] = e
	}
	loaded.mu.Unlock()
	e.once.Do(func() { e.app, e.err = appjar.LoadArchive(data) })
	if e.err != nil {
		return nil, fmt.Errorf("%s: %w", path, e.err)
	}
	return e.app.Clone(), nil
}

func TestReloadReplacedArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.jar")
	const key = "application.properties"
	write := func(value string) os.FileInfo {
		data := appjartest.ZipBytes(t, map[string][]byte{key: []byte(value)}, []string{key})
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	check := func(want string) {
		app, err := loadApp(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(app.Resources[key]); got != want {
			t.Fatalf("read %q, want %q", got, want)
		}
	}
	first := write("one")
	check("one")
	if write("two").Size() != first.Size() {
		t.Fatal("replacement changed archive size")
	}
	if err := os.Chtimes(path, first.ModTime(), first.ModTime()); err != nil {
		t.Fatal(err)
	}
	check("two")
}
