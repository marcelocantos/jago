// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"strings"
)

// PlaceholderError is Spring's PlaceholderResolutionException: a
// ${placeholder} that has no value and no default, or that refers to
// itself.
type PlaceholderError struct {
	Message string
}

func (e *PlaceholderError) Error() string { return e.Message }

const (
	phPrefix    = "${"
	phSimple    = "{"
	phSuffix    = "}"
	phSeparator = ":"
	phEscape    = `\`
)

// placeholder syntax is Spring 7's PlaceholderParser with the
// settings of an Environment: "${", "}", ":" and "\" as the escape.
type placeholderPart interface{}

type textPart struct{ text string }

// simplePart is a placeholder with no placeholder inside it: text is
// everything between the braces; key and fallback its split at the
// first unescaped ":".
type simplePart struct {
	text, key string
	fallback  *string
}

// nestedPart is a placeholder that contains placeholders.
type nestedPart struct {
	text         string
	keyParts     []placeholderPart
	defaultParts []placeholderPart // nil when there is no default
}

// maxPlaceholderNesting bounds placeholders written inside placeholders;
// parsing deeper text is quadratic, and Boot's recursive parser runs out
// of stack on it.
const maxPlaceholderNesting = 1000

// errNestedTooDeep reports placeholders nested beyond maxPlaceholderNesting.
var errNestedTooDeep = &PlaceholderError{Message: "placeholders nested too deeply (Boot: java.lang.StackOverflowError)"}

// parsePlaceholders parses value, or reports placeholders nested too deep.
func parsePlaceholders(value string, inPlaceholder bool) ([]placeholderPart, error) {
	depth := 0
	open := 0
	for i := 0; i+1 < len(value); i++ {
		switch {
		case value[i] == '$' && value[i+1] == '{':
			open++
			if open > depth {
				depth = open
			}
			i++
		case value[i] == '}' && open > 0:
			open--
		}
	}
	if depth > maxPlaceholderNesting {
		return nil, errNestedTooDeep
	}
	return parsePlaceholderParts(value, inPlaceholder), nil
}

func parsePlaceholderParts(value string, inPlaceholder bool) []placeholderPart {
	start := strings.Index(value, phPrefix)
	if start == -1 {
		if inPlaceholder {
			return []placeholderPart{newSimplePart(value)}
		}
		return []placeholderPart{textPart{value}}
	}
	var parts []placeholderPart
	addText := func(from, to int) {
		if to > from {
			parts = append(parts, textPart{value[from:to]})
		}
	}
	position := 0
	for start != -1 {
		end := nextValidEnd(value, start)
		switch {
		case end == -1:
			addText(position, start+len(phPrefix))
			position = start + len(phPrefix)
		case isEscaped(value, start):
			addText(position, start-len(phEscape))
			parts = append(parts, textPart{phPrefix})
			position = start + len(phPrefix)
		default:
			addText(position, start)
			inner := value[start+len(phPrefix) : end]
			if !strings.Contains(inner, phPrefix) {
				// No placeholder inside this one.
				parts = append(parts, newSimplePart(inner))
			} else {
				parts = append(parts, newNestedPart(value[start:end+len(phSuffix)], parsePlaceholderParts(inner, true)))
			}
			position = end + len(phSuffix)
		}
		next := strings.Index(value[position:], phPrefix)
		if next == -1 {
			start = -1
		} else {
			start = position + next
		}
	}
	addText(position, len(value))
	return parts
}

func isEscaped(value string, index int) bool {
	return index > 0 && strings.HasPrefix(value[index-len(phEscape):], phEscape)
}

func nextValidEnd(value string, start int) int {
	i := start + len(phPrefix)
	nested := 0
	for i < len(value) {
		switch {
		case strings.HasPrefix(value[i:], phSuffix):
			if nested > 0 {
				nested--
				i += len(phSuffix)
			} else {
				return i
			}
		case strings.HasPrefix(value[i:], phSimple):
			nested++
			i += len(phSimple)
		default:
			i++
		}
	}
	return -1
}

// splitKeyAndDefault splits at the first ":" that is not escaped; ok is
// false when the text has no ":" at all. The key loses the escapes of
// the colons before the split.
func splitKeyAndDefault(value string) (key string, fallback *string, ok bool) {
	if !strings.Contains(value, phSeparator) {
		return "", nil, false
	}
	var buf strings.Builder
	position := 0
	for {
		idx := strings.Index(value[position:], phSeparator)
		if idx < 0 {
			buf.WriteString(value[position:])
			return buf.String(), nil, true
		}
		idx += position
		if isEscaped(value, idx) {
			buf.WriteString(value[position : idx-len(phEscape)])
			buf.WriteString(phSeparator)
			position = idx + len(phSeparator)
			continue
		}
		buf.WriteString(value[position:idx])
		fb := value[idx+len(phSeparator):]
		return buf.String(), &fb, true
	}
}

func newSimplePart(text string) simplePart {
	if key, fb, ok := splitKeyAndDefault(text); ok {
		return simplePart{text: text, key: key, fallback: fb}
	}
	return simplePart{text: text, key: text}
}

func partText(p placeholderPart) (string, bool) {
	if t, ok := p.(textPart); ok {
		return t.text, true
	}
	return "", false
}

func newNestedPart(text string, parts []placeholderPart) nestedPart {
	var keyParts []placeholderPart
	for i, p := range parts {
		candidate, isText := partText(p)
		if !isText {
			keyParts = append(keyParts, p)
			continue
		}
		key, fb, ok := splitKeyAndDefault(candidate)
		if !ok {
			keyParts = append(keyParts, p)
			continue
		}
		keyParts = append(keyParts, textPart{key})
		if fb != nil {
			defaults := []placeholderPart{textPart{*fb}}
			defaults = append(defaults, parts[i+1:]...)
			return nestedPart{text: text, keyParts: keyParts, defaultParts: defaults}
		}
	}
	return nestedPart{text: text, keyParts: keyParts}
}

// placeholderResolver replaces placeholders in values. lookup returns
// the raw value of a key; lenient leaves unresolvable placeholders in
// place instead of failing (Binder behaviour).
type placeholderResolver struct {
	lookup  func(key string) (string, bool, error)
	cache   *placeholderCache
	lenient bool
	// visited are the placeholders being resolved (PartResolutionContext):
	// meeting one again is a circular reference.
	visited map[string]bool
	depth   int
}

// Long chains often share their tails. Cache individual raw lookups,
// never a resolved subtree. Each read must still do its own depth,
// cycle and fallback checks. Boot remembers the last relaxed spelling,
// so a hit requires the same input mapping and replays the output one.
// Environment serialises access to both the cache and the mapper.
type placeholderCache struct {
	mapper  *lastMapping
	entries map[string]*placeholderRead
}

type placeholderRead struct {
	before, after lastMapping
	raw           string
	found         bool
	parts         []placeholderPart
}

func (r *placeholderResolver) read(key string) (*placeholderRead, error) {
	c := r.cache
	var before lastMapping
	if c != nil {
		before = *c.mapper
		if entry := c.entries[key]; entry != nil && entry.before.sameMapping(before) {
			*c.mapper = entry.after
			return entry, nil
		}
	}
	raw, ok, err := r.lookup(key)
	if err != nil {
		return nil, err
	}
	entry := &placeholderRead{before: before, raw: raw, found: ok}
	// Allow two overlapping paths before clearing. Each level can
	// read both the literal key (with its default) and the split key.
	const maxReads = 2 * 2 * maxPlaceholderDepth
	if c != nil {
		if len(c.entries) >= maxReads {
			clear(c.entries)
		}
		if c.entries == nil {
			c.entries = make(map[string]*placeholderRead)
		}
		entry.after = *c.mapper
		c.entries[key] = entry
	}
	return entry, nil
}

// maxPlaceholderDepth bounds nested resolution. Boot recurses once per
// level and overflows its stack long before this.
const maxPlaceholderDepth = 10000

// resolve replaces every placeholder in value.
func (r *placeholderResolver) resolve(value string, _ []string) (string, error) {
	if !strings.Contains(value, phPrefix) {
		return value, nil
	}
	parts, err := parsePlaceholders(value, false)
	if err != nil {
		return "", err
	}
	return r.resolveParts(parts, value)
}

func (r *placeholderResolver) resolveParts(parts []placeholderPart, whole string) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		s, err := r.resolvePart(p, whole)
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

func (r *placeholderResolver) resolvePart(p placeholderPart, whole string) (string, error) {
	switch p := p.(type) {
	case textPart:
		return p.text, nil
	case simplePart:
		if p.text != p.key {
			if v, ok, err := r.value(p.text); err != nil || ok {
				return v, err
			}
		}
		if v, ok, err := r.value(p.key); err != nil || ok {
			return v, err
		}
		if p.fallback != nil {
			return *p.fallback, nil
		}
		return r.unresolvable(p.key, p.text)
	case nestedPart:
		name, err := r.resolveParts(p.keyParts, whole)
		if err != nil {
			return "", err
		}
		if v, ok, err := r.value(name); err != nil || ok {
			return v, err
		}
		if p.defaultParts != nil {
			return r.resolveParts(p.defaultParts, whole)
		}
		return r.unresolvable(name, p.text)
	}
	return "", fmt.Errorf("config: unknown placeholder part %T", p)
}

// value is resolveRecursively: the key's raw value, and when it holds
// placeholders, those resolved with the key flagged as visited.
func (r *placeholderResolver) value(key string) (string, bool, error) {
	entry, err := r.read(key)
	if err != nil || !entry.found {
		return "", false, err
	}
	raw := entry.raw
	if !strings.Contains(raw, phPrefix) {
		return raw, true, nil
	}
	if r.visited == nil {
		r.visited = map[string]bool{}
	}
	if r.visited[key] {
		return "", false, &PlaceholderError{Message: fmt.Sprintf("Circular placeholder reference '%s'", key)}
	}
	if r.depth >= maxPlaceholderDepth {
		return "", false, &PlaceholderError{Message: "placeholders nested too deeply (Boot: java.lang.StackOverflowError)"}
	}
	r.visited[key] = true
	r.depth++
	if entry.parts == nil {
		entry.parts, err = parsePlaceholders(raw, false)
		if err != nil {
			return "", false, err
		}
	}
	out, err := r.resolveParts(entry.parts, raw)
	r.depth--
	delete(r.visited, key)
	return out, err == nil, err
}

func (r *placeholderResolver) unresolvable(key, text string) (string, error) {
	if r.lenient {
		return phPrefix + text + phSuffix, nil
	}
	return "", &PlaceholderError{Message: fmt.Sprintf("Could not resolve placeholder '%s'", key)}
}
