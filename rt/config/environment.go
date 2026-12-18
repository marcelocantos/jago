// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package config reproduces Spring Boot's externalised configuration:
// the property sources Boot builds (command line, SPRING_APPLICATION_JSON,
// Cloud Foundry's VCAP variables, the operating system environment,
// config files, default properties), their precedence, profiles,
// placeholders, and the two ways Boot reads a name:
// Environment.getProperty and the binder.
//
// It is a port of the parts of Spring Boot 4.2 (and SnakeYAML 2.7) that
// build the Environment. What Boot supports and this package does not
// (${random.*}, config trees, XML properties, import kinds from a library, ...)
// is an error that names the feature. See README.md.
package config

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Args are the inputs of Load.
type Args struct {
	Dir       string            // working directory: ./application.* and ./config/ are read here ("" means ".")
	Classpath fs.FS             // the application's packaged resources
	Environ   []string          // KEY=VALUE, as os.Environ returns
	Args      []string          // command-line arguments
	Defaults  map[string]string // SpringApplication default properties (lowest precedence)
	// SystemProperties are the system properties given to the JVM with
	// -D (on the java command line or in JAVA_TOOL_OPTIONS,
	// JDK_JAVA_OPTIONS or _JAVA_OPTIONS). Boot reads them above the
	// environment and the config files and below the command line.
	SystemProperties map[string]string
	// ApplicationVersion is the Implementation-Version of the application
	// jar's manifest, which Boot exposes as spring.application.version.
	ApplicationVersion string
	// ReadFile, when set, is told each file Load reads from the file
	// system (not the class path), by the path it was opened at.
	ReadFile func(path string)
}

// loader holds what Load reads from.
type loader struct {
	dir         string
	classpath   fs.FS
	environ     map[string]string
	configNames []string
	mapper      *lastMapping
	readFile    func(string)
}

// Environment is a loaded configuration. Its methods may be called from
// several goroutines; reads are serialised, because a read changes Boot's
// memory of the last name it mapped.
type Environment struct {
	mu              sync.Mutex
	ps              *propertySources
	active          []string
	defaultProfiles []string
}

// Load builds the Environment SpringApplication builds for the same inputs.
func Load(args *Args) (*Environment, error) {
	if args == nil {
		args = &Args{}
	}
	dir := args.Dir
	if dir == "" {
		dir = "."
	}
	envSource := environmentSource(args.Environ)
	environ := map[string]string{}
	for k, v := range envSource.vals {
		environ[k] = v.s
	}
	mapper := &lastMapping{}
	envSource.mapper = mapper
	read := args.ReadFile
	if read == nil {
		read = func(string) {}
	}
	l := &loader{dir: dir, classpath: args.Classpath, environ: environ, mapper: mapper, readFile: read}

	// SpringApplication.prepareEnvironment: StandardEnvironment's two
	// sources, the default properties, the command line, applicationInfo.
	ps := &propertySources{mapper: mapper}
	ps.addLast(systemPropertiesSource(args.SystemProperties))
	ps.addLast(envSource)
	if len(args.Defaults) > 0 {
		ps.addLast(defaultPropertiesSource(args.Defaults))
	}
	if len(args.Args) > 0 {
		cmd, err := commandLineSource("commandLineArgs", args.Args)
		if err != nil {
			return nil, err
		}
		ps.addFirst(cmd)
	}
	ps.addLast(applicationInfoSource(os.Getpid(), args.ApplicationVersion))
	attach(ps)

	// The environment post-processors, in their order.
	random := &source{name: "random", kind: kindRandom}
	if ps.find("systemEnvironment") >= 0 {
		ps.addAfter("systemEnvironment", random)
	} else {
		ps.addLast(random)
	}
	if err := addVcap(ps); err != nil {
		return nil, err
	}
	if err := addApplicationJSON(ps); err != nil {
		return nil, err
	}
	d, err := newConfigData(l, ps)
	if err != nil {
		return nil, err
	}
	cfg, profiles, err := d.processAndApply()
	if err != nil {
		return nil, err
	}
	for _, s := range cfg {
		ps.addLast(s)
	}
	ps.moveToEnd("defaultProperties")
	ps.moveToEnd("applicationInfo")
	ps.moveToEnd("defaultProperties")
	if ps.containsProperty("spring.main.environment-prefix") {
		return nil, errorf("Environment prefix cannot be set via properties.")
	}
	if err := checkSpringMain(ps); err != nil {
		return nil, err
	}
	attach(ps)
	// ${random.*}: a configuration that uses one is refused at Load, where
	// it is written in an argument, JSON, a file or the default
	// properties; one that only a read builds is refused at that read.
	for _, s := range ps.list {
		if s.kind != kindMap && s.kind != kindCommand {
			continue
		}
		for _, k := range s.names {
			if randomPlaceholder.MatchString(s.vals[k].s) {
				return nil, unsupported("${random.*}", fmt.Sprintf("the property %s in %s", k, s.name))
			}
		}
	}
	e := &Environment{ps: ps, active: profiles.active, defaultProfiles: profiles.defaults}
	if err := e.settleProfiles(); err != nil {
		return nil, err
	}
	// The source list is now fixed. Environment and Binder search it
	// differently. Only share reads within the same resolution mode.
	ps.lookupCache = &placeholderCache{mapper: mapper}
	ps.bindCache = &placeholderCache{mapper: mapper}
	return e, nil
}

var randomPlaceholder = regexp.MustCompile(`(^|[^\\])\$\{random\.`)

// attach is ConfigurationPropertySources.attach.
func attach(ps *propertySources) {
	attached := ps.remove("configurationProperties")
	if attached == nil {
		attached = &source{name: "configurationProperties", kind: kindAttached, env: ps}
	}
	ps.addFirst(attached)
}

// settleProfiles is what AbstractEnvironment does when the profiles are
// read: no active profile means the spring.profiles.active property is
// read again; the default profiles still being "default" means
// spring.profiles.default is.
func (e *Environment) settleProfiles() error {
	if len(e.active) == 0 {
		v, found, err := e.ps.getProperty(propActiveProfiles, true)
		if err != nil {
			return err
		}
		if found && hasText(v) {
			list := delimitedList(trimAllWhitespace(v), ",")
			for _, p := range list {
				if err := validateProfile(p); err != nil {
					return err
				}
			}
			e.active = appendUnique(nil, list...)
		}
	}
	if len(e.defaultProfiles) == 1 && e.defaultProfiles[0] == "default" {
		v, found, err := e.ps.getProperty(propDefaultProfiles, true)
		if err != nil {
			return err
		}
		if found && hasText(v) {
			list := delimitedList(trimAllWhitespace(v), ",")
			for _, p := range list {
				if err := validateProfile(p); err != nil {
					return err
				}
			}
			e.defaultProfiles = appendUnique(nil, list...)
		}
	}
	return nil
}

// --- reading the environment ---

// findPropertyValue is ConfigurationPropertySourcesPropertyResolver's:
// a valid name is looked up relaxed and only relaxed; any other name
// exactly, source by source.
func (p *propertySources) findPropertyValue(key string) (pval, bool) {
	if n := nameOf(key); n != nil {
		return p.findConfigurationProperty(n)
	}
	for _, s := range p.list {
		if v, ok := s.get(key); ok {
			return v, true
		}
	}
	return pval{}, false
}

// getProperty is Environment.getProperty(key): placeholders in a string
// value resolved (strictly: one that has no value is an error, unless
// lenient).
func (p *propertySources) getProperty(key string, strict bool) (string, bool, error) {
	v, ok := p.findPropertyValue(key)
	if !ok {
		return "", false, nil
	}
	text, err := v.use()
	if err != nil {
		return "", false, err
	}
	if v.typ != 0 {
		return text, true, nil
	}
	r := &placeholderResolver{cache: p.lookupCache, lenient: !strict, lookup: func(k string) (string, bool, error) {
		v, ok := p.findPropertyValue(k)
		if !ok {
			return "", false, nil
		}
		s, err := v.use()
		return s, err == nil, err
	}}
	out, err := r.resolve(text, []string{key})
	if err != nil {
		return "", false, err
	}
	return out, true, nil
}

// containsProperty is Environment.containsProperty.
func (p *propertySources) containsProperty(key string) bool {
	if n := nameOf(key); n != nil {
		_, ok := p.findConfigurationProperty(n)
		return ok
	}
	for _, s := range p.list {
		if _, ok := s.get(key); ok {
			return true
		}
	}
	return false
}

// binder is Binder.get(environment): every source but the attached one,
// placeholders resolved leniently against the sources in order.
func (p *propertySources) binder() *binder {
	lookup := func(k string) (string, bool, error) {
		for _, s := range p.list {
			if v, ok := s.get(k); ok {
				t, err := v.use()
				return t, err == nil, err
			}
		}
		return "", false, nil
	}
	return &binder{
		sources: p.configurationPropertySources(),
		resolve: func(v pval) (pval, error) {
			r := &placeholderResolver{cache: p.bindCache, lookup: lookup, lenient: true}
			s, err := r.resolve(v.s, nil)
			return str(s), err
		},
	}
}

// --- SpringApplication's own binding ---

// springMainBooleans and springMainEnums are the properties of
// SpringApplication that "spring.main" binds; a value that does not
// convert stops the application ("Cannot bind to SpringApplication").
var (
	springMainBooleans = []string{"allow-bean-definition-overriding", "allow-circular-references", "keep-alive", "lazy-initialization", "log-startup-info", "register-shutdown-hook"}
	springMainEnums    = map[string]target{
		"banner-mode":          {kind: tEnum, enum: []string{"OFF", "CONSOLE", "LOG"}, label: "org.springframework.boot.Banner$Mode"},
		"web-application-type": {kind: tEnum, enum: []string{"NONE", "SERVLET", "REACTIVE"}, label: "org.springframework.boot.WebApplicationType"},
	}
)

func checkSpringMain(ps *propertySources) error {
	b := ps.binder()
	for _, n := range springMainBooleans {
		if _, err := b.bind(mustName("spring.main."+n), targetBool, nil); err != nil {
			return errorf("Cannot bind to SpringApplication: %w", err)
		}
	}
	for _, n := range sortedKeys(springMainEnums) {
		if _, err := b.bind(mustName("spring.main."+n), springMainEnums[n], nil); err != nil {
			return errorf("Cannot bind to SpringApplication: %w", err)
		}
	}
	sources, err := b.bind(mustName("spring.main.sources"), targetSet, nil)
	if err != nil {
		return errorf("Cannot bind to SpringApplication: %w", err)
	}
	if sources != nil && len(sources.([]string)) > 0 {
		return unsupported("spring.main.sources", "bean sources "+strings.Join(sources.([]string), ",")+" (classes or resources Spring loads by name)")
	}
	return nil
}

// --- the cloud platform ---

// activeCloudPlatform is CloudPlatform.getActive(environment).
func activeCloudPlatform(ps *propertySources) (string, error) {
	prop, found, err := ps.getProperty(propCloudPlatform, true)
	if err != nil {
		return "", err
	}
	for _, p := range cloudPlatforms {
		if found && strings.EqualFold(p, prop) {
			return p, nil
		}
		if !found {
			ok, err := cloudPlatformDetected(ps, p)
			if err != nil {
				return "", err
			}
			if ok {
				return p, nil
			}
		}
	}
	return "", nil
}

// cloudPlatformActive is CloudPlatform.isActive(environment).
func cloudPlatformActive(ps *propertySources, platform string) (bool, error) {
	prop, found, err := ps.getProperty(propCloudPlatform, true)
	if err != nil {
		return false, err
	}
	if found {
		return strings.EqualFold(platform, prop), nil
	}
	return cloudPlatformDetected(ps, platform)
}

func cloudPlatformDetected(ps *propertySources, platform string) (bool, error) {
	has := ps.containsProperty
	switch platform {
	case "CLOUD_FOUNDRY":
		return has("VCAP_APPLICATION") || has("VCAP_SERVICES"), nil
	case "HEROKU":
		return has("DYNO"), nil
	case "SAP":
		return has("HC_LANDSCAPE"), nil
	case "NOMAD":
		return has("NOMAD_ALLOC_ID"), nil
	case "KUBERNETES":
		i := ps.find("systemEnvironment")
		if i < 0 {
			return false, nil
		}
		env := ps.list[i]
		if _, ok := env.get("KUBERNETES_SERVICE_HOST"); ok {
			if _, ok := env.get("KUBERNETES_SERVICE_PORT"); ok {
				return true, nil
			}
		}
		for _, n := range env.names {
			if svc, ok := strings.CutSuffix(n, "_SERVICE_HOST"); ok {
				if _, ok := env.get(svc + "_SERVICE_PORT"); ok {
					return true, nil
				}
			}
		}
		return false, nil
	case "AZURE_APP_SERVICE":
		return has("WEBSITE_SITE_NAME") && has("WEBSITE_INSTANCE_ID") && has("WEBSITE_RESOURCE_GROUP") && has("WEBSITE_SKU"), nil
	case "AWS_ECS":
		v, found, err := ps.getProperty("AWS_EXECUTION_ENV", true)
		if err != nil {
			return false, err
		}
		return found && strings.HasPrefix(v, "AWS_ECS"), nil
	}
	return false, nil
}

// --- the public API ---

// Lookup is Environment.getProperty: the value of key with its
// placeholders resolved. A placeholder with no value and no default is
// a *PlaceholderError, as Boot throws it on the read.
func (e *Environment) Lookup(key string) (string, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ps.getProperty(key, true)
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
func (e *Environment) ActiveProfiles() []string { return append([]string{}, e.active...) }

// DefaultProfiles returns the profiles that count as active while none is.
func (e *Environment) DefaultProfiles() []string {
	return append([]string{}, e.defaultProfiles...)
}

// Accepts is Environment.acceptsProfiles(Profiles.of(expr)): whether the
// active profiles (the default ones when none is active) satisfy a
// @Profile expression. The error is a malformed expression.
func (e *Environment) Accepts(expr string) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	m, err := parseProfiles([]string{expr})
	if err != nil {
		return false, err
	}
	var verr error
	ok := m(func(p string) bool {
		if err := validateProfile(p); err != nil && verr == nil {
			verr = err
		}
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
	})
	return ok, verr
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
	names := make([]string, len(e.ps.list))
	for i, s := range e.ps.list {
		names[i] = s.name
	}
	return names
}

// SourceKeys returns the sorted property names of one enumerable source,
// or nil when there is no such source or it cannot be enumerated.
func (e *Environment) SourceKeys(name string) []string {
	for _, s := range e.ps.list {
		if s.name == name && s.enumerable() {
			keys := append([]string{}, s.names...)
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
	for _, s := range e.ps.list {
		if s.kind == kindMap || s.kind == kindCommand {
			for _, k := range s.names {
				seen[k] = true
			}
		}
	}
	return sortedKeys(seen)
}

// Bind is the binder bound to a Map<String,String> under prefix: every
// name below the prefix in any source, keyed as its own source spells it
// (environment names lower case with dots, indexes without brackets),
// with the value of highest precedence and its placeholders resolved. An
// empty map means nothing is bound; an error means the prefix itself has
// a value that is not a map, or is not a valid name.
func (e *Environment) Bind(prefix string) (map[string]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, err := nameOfStrict(prefix)
	if err != nil {
		return nil, err
	}
	v, err := e.ps.binder().bind(n, targetMap, nil)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return map[string]string{}, nil
	}
	return v.(map[string]string), nil
}

// BindList is the binder bound to a List<String>: the first source that
// has the name, as one comma-separated value or as name[0], name[1], ...,
// decides the whole list; a later source never adds to or overwrites
// single elements of it. ok is false when no source has it.
func (e *Environment) BindList(name string) (list []string, ok bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, err := nameOfStrict(name)
	if err != nil {
		return nil, false, err
	}
	v, err := e.ps.binder().bind(n, targetList, nil)
	if err != nil || v == nil {
		return nil, false, err
	}
	return v.([]string), true, nil
}

// ResolvePlaceholders is Environment.resolveRequiredPlaceholders: every
// ${key} and ${key:default} in text replaced from the environment. A
// placeholder with no value and no default is a *PlaceholderError.
func (e *Environment) ResolvePlaceholders(text string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.ps
	r := &placeholderResolver{cache: p.lookupCache, lookup: func(k string) (string, bool, error) {
		v, ok := p.findPropertyValue(k)
		if !ok {
			return "", false, nil
		}
		s, err := v.use()
		return s, err == nil, err
	}}
	return r.resolve(text, nil)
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

func (e *Environment) String() string {
	return fmt.Sprintf("config.Environment%v", e.Sources())
}
