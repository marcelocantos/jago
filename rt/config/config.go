// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package config reproduces Spring Boot's externalised configuration:
// the property sources Boot builds (command line, SPRING_APPLICATION_JSON,
// the operating system environment, config files, default properties),
// their precedence, profiles, placeholders, and the two ways Boot reads
// a name: Environment.getProperty and the binder.
//
// What Boot supports and this package does not (spring.config.import,
// ${random.*}, config trees, cloud-platform activation, XML properties)
// is an error that names the feature. See README.md.
package config

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"unicode/utf16"
)

// Args are the inputs of Load.
type Args struct {
	Dir       string            // working directory: ./application.* and ./config/ are read here ("" means ".")
	Classpath fs.FS             // the application's packaged resources
	Environ   []string          // KEY=VALUE, as os.Environ returns
	Args      []string          // command-line arguments
	Defaults  map[string]string // SpringApplication default properties (lowest precedence)
}

// UnsupportedError reports a Boot feature this package does not implement.
type UnsupportedError struct {
	Feature string // the feature, as Boot names it
	Detail  string
}

func (e *UnsupportedError) Error() string {
	if e.Detail == "" {
		return "config: unsupported Spring Boot feature: " + e.Feature
	}
	return "config: unsupported Spring Boot feature: " + e.Feature + ": " + e.Detail
}

func unsupported(feature, detail string) error {
	return &UnsupportedError{Feature: feature, Detail: detail}
}

type sourceKind int

const (
	kindConfigProperties sourceKind = iota // Boot's "configurationProperties" view; holds no properties
	kindMap                                // command line, JSON, config file documents, defaults, applicationInfo
	kindEnv                                // systemEnvironment
	kindOpaque                             // systemProperties, random: no properties here
)

// source is one property source.
type source struct {
	name   string
	kind   sourceKind
	hidden bool // not listed by Keys, as the witness leaves out systemEnvironment

	doc   *document   // kindMap
	names []*propName // kindMap: the adapted name of each key in doc.keys

	env      map[string]string // kindEnv
	envKeys  []string          // kindEnv, sorted
	envNames []*propName       // kindEnv: adapted names, nil where not mappable
}

func newMapSource(name string, d *document) *source {
	s := &source{name: name, kind: kindMap, doc: d}
	for _, k := range d.keys {
		s.names = append(s.names, adaptName(k))
	}
	return s
}

func newEnvSource(env map[string]string) *source {
	s := &source{name: "systemEnvironment", kind: kindEnv, hidden: true, env: env}
	for k := range env {
		s.envKeys = append(s.envKeys, k)
	}
	sort.Strings(s.envKeys)
	for _, k := range s.envKeys {
		s.envNames = append(s.envNames, adaptEnvName(k))
	}
	return s
}

// exact is PropertySource.getProperty(name): the name as given, except
// that the environment source also tries its own spellings.
func (s *source) exact(name string) (string, bool) {
	switch s.kind {
	case kindMap:
		v, ok := s.doc.values[name]
		return v, ok
	case kindEnv:
		if v, ok := s.env[resolveEnvName(s.env, name)]; ok {
			return v, true
		}
	}
	return "", false
}

// resolveEnvName is SystemEnvironmentPropertySource.resolvePropertyName.
func resolveEnvName(env map[string]string, name string) string {
	if r, ok := checkEnvName(env, name); ok {
		return r
	}
	if up := strings.ToUpper(name); up != name {
		if r, ok := checkEnvName(env, up); ok {
			return r
		}
	}
	return name
}

func checkEnvName(env map[string]string, name string) (string, bool) {
	has := func(k string) bool { _, ok := env[k]; return ok }
	if has(name) {
		return name, true
	}
	noDot := strings.ReplaceAll(name, ".", "_")
	if noDot != name && has(noDot) {
		return noDot, true
	}
	noHyphen := strings.ReplaceAll(name, "-", "_")
	if noHyphen != name && has(noHyphen) {
		return noHyphen, true
	}
	both := strings.ReplaceAll(noDot, "-", "_")
	if both != noDot && has(both) {
		return both, true
	}
	return "", false
}

// exactOf is the value stored under a key of a map source.
func (s *source) exactOf(key string) (string, bool) { return s.exact(key) }

// relaxed is the ConfigurationPropertySource lookup behind the
// configurationProperties source: the value whose name equals n under
// Boot's relaxed comparison.
func (s *source) relaxed(n *propName) (string, bool) {
	switch s.kind {
	case kindMap:
		if v, ok := s.doc.values[n.canonical()]; ok {
			return v, true
		}
		var matches []string
		for i, k := range s.doc.keys {
			if s.names[i] != nil && s.names[i].equals(n) {
				matches = append(matches, k)
			}
		}
		if len(matches) > 0 {
			return s.doc.values[firstInHashOrder(matches)], true
		}
	case kindEnv:
		for _, c := range n.envCandidates() {
			if v, ok := s.env[c]; ok {
				return v, true
			}
		}
		var matches []string
		for i, k := range s.envKeys {
			if s.envNames[i] != nil && s.envNames[i].equals(n) {
				matches = append(matches, k)
			}
		}
		if len(matches) > 0 {
			return s.env[firstInHashOrder(matches)], true
		}
	}
	return "", false
}

// firstInHashOrder picks the spelling Boot finds first when several
// property names of one source mean the same name: it keeps them in a
// java.util.HashSet<String> and takes the first it iterates, which is the one
// in the lowest bucket (insertion order within a bucket).
func firstInHashOrder(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	capacity := 16
	for len(names) > capacity*3/4 {
		capacity *= 2
	}
	best, bestBucket := names[0], javaBucket(names[0], capacity)
	for _, n := range names[1:] {
		if b := javaBucket(n, capacity); b < bestBucket {
			best, bestBucket = n, b
		}
	}
	return best
}

func javaBucket(s string, capacity int) int {
	var h uint32
	for _, u := range utf16.Encode([]rune(s)) {
		h = 31*h + uint32(u)
	}
	h ^= h >> 16
	return int(h & uint32(capacity-1))
}

// canonical is the name's toString: elements joined by dots, indexes in brackets.
func (n *propName) canonical() string {
	var b strings.Builder
	for i, e := range n.elems {
		switch {
		case e.typ.indexed():
			b.WriteString("[" + e.text + "]")
		case i > 0:
			b.WriteString("." + e.text)
		default:
			b.WriteString(e.text)
		}
	}
	return b.String()
}

// Environment is a loaded configuration.
type Environment struct {
	sources         []*source // highest precedence first
	active          []string
	defaultProfiles []string
}

// raw is PropertySourcesPropertyResolver.getProperty without placeholder
// resolution: canonical names are matched relaxed against every source
// first, then every source is asked for the name as given.
func (e *Environment) raw(key string) (string, bool, error) {
	return rawIn(e.sources, key)
}

// rawIn is raw over any list of sources, highest precedence first.
func rawIn(sources []*source, key string) (string, bool, error) {
	if key == "" {
		return "", false, nil // Boot never finds the empty name, even as a key
	}
	if strings.HasPrefix(key, "random.") {
		return "", false, unsupported("${random.*}", "the property "+key)
	}
	if n, ok := strictName(key); ok {
		if v, ok := relaxedIn(sources, n); ok {
			return v, true, nil
		}
	}
	for _, s := range sources {
		if v, ok := s.exact(key); ok {
			return v, true, nil
		}
	}
	return "", false, nil
}

func relaxedIn(sources []*source, n *propName) (string, bool) {
	for _, s := range sources {
		if v, ok := s.relaxed(n); ok {
			return v, true
		}
	}
	return "", false
}

func (e *Environment) relaxedLookup(n *propName) (string, bool) { return relaxedIn(e.sources, n) }

// Lookup is Environment.getProperty: the value of key with its
// placeholders resolved. A placeholder with no value and no default is
// a *PlaceholderError, as Boot throws it on the read.
func (e *Environment) Lookup(key string) (string, bool, error) {
	v, ok, err := e.raw(key)
	if err != nil || !ok {
		return "", false, err
	}
	r := &placeholderResolver{lookup: e.raw}
	out, err := r.resolve(v, []string{key})
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

// Get is Environment.getProperty. It panics with a *PlaceholderError when a
// placeholder cannot be resolved, as Boot throws on that read; use Lookup to
// receive the error instead.
func (e *Environment) Get(key string) (string, bool) {
	v, ok, err := e.Lookup(key)
	if err != nil {
		panic(err)
	}
	return v, ok
}

// ActiveProfiles returns the active profiles in activation order.
func (e *Environment) ActiveProfiles() []string {
	return append([]string(nil), e.active...)
}

// DefaultProfiles returns the profiles that count as active while none is.
func (e *Environment) DefaultProfiles() []string {
	return append([]string(nil), e.defaultProfiles...)
}

func (e *Environment) isProfileActive(p string) bool {
	list := e.active
	if len(list) == 0 {
		list = e.defaultProfiles
	}
	for _, a := range list {
		if a == p {
			return true
		}
	}
	return false
}

// Accepts is Environment.acceptsProfiles(Profiles.of(expr)): whether the
// active profiles (the default ones when none is active) satisfy a
// @Profile expression. The error is a malformed expression.
func (e *Environment) Accepts(expr string) (bool, error) {
	p, err := parseProfileExpr(expr)
	if err != nil {
		return false, err
	}
	return p.matches(e.isProfileActive), nil
}

// AcceptsProfiles is Accepts for a valid expression; it panics on a
// malformed one, as Boot throws.
func (e *Environment) AcceptsProfiles(expr string) bool {
	ok, err := e.Accepts(expr)
	if err != nil {
		panic(err)
	}
	return ok
}

// Sources returns the property source names, highest precedence first.
func (e *Environment) Sources() []string {
	names := make([]string, len(e.sources))
	for i, s := range e.sources {
		names[i] = s.name
	}
	return names
}

// SourceKeys returns the sorted property names of one enumerable source,
// or nil when there is no such source or it cannot be enumerated.
func (e *Environment) SourceKeys(name string) []string {
	for _, s := range e.sources {
		if s.name == name && s.kind == kindMap {
			keys := append([]string(nil), s.doc.keys...)
			sort.Strings(keys)
			return keys
		}
	}
	return nil
}

// Keys returns every property name in the enumerable sources, sorted.
// The operating system environment is left out: its names are not
// property names.
func (e *Environment) Keys() []string {
	seen := map[string]bool{}
	for _, s := range e.sources {
		if s.kind != kindMap || s.hidden {
			continue
		}
		for _, k := range s.doc.keys {
			seen[k] = true
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Bind is binder-style relaxed binding of one prefix to a map of
// strings: every name under the prefix in any source, spelled as its
// own source spells it (environment names in lower case with dots), with
// the value of highest precedence and its placeholders resolved. An
// empty map means nothing is bound; an error means the prefix itself has a
// value but nothing below it, or is not a valid name.
func (e *Environment) Bind(prefix string) (map[string]string, error) {
	root := &propName{} // the empty prefix binds everything
	if prefix != "" {
		var ok bool
		if root, ok = strictName(prefix); !ok {
			return nil, fmt.Errorf("config: Configuration property name '%s' is not valid", prefix)
		}
	}
	out := map[string]string{}
	r := &placeholderResolver{lookup: e.raw, lenient: true}
	for _, s := range e.sources {
		var names []*propName
		switch s.kind {
		case kindMap:
			names = s.names
		case kindEnv:
			names = s.envNames
		}
		for _, n := range names {
			if n == nil || !n.hasPrefix(root) {
				continue
			}
			key := n.keyAfter(len(root.elems))
			if _, done := out[key]; done {
				continue
			}
			v, _ := e.relaxedLookup(n)
			resolved, err := r.resolve(v, nil)
			if err != nil {
				return nil, err
			}
			out[key] = resolved
		}
	}
	if len(out) == 0 && prefix != "" {
		if _, ok := e.relaxedLookup(root); ok {
			return nil, fmt.Errorf("config: Failed to bind properties under '%s' to java.util.Map<java.lang.String, java.lang.String>", prefix)
		}
	}
	return out, nil
}

// Sub is Bind for a prefix that can be bound; it panics when Bind fails,
// as Boot throws a BindException.
func (e *Environment) Sub(prefix string) map[string]string {
	m, err := e.Bind(prefix)
	if err != nil {
		panic(err)
	}
	return m
}
