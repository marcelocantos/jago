// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Walk is the one traversal of an input tree: the build identity hashes
// what it visits and javac compiles what it visits. It follows symbolic
// links, the root included, as javac does, and fails on a link to a
// directory above itself and on anything it cannot read. visit sees
// every directory (the root first, rel "") before what is in it, and
// every other entry, in name order; rel is slash-separated. A directory
// visit answers with fs.SkipDir is not entered.
func Walk(root string, visit func(path, rel string, info fs.FileInfo) error) error {
	// seen holds the directories on the way down, to stop a link cycle.
	var seen []os.FileInfo
	var walk func(path, rel string) error
	walk = func(path, rel string) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if rel == "" && !info.IsDir() {
			return fmt.Errorf("%s is not a directory", path)
		}
		if info.IsDir() {
			for _, up := range seen {
				if os.SameFile(up, info) {
					return fmt.Errorf("%s is a symbolic link to a directory above it", path)
				}
			}
		}
		if err := visit(path, rel, info); err != nil {
			if info.IsDir() && errors.Is(err, fs.SkipDir) {
				return nil
			}
			return err
		}
		if !info.IsDir() {
			return nil
		}
		seen = append(seen, info)
		defer func() { seen = seen[:len(seen)-1] }()
		entries, err := os.ReadDir(path) // sorted by name
		if err != nil {
			return err
		}
		for _, e := range entries {
			r := e.Name()
			if rel != "" {
				r = rel + "/" + r
			}
			if err := walk(filepath.Join(path, e.Name()), r); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, "")
}

// IsSource reports whether a file in a source root is one javac is
// given.
func IsSource(name string) bool {
	return strings.HasSuffix(name, ".java") && name != "module-info.java"
}
