// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strconv"
	"strings"
)

// pval is a property value as a PropertySource returns it.
type pval struct {
	s string
	// typ is the Java type when the value is not a java.lang.String: 'B'
	// Boolean, 'N' a number, 'Y' a byte[] (a YAML !!binary), 'T' a config tree Value. The text is
	// then its toString. Placeholders are resolved only in strings, and
	// only a string is ever empty.
	typ byte
	// random: the value comes from the random property source, which
	// this package does not implement. Using it is an UnsupportedError;
	// reading it without using it (Boot reads every source when it
	// resolves a bootstrap placeholder) is not.
	random string
	// jvm: the value is a JVM system property, which a Go binary does not
	// have. Using it is an UnsupportedError, as for random.
	jvm string
}

func str(s string) pval { return pval{s: s} }

// use is the value's text, or the refusal of a random value.
func (v pval) use() (string, error) {
	if v.random != "" {
		return "", unsupported("${random.*}", "the property "+v.random)
	}
	if v.jvm != "" {
		return "", unsupported("JVM system properties", "the property "+v.jvm+" (a Go binary has no JVM)")
	}
	return v.s, nil
}

func (v pval) isEmptyString() bool { return v.typ == 0 && v.random == "" && v.jvm == "" && v.s == "" }

// refused reports a value that use() refuses.
func (v pval) refused() bool { return v.random != "" || v.jvm != "" }

type sourceKind int

const (
	kindMap      sourceKind = iota // config documents, JSON, default properties, applicationInfo, vcap
	kindCommand                    // commandLineArgs
	kindEnv                        // systemEnvironment
	kindRandom                     // random: not enumerable
	kindAttached                   // configurationProperties
	kindJVM                        // systemProperties: names only; every value refused
)

// source is one PropertySource.
type source struct {
	name string
	kind sourceKind
	// names is getPropertyNames in its order; vals the values.
	names []string
	vals  map[string]pval
	// immutable is PropertySourceInfo.isImmutable (config documents,
	// applicationInfo, the process environment).
	immutable bool
	// nonOptionArgs is the command line's non-option arguments.
	nonOptionArgs []string
	// env is the attached source's environment (kindAttached).
	env *propertySources
	cp  *cps // the ConfigurationPropertySource view, built once
	// mapper is the DefaultPropertyMapper's memory, shared by every source
	// of one Load as Boot's singleton is shared by the JVM.
	mapper *lastMapping
}

// lastMapping is DefaultPropertyMapper's one-entry memory of the last
// ConfigurationPropertyName it mapped: a name that equals it (relaxed)
// is mapped to the remembered spelling, not its own. Boot's answers for a
// name with several spellings in one source depend on it.
type lastMapping struct {
	name *cpName
	text string
}

func (m lastMapping) sameMapping(other lastMapping) bool {
	if m == other {
		return true
	}
	return m.text == other.text && m.name != nil && other.name != nil && m.name.equals(other.name)
}

// mapName is DefaultPropertyMapper.map(ConfigurationPropertyName).
func (m *lastMapping) mapName(n *cpName) string {
	if m == nil {
		return n.String()
	}
	if m.name != nil && m.name.equals(n) {
		return m.text
	}
	m.name, m.text = n, n.String()
	return m.text
}

func newMapSource(name string, names []string, vals map[string]pval, immutable bool) *source {
	return &source{name: name, kind: kindMap, names: names, vals: vals, immutable: immutable}
}

// get is PropertySource.getProperty.
func (s *source) get(name string) (pval, bool) {
	switch s.kind {
	case kindMap, kindJVM:
		v, ok := s.vals[name]
		return v, ok
	case kindCommand:
		if name == "nonOptionArgs" {
			if len(s.nonOptionArgs) == 0 {
				return pval{}, false
			}
			return str(strings.Join(s.nonOptionArgs, ",")), true
		}
		v, ok := s.vals[name]
		return v, ok
	case kindEnv:
		v, ok := s.vals[s.resolveEnvName(name)]
		return v, ok
	case kindRandom:
		if strings.HasPrefix(name, "random.") {
			return pval{random: name}, true
		}
	case kindAttached:
		if n := nameOf(name); n != nil {
			return s.env.findConfigurationProperty(n)
		}
	}
	return pval{}, false
}

// resolveEnvName is SystemEnvironmentPropertySource.resolvePropertyName.
func (s *source) resolveEnvName(name string) string {
	if r, ok := s.checkEnvName(name); ok {
		return r
	}
	if up := strings.ToUpper(name); up != name {
		if r, ok := s.checkEnvName(up); ok {
			return r
		}
	}
	return name
}

func (s *source) checkEnvName(name string) (string, bool) {
	has := func(k string) bool { _, ok := s.vals[k]; return ok }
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

func (s *source) enumerable() bool {
	return s.kind == kindMap || s.kind == kindCommand || s.kind == kindEnv
}

// propertySources is a MutablePropertySources: highest precedence first.
type propertySources struct {
	list                   []*source
	mapper                 *lastMapping
	lookupCache, bindCache *placeholderCache
}

func (p *propertySources) find(name string) int {
	for i, s := range p.list {
		if s.name == name {
			return i
		}
	}
	return -1
}

func (p *propertySources) adopt(s *source) {
	if s.mapper == nil {
		s.mapper = p.mapper
	}
}

func (p *propertySources) addFirst(s *source) {
	p.adopt(s)
	p.list = append([]*source{s}, p.list...)
}

func (p *propertySources) addLast(s *source) {
	p.adopt(s)
	p.list = append(p.list, s)
}

func (p *propertySources) addBefore(name string, s *source) {
	p.adopt(s)
	i := p.find(name)
	p.list = append(p.list[:i], append([]*source{s}, p.list[i:]...)...)
}

func (p *propertySources) addAfter(name string, s *source) {
	p.adopt(s)
	i := p.find(name) + 1
	p.list = append(p.list[:i], append([]*source{s}, p.list[i:]...)...)
}

func (p *propertySources) remove(name string) *source {
	i := p.find(name)
	if i < 0 {
		return nil
	}
	s := p.list[i]
	p.list = append(p.list[:i], p.list[i+1:]...)
	return s
}

func (p *propertySources) moveToEnd(name string) {
	if s := p.remove(name); s != nil {
		p.addLast(s)
	}
}

// configurationPropertySources is SpringConfigurationPropertySources:
// every source but the attached one, as ConfigurationPropertySources.
func (p *propertySources) configurationPropertySources() []*cps {
	var out []*cps
	for _, s := range p.list {
		if s.kind == kindAttached {
			continue
		}
		out = append(out, s.configurationPropertySource())
	}
	return out
}

// findConfigurationProperty is what the attached configurationProperties
// source answers: the first source whose relaxed view has the name.
func (p *propertySources) findConfigurationProperty(n *cpName) (pval, bool) {
	for _, c := range p.configurationPropertySources() {
		if v, ok := c.property(n); ok {
			return v, true
		}
	}
	return pval{}, false
}

// --- ConfigurationPropertySource ---

type cpState int

const (
	stateUnknown cpState = iota
	statePresent
	stateAbsent
)

// cps is SpringConfigurationPropertySource (random) or
// SpringIterableConfigurationPropertySource (every enumerable source).
type cps struct {
	src *source
	env bool
	// mappings is the cache's mappings: each mapped name and the source
	// names that map to it, in the order the HashSet<String> iterates.
	mappings nameSet[[]string]
	// order is the iteration order of the mapped names.
	order []*cpName
	// descendants is every proper ancestor of a mapped name (not for the
	// environment, which answers containsDescendantOf by scanning).
	descendants nameSet[struct{}]
	// filter, when set, is a FilteredConfigurationPropertiesSource.
	filter func(*cpName) bool
}

func (s *source) configurationPropertySource() *cps {
	if s.cp != nil {
		return s.cp
	}
	c := &cps{src: s, env: s.kind == kindEnv}
	if s.enumerable() || s.kind == kindJVM {
		c.buildMappings()
	}
	s.cp = c
	return c
}

// buildMappings is Cache.tryUpdate: every property name mapped by each
// mapper in turn (the environment's own mapper first, then the default
// one for names it could not map).
func (c *cps) buildMappings() {
	type mapper func(string) *cpName
	defaultMapper := func(k string) *cpName {
		n, err := adaptName(k, '.', nil)
		if err != nil {
			return emptyName
		}
		return n
	}
	envMapper := func(k string) *cpName {
		n, err := adaptName(k, '_', envElementProcessor)
		if err != nil {
			return emptyName
		}
		return n
	}
	mappers := []mapper{defaultMapper}
	if c.env {
		mappers = []mapper{envMapper, defaultMapper}
	}
	reverse := map[string]*cpName{}
	var inserted []string // reverseMappings insertion order
	spellings := nameSet[[]string]{}
	for _, m := range mappers {
		for _, k := range c.src.names {
			if _, done := reverse[k]; done {
				continue
			}
			n := m(k)
			if n.isEmpty() {
				continue
			}
			slot := spellings.slot(n)
			*slot = append(*slot, k)
			reverse[k] = n
			inserted = append(inserted, k)
		}
	}
	for i, n := range spellings.keys {
		*c.mappings.slot(n) = hashOrder(spellings.vals[i], 16)
	}
	if c.src.immutable {
		for _, k := range inserted {
			c.order = append(c.order, reverse[k])
		}
	} else {
		for _, k := range c.src.names {
			if n := reverse[k]; n != nil {
				c.order = append(c.order, n)
			}
		}
	}
	if !c.env {
		for _, k := range c.src.names {
			n := reverse[k]
			if n == nil {
				continue
			}
			for p := n.parent(); !p.isEmpty(); p = p.parent() {
				if c.descendants.contains(p) {
					break
				}
				*c.descendants.slot(p) = struct{}{}
			}
		}
	}
}

// envCandidates is SystemEnvironmentPropertyMapper.map(name).
func envCandidates(n *cpName) []string {
	var out []string
	add := func(s string) {
		for _, o := range out {
			if o == s {
				return
			}
		}
		out = append(out, s)
	}
	add(javaUpper(n.systemEnvironmentForm(false)))
	add(javaUpper(n.systemEnvironmentForm(true)))
	add(n.systemEnvironmentForm(false))
	add(n.systemEnvironmentForm(true))
	return out
}

// sourceValue is getPropertySourceProperty: the environment's own copy
// is asked by exact name.
func (c *cps) sourceValue(k string) (pval, bool) {
	if c.env {
		v, ok := c.src.vals[k]
		return v, ok
	}
	return c.src.get(k)
}

// property is getConfigurationProperty(name).
func (c *cps) property(n *cpName) (pval, bool) {
	if c.filter != nil && !c.filter(n) {
		return pval{}, false
	}
	if c.env {
		for _, k := range envCandidates(n) {
			if v, ok := c.sourceValue(k); ok {
				return v, true
			}
		}
	}
	k := c.src.mapper.mapName(n)
	if n.isEmpty() {
		// PropertySourceOrigin refuses an empty name, and Boot ignores the
		// exception: the empty name is never found.
		return pval{}, false
	}
	if v, ok := c.sourceValue(k); ok {
		return v, true
	}
	if !c.iterable() {
		return pval{}, false
	}
	if mapped, ok := c.mappings.get(n); ok {
		for _, k := range mapped {
			if v, ok := c.sourceValue(k); ok {
				return v, true
			}
		}
	}
	return pval{}, false
}

// containsDescendantOf is containsDescendantOf(name).
func (c *cps) containsDescendantOf(n *cpName) cpState {
	if c.filter != nil {
		// FilteredIterableConfigurationPropertiesSource scans its names.
		for _, o := range c.iter() {
			if n.isAncestorOf(o) {
				return statePresent
			}
		}
		if c.iterable() {
			return stateAbsent
		}
	}
	switch c.src.kind {
	case kindRandom:
		if n.size() > 1 && n.element(0, formDashed) == "random" {
			return statePresent
		}
		return stateAbsent
	}
	if !c.iterable() {
		return stateUnknown
	}
	if !c.env {
		if n.isEmpty() && len(c.descendants.keys) > 0 {
			return statePresent
		}
		if c.descendants.contains(n) {
			return statePresent
		}
		return stateAbsent
	}
	legacy := (*cpName)(nil)
	if n.hasDashedElement() {
		legacy = n.legacyEnvironmentName()
	}
	for _, o := range c.order {
		if n.isAncestorOf(o) || (legacy != nil && legacy.isAncestorOf(o)) {
			return statePresent
		}
	}
	return stateAbsent
}

// iter is the source's names as ConfigurationPropertyNames (an
// IterableConfigurationPropertySource), nil for one that is not.
func (c *cps) iter() []*cpName {
	if c.filter == nil {
		return c.order
	}
	var out []*cpName
	for _, n := range c.order {
		if c.filter(n) {
			out = append(out, n)
		}
	}
	return out
}

func (c *cps) iterable() bool { return c.src.enumerable() || c.src.kind == kindJVM }

// filtered is source.filter(predicate).
func (c *cps) filtered(f func(*cpName) bool) *cps {
	d := *c
	d.filter = f
	return &d
}

// --- sources Boot creates ---

// commandLineSource is SimpleCommandLinePropertySource.
func commandLineSource(name string, args []string) (*source, error) {
	values := map[string][]string{}
	var order []string
	var nonOption []string
	endOfOptions := false
	for _, a := range args {
		if endOfOptions || !strings.HasPrefix(a, "--") {
			nonOption = append(nonOption, a)
			continue
		}
		text := a[2:]
		name, value, hasValue := strings.Cut(text, "=")
		switch {
		case hasValue && name == "":
			return nil, errorf("Invalid argument syntax: %s", a)
		case !hasValue && text == "":
			endOfOptions = true
			continue
		}
		if _, seen := values[name]; !seen {
			order = append(order, name)
			values[name] = nil
		}
		if hasValue {
			values[name] = append(values[name], value)
		}
	}
	vals := map[string]pval{}
	for _, k := range order {
		vals[k] = str(strings.Join(values[k], ","))
	}
	return &source{name: name, kind: kindCommand, names: hashOrder(order, 16), vals: vals, nonOptionArgs: nonOption}, nil
}

// environmentSource is the systemEnvironment source over Environ. The
// names are in the order System.getenv() iterates them.
func environmentSource(environ []string) *source {
	vals := map[string]pval{}
	var order []string
	for _, kv := range environ {
		// The JVM splits at the first "=" after the first character.
		i := strings.Index(kv[min(1, len(kv)):], "=")
		if i < 0 {
			continue
		}
		i += min(1, len(kv))
		k, v := kv[:i], kv[i+1:]
		if k == "" {
			continue
		}
		if _, seen := vals[k]; !seen {
			order = append(order, k)
		}
		vals[k] = str(v)
	}
	return &source{name: "systemEnvironment", kind: kindEnv, names: envOrder(order), vals: vals, immutable: true}
}

// envOrder is the iteration order of the JVM's environment map: a HashMap
// keyed by the names' bytes, sized for the variables it was built from.
func envOrder(names []string) []string {
	capacity := 1
	for capacity < len(names)+3 {
		capacity *= 2
	}
	capacity = hashMapCapacity(len(names), capacity)
	buckets := make([][]string, capacity)
	for _, k := range names {
		var h int32
		for _, b := range []byte(k) {
			h = 31*h + int32(int8(b))
		}
		i := int(javaSpread(h) & uint32(capacity-1))
		buckets[i] = append(buckets[i], k)
	}
	var out []string
	for _, b := range buckets {
		out = append(out, b...)
	}
	return out
}

// applicationInfoSource is ApplicationInfoPropertySource: the process id,
// and the application's version when its jar's manifest names one.
func applicationInfoSource(pid int, version string) *source {
	vals := map[string]pval{"spring.application.pid": {s: strconv.Itoa(pid), typ: 'N'}}
	keys := []string{"spring.application.pid"}
	if hasText(version) {
		vals["spring.application.version"] = str(version)
		keys = append([]string{"spring.application.version"}, keys...)
	}
	return newMapSource("applicationInfo", hashOrder(keys, 16), vals, true)
}

// defaultPropertiesSource is DefaultPropertiesPropertySource as
// SpringApplication adds it: a HashMap the defaults are put into.
func defaultPropertiesSource(defaults map[string]string) *source {
	keys := sortedKeys(defaults)
	vals := map[string]pval{}
	for _, k := range keys {
		vals[k] = str(defaults[k])
	}
	return newMapSource("defaultProperties", hashOrder(keys, presizedCapacity(len(keys))), vals, false)
}

// jvmSystemProperties are the system properties a JVM running a Boot
// application has: the JDK's own and those Boot's startup sets (PID and
// the log charsets from logging, java.awt.headless). Boot reads them above
// the environment and the config files; here they exist only to be
// refused when a read reaches them.
var jvmSystemProperties = []string{
	"CONSOLE_LOG_CHARSET", "FILE_LOG_CHARSET", "PID",
	"apple.awt.application.name", "awt.toolkit", "file.encoding", "file.separator",
	"ftp.nonProxyHosts", "http.nonProxyHosts", "java.awt.graphicsenv", "java.awt.headless",
	"java.awt.printerjob", "java.class.path", "java.class.version", "java.home", "java.io.tmpdir",
	"java.library.path", "java.runtime.name", "java.runtime.version", "java.specification.name",
	"java.specification.vendor", "java.specification.version", "java.vendor", "java.vendor.url",
	"java.vendor.url.bug", "java.vendor.version", "java.version", "java.version.date",
	"java.vm.compressedOopsMode", "java.vm.info", "java.vm.name", "java.vm.specification.name",
	"java.vm.specification.vendor", "java.vm.specification.version", "java.vm.vendor",
	"java.vm.version", "jdk.debug", "line.separator", "native.encoding", "os.arch", "os.name",
	"os.version", "path.separator", "socksNonProxyHosts", "stderr.encoding", "stdout.encoding",
	"sun.arch.data.model", "sun.boot.library.path", "sun.cpu.endian", "sun.io.unicode.encoding",
	"sun.java.command", "sun.java.launcher", "sun.jnu.encoding", "sun.management.compiler",
	"sun.os.patch.level", "user.country", "user.dir", "user.home", "user.language", "user.name",
	"user.timezone", "user.variant",
}

// systemPropertiesSource is the JVM's system properties: the JDK's own,
// whose values a Go binary refuses, and those given with -D, which are
// ordinary values and replace a JDK property of the same name.
func systemPropertiesSource(given map[string]string) *source {
	vals := map[string]pval{}
	names := append([]string{}, jvmSystemProperties...)
	for _, n := range jvmSystemProperties {
		vals[n] = pval{jvm: n}
	}
	for _, n := range sortedKeys(given) {
		if _, jdk := vals[n]; !jdk {
			names = append(names, n)
		}
		vals[n] = str(given[n])
	}
	return &source{name: "systemProperties", kind: kindJVM, names: names, vals: vals}
}
