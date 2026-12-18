// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// classpath reads the compile class path: the one reading of the
// manifest's classpath_file, for the build identity and for javac, so
// the two cannot see different files.
//
// Every entry is an absolute path to a jar or a class directory that is
// there. A relative entry is refused: javac would resolve it against the
// directory jago happens to run in. A missing one is refused: javac
// passes over it in silence.
func (m *Manifest) classpath() ([]string, error) {
	if m.ClasspathFile == "" {
		return nil, nil
	}
	file := m.Path(m.ClasspathFile)
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("compile class path: %w", err)
	}
	var out []string
	for _, e := range strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == os.PathListSeparator }) {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		if !filepath.IsAbs(e) {
			return nil, fmt.Errorf("compile class path %s: entry %q is not an absolute path", file, e)
		}
		if _, err := os.Stat(e); err != nil {
			return nil, fmt.Errorf("compile class path %s: %w", file, err)
		}
		out = append(out, e)
	}
	return out, nil
}

// entrySum identifies a class-path entry: a jar by its bytes, a class
// directory by its files.
func entrySum(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return treeSum(path)
	}
	return fileSum(path)
}

// fileSum is the SHA-256 of a regular file.
func fileSum(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// treeSum identifies a tree: every file's path and content. It follows
// symbolic links, as javac does, and fails on anything it cannot read.
func treeSum(root string) (string, error) {
	h := sha256.New()
	// seen holds the directories on the way down, to stop a link cycle.
	var seen []os.FileInfo
	var walk func(dir, rel string) error
	walk = func(dir, rel string) error {
		st, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
		for _, up := range seen {
			if os.SameFile(up, st) {
				return fmt.Errorf("%s is a symbolic link to a directory above it", dir)
			}
		}
		seen = append(seen, st)
		defer func() { seen = seen[:len(seen)-1] }()
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			p, r := filepath.Join(dir, e.Name()), rel+e.Name()
			info, err := os.Stat(p)
			if err != nil {
				return err
			}
			if info.IsDir() {
				if err := walk(p, r+"/"); err != nil {
					return err
				}
				continue
			}
			sum, err := fileSum(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%q %s\n", r, sum)
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
