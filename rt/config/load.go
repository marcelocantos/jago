// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strconv"
	"strings"
	"unicode"
)

// load is the ConfigDataLoader for a resource: StandardConfigDataLoader or
// SystemEnvironmentConfigDataLoader, then the PropertySourceLoader. Each
// document becomes a property source.
func (l *loader) load(r *cdResource) ([]*source, error) {
	if r.tree {
		return l.loadTree(r)
	}
	if r.emptyDir {
		return nil, nil
	}
	var name string
	charset := r.encoding
	if r.env {
		s := r.String()
		name = string(unicode.ToUpper(rune(s[0]))) + s[1:]
		if charset == "" {
			charset = "UTF-8" // the JVM's default charset
		}
	} else {
		if !l.exists(r) {
			return nil, &notFoundError{"Config data resource '" + r.String() + "' cannot be found"}
		}
		name = "Config resource '" + r.String() + "' via location '" + r.ref.loc.String() + "'"
	}
	data, err := l.read(r)
	if err != nil {
		return nil, errorf("IO error on loading %s: %w", r, err)
	}
	var docs []*document
	switch r.loader {
	case "properties":
		if !r.env && strings.HasSuffix(r.path, ".xml") {
			return nil, unsupported("XML properties files", r.String())
		}
		docs, err = parseProperties(data, charset)
	default:
		docs, err = parseYAML(data)
	}
	if err != nil {
		return nil, errorf("%s: %w", r, err)
	}
	out := make([]*source, len(docs))
	for i, d := range docs {
		n := name
		if len(docs) != 1 {
			n += " (document #" + strconv.Itoa(i) + ")"
		}
		out[i] = newMapSource(n, d.keys, d.vals, true)
		out[i].mapper = l.mapper
	}
	return out, nil
}

// PackagedProperty is a raw property in a packaged configuration document.
type PackagedProperty struct {
	Key, Value string
	IsString   bool
}

// PackagedPropertyKeys lists keys across all packaged documents in input order.
func PackagedPropertyKeys(data []byte, yaml bool) ([]string, error) {
	docs, err := PackagedPropertyDocuments(data, yaml)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, doc := range docs {
		for _, property := range doc {
			keys = append(keys, property.Key)
		}
	}
	return keys, nil
}

// PackagedPropertyDocuments keeps document boundaries and literal values.
// It does not resolve activation, placeholders, imports or the environment.
func PackagedPropertyDocuments(data []byte, yaml bool) ([][]PackagedProperty, error) {
	var docs []*document
	var err error
	if yaml {
		docs, err = parseYAML(data)
	} else {
		docs, err = parseProperties(data, "")
	}
	if err != nil {
		return nil, err
	}
	properties := make([][]PackagedProperty, 0, len(docs))
	for _, doc := range docs {
		var entries []PackagedProperty
		for _, key := range doc.keys {
			value := doc.vals[key]
			entries = append(entries, PackagedProperty{Key: key, Value: value.s, IsString: value.typ == 0})
		}
		properties = append(properties, entries)
	}
	return properties, nil
}
