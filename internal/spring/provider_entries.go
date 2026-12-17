// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"bytes"
	"io"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/appjar"
)

// entryProperty names the first packaged configuration key that
// registers an entry point of the family by name (catalog
// entry_properties), as "key (in file)", or "". Such an entry runs
// application code no annotation announces, so no operation accounts
// for it. Only the application's own application*/bootstrap* files are
// read; values set by the environment, arguments or files outside the
// archive are not visible here and stay the configuration-dependent
// unknowns the operations already carry.
func (c *registrationChannels) entryProperty(family string) string {
	prefixes := c.cat.EntryProperties[family]
	if len(prefixes) == 0 {
		return ""
	}
	names := make([]string, 0, len(c.ix.App.Resources))
	for name := range c.ix.App.Resources {
		if appjar.IsBootConfiguration(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		for _, key := range configKeys(name, c.ix.App.Resources[name]) {
			for _, prefix := range prefixes {
				if keyBelow(key, prefix) {
					return key + " (in " + name + ")"
				}
			}
		}
	}
	return ""
}

// keyBelow reports whether key is prefix or lies under it as Spring
// binds it: a dotted child or an indexed element, never a sibling that
// merely shares leading letters (workers-auto-discovery).
func keyBelow(key, prefix string) bool {
	if !strings.HasPrefix(key, prefix) {
		return false
	}
	rest := key[len(prefix):]
	return rest == "" || rest[0] == '.' || rest[0] == '['
}

// configKeys lists every property key a .properties or YAML file sets,
// in Spring's flattened form: a.b, a.b[0].c.
func configKeys(name string, data []byte) []string {
	if strings.HasSuffix(name, ".properties") {
		var keys []string
		for _, line := range strings.Split(strings.NewReplacer("\\\r\n", "", "\\\n", "").Replace(string(data)), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line[0] == '#' || line[0] == '!' {
				continue
			}
			if i := strings.IndexAny(line, "=: \t"); i >= 0 {
				line = line[:i]
			}
			keys = append(keys, strings.TrimSpace(line))
		}
		return keys
	}
	var keys []string
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc any
		if err := decoder.Decode(&doc); err != nil {
			if err != io.EOF {
				// A file that does not parse cannot be shown free of the
				// key: report the raw text's keys as best it can.
				keys = append(keys, looseYAMLKeys(data)...)
			}
			return keys
		}
		flattenYAML("", doc, &keys)
	}
}

func flattenYAML(prefix string, v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			*out = append(*out, key)
			flattenYAML(key, child, out)
		}
	case []any:
		for i, child := range x {
			key := prefix + "[" + strconv.Itoa(i) + "]"
			*out = append(*out, key)
			flattenYAML(key, child, out)
		}
	}
}

// looseYAMLKeys reads "key:" lines by indentation when the document
// does not parse, so a broken file still cannot hide a worker list.
func looseYAMLKeys(data []byte) []string {
	var keys, stack []string
	var indents []int
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimLeft(line, " \t-")
		if trimmed == "" || trimmed[0] == '#' {
			continue
		}
		key, _, found := strings.Cut(trimmed, ":")
		if !found {
			continue
		}
		indent := len(line) - len(trimmed)
		for len(indents) > 0 && indents[len(indents)-1] >= indent {
			indents, stack = indents[:len(indents)-1], stack[:len(stack)-1]
		}
		indents, stack = append(indents, indent), append(stack, strings.TrimSpace(key))
		keys = append(keys, strings.Join(stack, "."))
	}
	return keys
}
