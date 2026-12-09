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

func parsePlaceholders(value string, inPlaceholder bool) []placeholderPart {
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
				parts = append(parts, newNestedPart(value[start:end+len(phSuffix)], parsePlaceholders(inner, true)))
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
	lenient bool
}

// resolve replaces every placeholder in value. chain holds the keys
// being resolved, to detect a placeholder that refers to itself.
func (r *placeholderResolver) resolve(value string, chain []string) (string, error) {
	if !strings.Contains(value, phPrefix) && !strings.Contains(value, phEscape) {
		return value, nil
	}
	return r.resolveParts(parsePlaceholders(value, false), chain, value)
}

func (r *placeholderResolver) resolveParts(parts []placeholderPart, chain []string, whole string) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		s, err := r.resolvePart(p, chain, whole)
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

func (r *placeholderResolver) resolvePart(p placeholderPart, chain []string, whole string) (string, error) {
	switch p := p.(type) {
	case textPart:
		return p.text, nil
	case simplePart:
		if v, ok, err := r.value(p.text, chain, whole); err != nil || ok {
			return v, err
		}
		if p.fallback != nil {
			if v, ok, err := r.value(p.key, chain, whole); err != nil || ok {
				return v, err
			}
			return *p.fallback, nil
		}
		return r.unresolvable(p.key, p.text, chain)
	case nestedPart:
		name, err := r.resolveParts(p.keyParts, chain, whole)
		if err != nil {
			return "", err
		}
		if v, ok, err := r.value(name, chain, whole); err != nil || ok {
			return v, err
		}
		if p.defaultParts != nil {
			return r.resolveParts(p.defaultParts, chain, whole)
		}
		return r.unresolvable(name, p.text, chain)
	}
	return "", fmt.Errorf("config: unknown placeholder part %T", p)
}

// value resolves key to its raw value and then the placeholders in that
// value; ok is false when there is no such property.
func (r *placeholderResolver) value(key string, chain []string, whole string) (string, bool, error) {
	for _, k := range chain {
		if k == key {
			return "", false, &PlaceholderError{Message: fmt.Sprintf("Circular placeholder reference '%s' in value \"%s\"", key, whole)}
		}
	}
	raw, ok, err := r.lookup(key)
	if err != nil || !ok {
		return "", false, err
	}
	out, err := r.resolveParts(parsePlaceholders(raw, false), append(chain[:len(chain):len(chain)], key), raw)
	return out, err == nil, err
}

func (r *placeholderResolver) unresolvable(key, text string, chain []string) (string, error) {
	if r.lenient {
		return phPrefix + text + phSuffix, nil
	}
	return "", &PlaceholderError{Message: fmt.Sprintf("Could not resolve placeholder '%s'", key)}
}
