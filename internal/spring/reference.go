// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing/fstest"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/rt/config"
)

// ReferenceConfig is the configuration a Spring property is decided
// against: the command-line arguments, the process environment, the
// JVM's system properties and the working directory (./application.*,
// ./config/) the application would start with. The assessment never
// reads its own process environment or directory. Nothing is decided
// from a reference that was not given.
type ReferenceConfig struct {
	Args    []string // command-line arguments, as passed to main
	Environ []string // KEY=VALUE, including SPRING_APPLICATION_JSON
	// SystemProperties are KEY=VALUE, as given with java -DKEY=VALUE
	// on the java command line. -D options in JAVA_TOOL_OPTIONS,
	// JDK_JAVA_OPTIONS and _JAVA_OPTIONS in Environ are read too.
	SystemProperties []string
	Dir              string // working directory; "" is an empty directory
}

// propertyState is the one property reader's memory on an Index.
type propertyState struct {
	referenceLoaded bool
	reference       *config.Environment
	referenceWhy    string
	packaged        *config.Environment // packaged configuration alone, for quoting
	packagedLoaded  bool
	outside         map[string]bool // properties asked for with no reference given
	// outsideConditions are the properties class-level conditions asked for
	// with no reference given, by the classes that asked.
	conditionMu       sync.Mutex
	outsideConditions map[string]map[string]bool
	// outsideEntries are entry properties (prefix -> family) asked for
	// with no reference given.
	outsideEntries map[string]string
}

// The one rule for a Spring property. This file is the only code in
// internal/spring and cmd/jago that reads packaged configuration
// (TestOnePropertyReader holds it to that). A property such as
// spring.temporal.namespace can be replaced by the process environment
// (with relaxed names), command-line arguments, SPRING_APPLICATION_JSON,
// system properties, and files outside the jar, and none of those is in
// the jar. So a literal in packaged application.* decides nothing by
// itself. A property is decided only from a reference configuration
// that rt/config.Load resolved, and without one it is named, with the
// packaged value quoted and the sources that could not be seen. Every
// decision that reads a Spring property goes through Property.

// PropertyDecision is what a reference configuration says about one
// Spring property.
type PropertyDecision struct {
	// Decided reports that the reference configuration settled the
	// property. Value is meaningful when Set is true; Decided with Set
	// false means the property is absent from it.
	Decided, Set bool
	Value        string
	// Why says why the property is not decided. Empty when it is.
	Why string
}

// Property decides one Spring property. Lists given as key[0], key[1]
// are read with PropertyList.
func (ix *Index) Property(key string) PropertyDecision {
	ix.noteOutside(key)
	return ix.decide(key)
}

// ConditionProperty is Property for a class-level condition. It is the same
// decision; what differs is where an undecided one is stated. The caller
// records it with noteOutsideCondition once the class's outcome is known to
// depend on it, and the report puts it under its own heading in the one
// configuration gap.
func (ix *Index) ConditionProperty(key, class string) PropertyDecision {
	return ix.decide(key)
}

func (ix *Index) decide(key string) PropertyDecision {
	env, d := ix.environment(key)
	if env == nil {
		return d
	}
	value, ok, err := env.Lookup(key)
	if err != nil {
		return PropertyDecision{Why: key + " in the reference configuration: " + err.Error()}
	}
	return PropertyDecision{Decided: true, Set: ok, Value: value}
}

// PropertyList decides a list property as Spring's binder binds a
// List<String>: the first property source that has it, as one
// comma-separated value or as key[0], key[1], ..., supplies the whole
// list. Set is true when the list has any entry; Value joins it.
func (ix *Index) PropertyList(key string) (PropertyDecision, []string) {
	ix.noteOutside(key)
	env, d := ix.environment(key)
	if env == nil {
		return d, nil
	}
	list, _, err := env.BindList(key)
	if err != nil {
		return PropertyDecision{Why: key + " in the reference configuration: " + err.Error()}, nil
	}
	var out []string
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return PropertyDecision{Decided: true, Set: len(out) != 0, Value: strings.Join(out, ",")}, out
}

// EntryKeys decides which keys the reference configuration sets under
// prefix, a property that registers a family's entry points by name:
// every key the binder sees there (every source, relaxed names),
// sorted, each spelled prefix.rest. A prefix that a map cannot bind is
// not decided. With no reference given the prefix is recorded for the
// run's configuration gap under the family, whatever operations exist.
func (ix *Index) EntryKeys(prefix, family string) (PropertyDecision, []string) {
	if ix.Reference == nil {
		ix.props.conditionMu.Lock()
		if ix.props.outsideEntries == nil {
			ix.props.outsideEntries = map[string]string{}
		}
		ix.props.outsideEntries[prefix] = family
		ix.props.conditionMu.Unlock()
	}
	env, d := ix.environment(prefix)
	if env == nil {
		return d, nil
	}
	bound, err := env.Bind(prefix)
	if err != nil {
		return PropertyDecision{Why: prefix + " in the reference configuration: " + err.Error()}, nil
	}
	keys := make([]string, 0, len(bound))
	for k := range bound {
		keys = append(keys, prefix+"."+k)
	}
	sort.Strings(keys)
	return PropertyDecision{Decided: true, Set: len(keys) != 0}, keys
}

// PropertyTree decides every property below a prefix at once, for a
// framework whose settings are a whole family (otel.*): the names and
// values the reference configuration has under it, as rt/config's binder
// gives them. Without a reference configuration it is undecided, and the
// run's one gap names prefix.*.
func (ix *Index) PropertyTree(prefix string) (map[string]string, PropertyDecision) {
	ix.noteOutside(prefix + ".*")
	env, d := ix.environment(prefix + ".*")
	if env == nil {
		return nil, d
	}
	tree, err := env.Bind(prefix)
	if err != nil {
		return nil, PropertyDecision{Why: prefix + ".* in the reference configuration: " + err.Error()}
	}
	return tree, PropertyDecision{Decided: true, Set: len(tree) != 0}
}

// OutsideEntries maps each entry property asked for with no reference
// configuration to the family whose entry points it registers.
func (ix *Index) OutsideEntries() map[string]string {
	ix.props.conditionMu.Lock()
	defer ix.props.conditionMu.Unlock()
	out := map[string]string{}
	for k, v := range ix.props.outsideEntries {
		out[k] = v
	}
	return out
}

// noteOutside records, when no reference was given, that a decision
// asked for key, for the run's configuration gap.
func (ix *Index) noteOutside(key string) {
	if ix.Reference == nil {
		if ix.props.outside == nil {
			ix.props.outside = map[string]bool{}
		}
		ix.props.outside[key] = true
	}
}

// environment returns the reference environment a decision reads, or,
// with none, the undecided answer.
func (ix *Index) environment(key string) (*config.Environment, PropertyDecision) {
	env, why := ix.referenceEnvironment()
	if env == nil {
		return nil, PropertyDecision{Why: ix.undecided(key, why)}
	}
	return env, PropertyDecision{}
}

// undecided says why a property has no decision, quoting the packaged
// value when there is one.
func (ix *Index) undecided(key, why string) string {
	if why != "" {
		return key + ": " + why
	}
	msg := key + " is a Spring property: the process environment, command-line arguments, SPRING_APPLICATION_JSON, system properties and files outside the jar can replace it, and no reference configuration was given"
	if !ix.props.packagedLoaded {
		ix.props.packagedLoaded = true
		ix.props.packaged, _ = ix.loadReference(&ReferenceConfig{})
	}
	if env := ix.props.packaged; env != nil {
		if v, ok, err := env.Lookup(key); err == nil && ok {
			return msg + " (packaged value: " + strconv.Quote(v) + ")"
		}
	}
	return msg + " (not set in packaged configuration)"
}

// referenceEnvironment loads the reference configuration once. It
// returns no environment, and the reason, when none was given or Load
// refused it.
func (ix *Index) referenceEnvironment() (*config.Environment, string) {
	if ix.Reference == nil {
		return nil, ""
	}
	if !ix.props.referenceLoaded {
		ix.props.referenceLoaded = true
		ix.props.reference, ix.props.referenceWhy = ix.loadReference(ix.Reference)
	}
	return ix.props.reference, ix.props.referenceWhy
}

// loadReference runs rt/config.Load over the packaged resources and the
// given arguments, environment and directory.
func (ix *Index) loadReference(ref *ReferenceConfig) (*config.Environment, string) {
	for name := range ix.App.LibResources {
		if appjar.IsBootConfiguration(name) {
			return nil, "a dependency jar packages configuration (" + name + ") that this assessment did not read"
		}
	}
	sysprops, why := systemProperties(ref)
	if why != "" {
		return nil, why
	}
	files := fstest.MapFS{}
	for name, data := range ix.App.Resources {
		files[name] = &fstest.MapFile{Data: data}
	}
	dir := ref.Dir
	if dir == "" {
		empty, err := os.MkdirTemp("", "jago-reference-*")
		if err != nil {
			return nil, err.Error()
		}
		defer os.RemoveAll(empty)
		dir = empty
	}
	env, err := config.Load(&config.Args{
		Dir: dir, Classpath: files, Environ: ref.Environ, Args: ref.Args,
		SystemProperties: sysprops,
	})
	if err != nil {
		return nil, fmt.Sprintf("the reference configuration did not load: %v", err)
	}
	return env, ""
}

func (ix *Index) noteOutsideCondition(keys []string, class string) {
	if len(keys) == 0 {
		return
	}
	ix.props.conditionMu.Lock()
	defer ix.props.conditionMu.Unlock()
	if ix.props.outsideConditions == nil {
		ix.props.outsideConditions = map[string]map[string]bool{}
	}
	for _, key := range keys {
		if ix.props.outsideConditions[key] == nil {
			ix.props.outsideConditions[key] = map[string]bool{}
		}
		ix.props.outsideConditions[key][class] = true
	}
}

// OutsideConditions maps each property a class-level condition read with no
// reference configuration to the classes whose conditions asked for it.
func (ix *Index) OutsideConditions() map[string][]string {
	ix.props.conditionMu.Lock()
	defer ix.props.conditionMu.Unlock()
	out := map[string][]string{}
	for key, classes := range ix.props.outsideConditions {
		for class := range classes {
			out[key] = append(out[key], class)
		}
		sort.Strings(out[key])
	}
	return out
}

// OutsideProperties lists, sorted, the Spring properties a decision
// asked for while no reference configuration was given. Each is
// undecided; the report states them once for the run.
func (ix *Index) OutsideProperties() []string {
	var out []string
	for key := range ix.props.outside {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// ReferenceProblem says why a reference configuration that was given
// could not be used. It is empty when none was given or it loaded.
func (ix *Index) ReferenceProblem() string {
	if ix.Reference == nil {
		return ""
	}
	_, why := ix.referenceEnvironment()
	return why
}

// javaOptionVariables are the environment variables the JVM and the
// java launcher read options from, in the order their -D options are
// applied: a later one replaces an earlier one, and the java command
// line sits between JDK_JAVA_OPTIONS and _JAVA_OPTIONS.
var javaOptionVariables = []string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "", "_JAVA_OPTIONS"}

// systemProperties gathers the -D system properties the JVM would have.
// An option variable this cannot read word by word (quotes, escapes, an
// @argfile or a VM options file) makes every property undecided, with
// the reason, rather than ignoring what it might set.
func systemProperties(ref *ReferenceConfig) (map[string]string, string) {
	env := map[string]string{}
	for _, kv := range ref.Environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	out := map[string]string{}
	for _, name := range javaOptionVariables {
		if name == "" {
			for _, kv := range ref.SystemProperties {
				k, v, _ := strings.Cut(kv, "=")
				if k == "" {
					return nil, fmt.Sprintf("system property %q has no name", kv)
				}
				out[k] = v
			}
			continue
		}
		value, ok := env[name]
		if !ok {
			continue
		}
		if strings.ContainsAny(value, "\"'\\") {
			return nil, name + " quotes or escapes its options, which this assessment does not read; give its -D options with --config-sysprop instead"
		}
		for _, word := range strings.Fields(value) {
			switch {
			case strings.HasPrefix(word, "@"),
				strings.HasPrefix(word, "-XX:VMOptionsFile="),
				strings.HasPrefix(word, "-XX:Flags="):
				return nil, name + " reads options from a file (" + word + ") that this assessment does not read"
			case strings.HasPrefix(word, "-D"):
				k, v, _ := strings.Cut(word[2:], "=")
				if k == "" {
					return nil, name + " has a -D option with no name"
				}
				out[k] = v
			}
		}
	}
	return out, ""
}

// duplicatePackagedConfiguration lists the Boot configuration files the
// application archive holds more than once.
func duplicatePackagedConfiguration(app *appjar.App) []string {
	var out []string
	for _, name := range app.DuplicateConfiguration {
		if appjar.IsBootConfiguration(name) {
			out = append(out, name)
		}
	}
	return out
}

// packagedKeys lists the keys a packaged configuration file sets, in
// order, and never their values: a packaged value is not what runs, so
// a key found here can only refuse, never credit. yaml selects YAML.
func packagedKeys(data []byte, yaml bool) ([]string, error) {
	docs, err := config.PackagedPropertyDocuments(data, yaml)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, doc := range docs {
		for _, p := range doc {
			keys = append(keys, p.Key)
		}
	}
	return keys, nil
}

// eachPackagedConfiguration calls f with the keys, never the values, of
// every Boot configuration file the application and its dependencies
// package, labelled by where it is. It is for refusing: a packaged key
// can only say that outside the reference something may be set.
func (ix *Index) eachPackagedConfiguration(f func(label string, keys []string, err error)) {
	for name, data := range ix.App.Resources {
		if appjar.IsBootConfiguration(name) {
			keys, err := packagedKeys(data, path.Ext(name) != ".properties")
			f(name, keys, err)
		}
	}
	for name, files := range ix.App.LibMeta {
		if !appjar.IsBootConfiguration(name) {
			continue
		}
		for _, file := range files {
			keys, err := packagedKeys(file.Data, path.Ext(name) != ".properties")
			f(file.Jar+"!"+name, keys, err)
		}
	}
}

// ResolvePlaceholders decides text with its ${key} and ${key:default}
// placeholders resolved against the reference configuration, as Spring
// resolves a request mapping. Value is the resolved text.
func (ix *Index) ResolvePlaceholders(text string) PropertyDecision {
	env, why := ix.referenceEnvironment()
	if env == nil {
		if why == "" {
			why = "no reference configuration was given"
		}
		return PropertyDecision{Why: strconv.Quote(text) + ": " + why}
	}
	out, err := env.ResolvePlaceholders(text)
	if err != nil {
		return PropertyDecision{Why: strconv.Quote(text) + " in the reference configuration: " + err.Error()}
	}
	return PropertyDecision{Decided: true, Set: true, Value: out}
}

// jndiProvider says whether a JNDI provider may be present. Java reads
// one from a jndi.properties resource or the java.naming.factory.initial
// system property. With a reference configuration the property is
// decided through it (any source that sets it counts, to be safe), so
// absent is true only when neither can supply a provider. Without one
// the build universe keeps DECISIONS.md G27: the class path is fixed and
// a system property is outside the build's configuration.
func (ix *Index) jndiProvider() (absent bool, why string) {
	if hasResource(ix.App, "jndi.properties") { // config:ok: a JNDI resource, not a Spring property file
		return false, "jndi.properties on the class path names a JNDI provider, which the runtime decides"
	}
	if ix.Reference == nil {
		return true, "no JNDI provider (no jndi.properties on the class path; G27 leaves a java.naming.factory.initial system property outside the build's configuration)"
	}
	d := ix.Property(jndiFactory)
	switch {
	case d.Decided && !d.Set:
		return true, "no JNDI provider (no jndi.properties on the class path, and the reference configuration sets no " + jndiFactory + ")"
	case d.Decided:
		return false, "the reference configuration sets " + jndiFactory + ", so the runtime decides whether its JNDI provider answers"
	}
	return false, "whether the reference configuration sets " + jndiFactory + " is not decided"
}

const jndiFactory = "java.naming.factory.initial"
