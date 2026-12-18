// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const configTreePrefix = "configtree:"

// ConfigTreePropertySource uses Files.find with this maximum depth.
const configTreeMaxDepth = 100

func (l *loader) resolveTree(loc cdLocation) ([]*cdResource, error) {
	name := strings.TrimPrefix(loc.value, configTreePrefix)
	if !strings.HasSuffix(name, "/") {
		return nil, errorf("Config tree location '%s' must end with '/'", name)
	}
	dir, err := filepath.Abs(l.dir)
	if err != nil {
		return nil, errorf("config tree working directory: %w", err)
	}
	absolute := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return dir + "/" + p
	}
	if strings.Contains(name, "*") {
		if name == "*/" {
			name = "./" + name
		}
		dirs, err := l.patternResources(name, true)
		if err != nil {
			return nil, err
		}
		for _, dir := range dirs {
			dir.path = absolute(dir.path)
			dir.tree, dir.optional = true, loc.optional
		}
		return dirs, nil
	}
	return []*cdResource{{path: absolute(javaFilePath(name)), tree: true, optional: loc.optional}}, nil
}

func (l *loader) loadTree(r *cdResource) ([]*source, error) {
	info, err := os.Stat(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &notFoundError{"Config data resource '" + r.String() + "' cannot be found"}
	}
	if err != nil {
		return nil, errorf("reading %s: %w", r, err)
	}
	if !info.IsDir() {
		return nil, errorf("'sourceDirectory' [%s] must be a directory", r.path)
	}
	vals := map[string]pval{}
	if err := readConfigTree(r.path, "", []fs.FileInfo{info}, vals, l.readFile); err != nil {
		return nil, errorf("reading %s: %w", r, err)
	}
	s := newMapSource("Config tree '"+r.path+"'", sortedKeys(vals), vals, true)
	s.mapper = l.mapper
	return []*source{s}, nil
}

func readConfigTree(dir, prefix string, parents []fs.FileInfo, vals map[string]pval, read func(string)) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		// Kubernetes mounts its public keys as symlinks to files in ..data.
		// Exclude the internal paths and follow the public keys.
		if strings.HasPrefix(entry.Name(), "..") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		key := prefix + entry.Name()
		if info.IsDir() && len(parents) < configTreeMaxDepth {
			for _, parent := range parents {
				if os.SameFile(info, parent) {
					return errorf("config tree directory cycle at %s", path)
				}
			}
			if err := readConfigTree(path, key+".", append(parents, info), vals, read); err != nil {
				return err
			}
		}
		if !info.Mode().IsRegular() || !hasText(key) {
			continue
		}
		if _, duplicate := vals[key]; duplicate {
			return unsupported("config tree key collisions", key+" maps to multiple files")
		}
		read(path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		value := strings.ToValidUTF8(string(data), "\uFFFD")
		// Boot trims the terminator of a single line, leaving multiline
		// values and other whitespace intact.
		if strings.Count(value, "\n") == 1 && strings.HasSuffix(value, "\n") {
			value = strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
		}
		vals[key] = pval{s: value, typ: 'T'}
	}
	return nil
}
