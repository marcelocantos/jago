// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/internal/appjar"
)

// Every test that builds loads the application's archive again, and
// parsing the Spring jars inside it was about two fifths of this
// package's CPU. A test binary parses each archive once, keyed by its
// path, size and modification time (a rebuilt jar is a new key), and
// hands each build its own clone: the build adopts modules into what it
// loads, and a clone shares only what nothing changes after loading.
func init() { loadApp = cachedLoad }

var loaded = struct {
	mu sync.Mutex
	m  map[string]*loadEntry
}{m: map[string]*loadEntry{}}

type loadEntry struct {
	once sync.Once
	app  *appjar.App
	err  error
}

func cachedLoad(path string, extra []string) (*appjar.App, error) {
	info, err := os.Stat(path)
	if err != nil {
		return appjar.Load(path, extra)
	}
	key := path + "\x00" + info.ModTime().String() + "\x00" + strings.Join(extra, "\x00") + "\x00" + info.Mode().String() + "\x00" + strconv.FormatInt(info.Size(), 10)
	loaded.mu.Lock()
	e := loaded.m[key]
	if e == nil {
		e = &loadEntry{}
		loaded.m[key] = e
	}
	loaded.mu.Unlock()
	e.once.Do(func() { e.app, e.err = appjar.Load(path, extra) })
	if e.err != nil {
		return nil, e.err
	}
	return e.app.Clone(), nil
}
