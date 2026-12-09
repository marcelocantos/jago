// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Property names Boot reads while it loads configuration.
const (
	propActiveProfiles  = "spring.profiles.active"
	propIncludeProfiles = "spring.profiles.include"
	propDefaultProfiles = "spring.profiles.default"
	propProfileGroups   = "spring.profiles.group"
	propConfigName      = "spring.config.name"
	propConfigLocation  = "spring.config.location"
	propConfigAdditonal = "spring.config.additional-location"
	propConfigImport    = "spring.config.import"
	propOnProfile       = "spring.config.activate.on-profile"
	propOnCloud         = "spring.config.activate.on-cloud-platform"
	propLegacyProfiles  = "spring.profiles"
	propApplicationJSON = "spring.application.json"
	envApplicationJSON  = "SPRING_APPLICATION_JSON"
	defaultConfigName   = "application"
	defaultProfileName  = "default"
)

// defaultLocations are Boot's default config location entries, lowest
// precedence first. The locations of one entry (separated by ";") are
// read together: all their files without a profile, then all their files
// of the first profile, and so on.
var defaultLocations = []string{
	"optional:classpath:/;optional:classpath:/config/",
	"optional:file:./;optional:file:./config/;optional:file:./config/*/",
}

// extensions are the config file extensions, lowest precedence first:
// in one directory application.properties beats application.yml, which
// beats application.yaml.
var extensions = []string{"yaml", "yml", "xml", "properties"}

var randomPlaceholder = regexp.MustCompile(`(^|[^\\])\$\{random\.`)

// Load builds the Environment Boot builds for the same inputs.
func Load(args *Args) (*Environment, error) {
	if args == nil {
		args = &Args{}
	}
	l := &loader{args: args}
	if l.args.Dir == "" {
		l.args.Dir = "."
	}
	return l.load()
}

type loader struct {
	args *Args
}

func (l *loader) load() (*Environment, error) {
	env := map[string]string{}
	for _, kv := range l.args.Environ {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			env[k] = v
		}
	}

	// The sources that exist before config files are read.
	var head []*source // above the config files
	if len(l.args.Args) > 0 {
		cmd, err := commandLineSource(l.args.Args)
		if err != nil {
			return nil, err
		}
		head = append(head, cmd)
	}
	sysProps := &source{name: "systemProperties", kind: kindOpaque, hidden: true}
	sysEnv := newEnvSource(env)
	random := &source{name: "random", kind: kindOpaque, hidden: true}
	info := newMapSource("applicationInfo", &document{keys: []string{"spring.application.pid"}, values: map[string]string{"spring.application.pid": strconv.Itoa(os.Getpid())}})
	var tail []*source // below the config files
	tail = append(tail, info)
	if len(l.args.Defaults) > 0 {
		d := newDocument()
		keys := make([]string, 0, len(l.args.Defaults))
		for k := range l.args.Defaults {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			d.put(k, l.args.Defaults[k])
		}
		tail = append(tail, newMapSource("defaultProperties", d))
	}

	// SPRING_APPLICATION_JSON sits between the command line and the
	// system properties. It is looked for in everything that exists so far.
	probe := &Environment{sources: append(append(append([]*source{}, head...), sysProps, sysEnv, random), tail...)}
	jsonText, ok, err := probe.raw(propApplicationJSON)
	if err == nil && (!ok || jsonText == "") {
		jsonText, ok, err = probe.raw(envApplicationJSON)
	}
	if err != nil {
		return nil, err
	}
	if ok && jsonText != "" {
		d, err := parseApplicationJSON(jsonText)
		if err != nil {
			return nil, err
		}
		head = append(head, newMapSource("spring.application.json", d))
	}
	initial := append(append(append([]*source{}, head...), sysProps, sysEnv, random), tail...)
	if err := checkInitialImport(initial); err != nil {
		return nil, err
	}
	if err := checkInitialLegacy(initial); err != nil {
		return nil, err
	}

	// Config files.
	cfgSources, profiles, defaults, err := l.loadConfigData(initial)
	if err != nil {
		return nil, err
	}

	e := &Environment{
		active:          profiles,
		defaultProfiles: defaults,
	}
	e.sources = append(e.sources, &source{name: "configurationProperties", kind: kindConfigProperties, hidden: true})
	e.sources = append(e.sources, head...)
	e.sources = append(e.sources, sysProps, sysEnv, random)
	e.sources = append(e.sources, cfgSources...)
	e.sources = append(e.sources, tail...)

	// ${random.*}: nothing here produces random values.
	for _, s := range e.sources {
		if s.kind != kindMap {
			continue
		}
		for _, k := range s.doc.keys {
			if randomPlaceholder.MatchString(s.doc.values[k]) {
				return nil, unsupported("${random.*}", fmt.Sprintf("the property %s in %s", k, s.name))
			}
		}
	}
	return e, nil
}

// importsIn reports whether a source sets spring.config.import in any
// form: a value, a list in a file or JSON, an indexed argument, an
// indexed environment variable. An empty value imports nothing.
func importsIn(src *source) bool {
	root := mustName(propConfigImport)
	var names []*propName
	var keys []string
	switch src.kind {
	case kindMap:
		names, keys = src.names, src.doc.keys
	case kindEnv:
		names, keys = src.envNames, src.envKeys
	}
	for i, n := range names {
		if n == nil {
			continue
		}
		switch {
		case n.equals(root):
			v, _ := src.exactOf(keys[i])
			if strings.TrimSpace(v) != "" {
				return true
			}
		case n.hasPrefix(root):
			v, _ := src.exactOf(keys[i])
			if strings.TrimSpace(v) != "" {
				return true
			}
		}
	}
	return false
}

// checkInitialLegacy rejects the pre-2.4 spring.profiles key wherever it
// is set before the config files are read.
func checkInitialLegacy(sources []*source) error {
	legacy := mustName(propLegacyProfiles)
	for _, s := range sources {
		var names []*propName
		switch s.kind {
		case kindMap:
			names = s.names
		case kindEnv:
			names = s.envNames
		}
		for _, n := range names {
			if n != nil && isLegacyProfilesName(n, legacy) {
				return fmt.Errorf("config: Property 'spring.profiles' from %s is invalid and should be replaced with 'spring.config.activate.on-profile'", s.name)
			}
		}
	}
	return nil
}

func isLegacyProfilesName(n, legacy *propName) bool {
	return n.equals(legacy) || (n.hasPrefix(legacy) && len(n.elems) == len(legacy.elems)+1 && n.elems[len(n.elems)-1].typ == typeNumericallyIndexed)
}

func checkInitialImport(sources []*source) error {
	for _, s := range sources {
		if importsIn(s) {
			return unsupported(propConfigImport, "set in "+s.name)
		}
	}
	return nil
}

// commandLineSource is SimpleCommandLinePropertySource: "--name=value"
// options, repeated options joined with commas, other words ignored.
func commandLineSource(args []string) (*source, error) {
	values := map[string][]string{}
	var order []string
	endOfOptions := false
	for _, a := range args {
		if endOfOptions || !strings.HasPrefix(a, "--") {
			continue
		}
		if a == "--" {
			endOfOptions = true
			continue
		}
		name, value, hasValue := strings.Cut(a[2:], "=")
		if name == "" {
			return nil, fmt.Errorf("config: Invalid argument syntax: %s", a)
		}
		if _, seen := values[name]; !seen {
			order = append(order, name)
			values[name] = []string{}
		}
		if hasValue {
			values[name] = append(values[name], value)
		}
	}
	d := newDocument()
	for _, k := range order {
		d.put(k, strings.Join(values[k], ","))
	}
	return newMapSource("commandLineArgs", d), nil
}

// listOf splits a comma-delimited property the way Boot's converters
// do: trimmed items, empty items kept; an empty value is an empty list.
func listOf(s string) []string {
	if s == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// binder reads the properties that steer the loading itself (config
// names and locations, profiles) the way Boot's bootstrap binder does:
// placeholders in the values are resolved against scope, and one that
// cannot be resolved stays as written.
type binder struct {
	scope  []*source
	strict bool // a placeholder with no value fails (the profile binder) instead of staying as written
}

func (b *binder) resolve(v string) (string, error) {
	r := &placeholderResolver{lookup: func(k string) (string, bool, error) { return rawIn(b.scope, k) }, lenient: !b.strict}
	return r.resolve(v, nil)
}

// bindList binds a List/Set<String> property under name over sources:
// the first source that has the name, as one comma-delimited value or as
// name[0], name[1], ... decides. found is true for an empty value too.
func (b *binder) bindList(sources []*source, name *propName) ([]string, bool, error) {
	for _, s := range sources {
		if v, ok := s.relaxed(name); ok {
			v, err := b.resolve(v)
			if err != nil {
				return nil, false, err
			}
			return listOf(v), true, nil
		}
		var items []string
		for i := 0; ; i++ {
			idx := &propName{elems: append(append([]element{}, name.elems...), element{text: strconv.Itoa(i), typ: typeNumericallyIndexed})}
			v, ok := s.relaxed(idx)
			if !ok {
				break
			}
			v, err := b.resolve(v)
			if err != nil {
				return nil, false, err
			}
			items = append(items, v)
		}
		if len(items) > 0 {
			return items, true, nil
		}
	}
	return nil, false, nil
}

func mustName(s string) *propName {
	n, ok := strictName(s)
	if !ok {
		panic("config: bad built-in name " + s)
	}
	return n
}

// location is one entry of spring.config.location and friends.
type location struct {
	text     string // as written, for source names
	optional bool
	classpth bool
	dir      string // directory (ends with "/") or file path, scheme removed
	isDir    bool
	wildcard bool // dir ends with "*/": every subdirectory
}

func parseLocation(text string) (*location, error) {
	loc := &location{text: text}
	rest := text
	if r, ok := strings.CutPrefix(rest, "optional:"); ok {
		loc.optional = true
		rest = r
	}
	switch {
	case strings.HasPrefix(rest, "configtree:"):
		return nil, unsupported("config trees", "the location "+text)
	case strings.HasPrefix(rest, "classpath*:"):
		return nil, unsupported("wildcard classpath locations", "the location "+text)
	case strings.HasPrefix(rest, "classpath:"):
		loc.classpth = true
		rest = rest[len("classpath:"):]
	case strings.HasPrefix(rest, "file:"):
		rest = rest[len("file:"):]
	}
	loc.isDir = strings.HasSuffix(rest, "/")
	if loc.classpth {
		rest = strings.TrimPrefix(rest, "/")
	}
	if strings.Contains(rest, "*") {
		parent, ok := strings.CutSuffix(rest, "*/")
		if !ok || strings.Contains(parent, "*") || loc.classpth {
			return nil, unsupported("wildcard config locations", "the location "+text+" (only a trailing */ of a file: directory is supported)")
		}
		loc.wildcard = true
		rest = parent
	}
	loc.dir = rest
	return loc, nil
}

// resource is one config file to read.
type resource struct {
	display string // "file [x]" or "class path resource [x]"
	path    string // for reading
	cp      bool
	ext     string
	loc     *location
}

func (r *resource) sourceName() string {
	return "Config resource '" + r.display + "' via location '" + r.loc.text + "'"
}

func (l *loader) exists(r *resource) bool {
	if r.cp {
		if l.args.Classpath == nil {
			return false
		}
		st, err := fs.Stat(l.args.Classpath, path.Clean(r.path))
		return err == nil && !st.IsDir()
	}
	st, err := os.Stat(l.fsPath(r.path))
	return err == nil && !st.IsDir()
}

func (l *loader) fsPath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(l.args.Dir, p)
}

func (l *loader) read(r *resource) ([]byte, error) {
	if r.cp {
		return fs.ReadFile(l.args.Classpath, path.Clean(r.path))
	}
	return os.ReadFile(l.fsPath(r.path))
}

func (l *loader) dirExists(loc *location, dir string) bool {
	if loc.classpth {
		if l.args.Classpath == nil {
			return false
		}
		st, err := fs.Stat(l.args.Classpath, path.Clean(dir))
		return err == nil && st.IsDir()
	}
	st, err := os.Stat(l.fsPath(dir))
	return err == nil && st.IsDir()
}

func displayOf(loc *location, p string) string {
	if loc.classpth {
		return "class path resource [" + strings.TrimPrefix(path.Clean("/"+p), "/") + "]"
	}
	return "file [" + path.Clean(p) + "]"
}

// resources lists the files a location holds for one profile tier ("" is
// the tier of files without a profile), lowest precedence first.
func (l *loader) resources(loc *location, names []string, profile string) ([]*resource, error) {
	suffix := ""
	if profile != "" {
		suffix = "-" + profile
	}
	mk := func(p, ext string) *resource {
		return &resource{display: displayOf(loc, p), path: p, cp: loc.classpth, ext: ext, loc: loc}
	}
	if !loc.isDir && !loc.wildcard {
		ext := strings.TrimPrefix(path.Ext(loc.dir), ".")
		known := false
		for _, x := range extensions {
			known = known || x == ext
		}
		if !known {
			// Boot cannot tell what a file with another extension holds: an
			// optional location of that kind finds nothing, any other fails.
			if loc.optional {
				return nil, nil
			}
			return nil, fmt.Errorf("config: Unable to load config data from '%s'", loc.text)
		}
		p := strings.TrimSuffix(loc.dir, "."+ext) + suffix + "." + ext
		r := mk(p, ext)
		if !l.exists(r) {
			if profile == "" && !loc.optional {
				return nil, fmt.Errorf("config: Config data location '%s' cannot be found", loc.text)
			}
			return nil, nil
		}
		if ext == "xml" {
			return nil, unsupported("XML properties files", r.display)
		}
		return []*resource{r}, nil
	}
	dirs := []string{loc.dir}
	if loc.wildcard {
		dirs = nil
		var subs []string
		if entries, err := os.ReadDir(l.fsPath(loc.dir)); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					subs = append(subs, e.Name())
				}
			}
		}
		sort.Strings(subs)
		for _, s := range subs {
			dirs = append(dirs, loc.dir+s+"/")
		}
	} else if profile == "" && !loc.optional && !l.dirExists(loc, loc.dir) {
		return nil, fmt.Errorf("config: Config data location '%s' cannot be found", loc.text)
	}
	var out []*resource
	for _, d := range dirs {
		for _, name := range names {
			for _, ext := range extensions {
				r := mk(d+name+suffix+"."+ext, ext)
				if !l.exists(r) {
					continue
				}
				if ext == "xml" {
					return nil, unsupported("XML properties files", r.display)
				}
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// configDoc is one document of one config file.
type configDoc struct {
	res          *resource
	index        int
	count        int // documents in the file
	src          *source
	conds        []string // spring.config.activate.on-profile, resolved; none means always active
	hasOnProfile bool     // conditional when profiles are first chosen (decided with the initial sources)
	specific     bool     // from a profile-specific file
}

func (d *configDoc) name() string {
	n := d.res.sourceName()
	if d.count > 1 {
		n += " (document #" + strconv.Itoa(d.index) + ")"
	}
	return n
}

func (l *loader) parseResource(r *resource, specific bool) ([]*configDoc, error) {
	data, err := l.read(r)
	if err != nil {
		return nil, err
	}
	var docs []*document
	switch r.ext {
	case "properties":
		docs, err = parseProperties(data)
	default:
		docs, err = parseYAML(data)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", r.display, err)
	}
	var out []*configDoc
	for i, d := range docs {
		cd := &configDoc{res: r, index: i, count: len(docs), specific: specific}
		cd.src = newMapSource(cd.name(), d)
		if hasKeyUnder(cd.src, mustName(propOnCloud)) {
			return nil, unsupported(propOnCloud, "in "+cd.name())
		}
		if err := checkLegacy(cd); err != nil {
			return nil, err
		}
		out = append(out, cd)
	}
	return out, nil
}

// checkLegacy rejects what Boot rejects in a document: the pre-2.4
// spring.profiles key, and profile selection inside a profile-specific file.
func checkLegacy(cd *configDoc) error {
	legacy := mustName(propLegacyProfiles)
	bad := []*propName{mustName(propActiveProfiles), mustName(propIncludeProfiles), mustName(propDefaultProfiles)}
	for i, k := range cd.src.doc.keys {
		n := cd.src.names[i]
		if n == nil {
			continue
		}
		if isLegacyProfilesName(n, legacy) {
			return fmt.Errorf("config: Property 'spring.profiles' imported from location '%s' is invalid and should be replaced with 'spring.config.activate.on-profile' (key %s)", cd.res.display, k)
		}
		if cd.specific {
			for _, b := range bad {
				if n.equals(b) || n.hasPrefix(b) {
					return fmt.Errorf("config: Property '%s' imported from location '%s' is invalid in a profile specific resource", b.canonical(), cd.res.display)
				}
			}
		}
	}
	return nil
}

// evaluate reads the document's on-profile expressions, resolving
// placeholders in them against scope.
func (d *configDoc) evaluate(scope []*source) error {
	b := &binder{scope: scope}
	items, _, err := b.bindList([]*source{d.src}, mustName(propOnProfile))
	if err != nil {
		return err
	}
	d.conds = nil
	for _, it := range items {
		if strings.TrimSpace(it) == "" {
			return fmt.Errorf("config: Invalid profile expression []: must contain text")
		}
		d.conds = append(d.conds, it)
	}
	return nil
}

func (d *configDoc) active(accepted func(string) bool) (bool, error) {
	if len(d.conds) == 0 {
		return true, nil
	}
	for _, part := range d.conds {
		expr, err := parseProfileExpr(strings.TrimSpace(part))
		if err != nil {
			return false, err
		}
		if expr.matches(accepted) {
			return true, nil
		}
	}
	return false, nil
}

// hasKeyUnder reports whether a document holds name or anything below it.
func hasKeyUnder(src *source, name *propName) bool {
	for _, n := range src.names {
		if n != nil && (n.equals(name) || n.hasPrefix(name)) {
			return true
		}
	}
	return false
}

// loadConfigData is Boot's ConfigDataEnvironment: read the files that
// do not depend on a profile, choose the profiles from everything that
// has been read, then read the profile-specific files. It returns the
// config file sources, highest precedence first.
func (l *loader) loadConfigData(initial []*source) ([]*source, []string, []string, error) {
	// Where to look and what to call the files come from the sources
	// that exist before any file is read.
	boot := &binder{scope: initial}
	names := []string{defaultConfigName}
	if v, ok, err := boot.bindList(initial, mustName(propConfigName)); err != nil {
		return nil, nil, nil, err
	} else if ok {
		names = v // an empty value means no file names, so no files
	}
	entries := append([]string(nil), defaultLocations...)
	if v, ok, err := boot.bindList(initial, mustName(propConfigLocation)); err != nil {
		return nil, nil, nil, err
	} else if ok {
		entries = v // an empty value means no locations at all
	}
	if v, ok, err := boot.bindList(initial, mustName(propConfigAdditonal)); err != nil {
		return nil, nil, nil, err
	} else if ok {
		entries = append(entries, v...)
	}
	var groups [][]*location
	for _, entry := range entries {
		if entry == "" {
			continue
		}
		var group []*location
		for _, t := range strings.Split(entry, ";") {
			if t == "" {
				return nil, nil, nil, fmt.Errorf("config: Unable to load config data from ''")
			}
			loc, err := parseLocation(t)
			if err != nil {
				return nil, nil, nil, err
			}
			group = append(group, loc)
		}
		groups = append(groups, group)
	}

	// Phase 1: files without a profile, lowest precedence first.
	general := make([][]*configDoc, len(groups))
	var all []*configDoc
	for i, group := range groups {
		for _, loc := range group {
			rs, err := l.resources(loc, names, "")
			if err != nil {
				return nil, nil, nil, err
			}
			for _, r := range rs {
				docs, err := l.parseResource(r, false)
				if err != nil {
					return nil, nil, nil, err
				}
				for _, d := range docs {
					if err := d.evaluate(initial); err != nil {
						return nil, nil, nil, err
					}
					d.hasOnProfile = len(d.conds) > 0
				}
				general[i] = append(general[i], docs...)
			}
		}
		all = append(all, general[i]...)
	}

	// The profiles are chosen from the sources above, the documents just
	// read (including those whose on-profile does not match yet), and
	// the default properties.
	binderSources := mergeSources(initial, all)
	// Placeholders may refer to the documents that apply whatever the profile.
	var unconditional []*configDoc
	for _, d := range all {
		if !d.hasOnProfile {
			unconditional = append(unconditional, d)
		}
	}
	scope := mergeSources(initial, unconditional)
	for _, d := range all {
		if err := d.evaluate(scope); err != nil {
			return nil, nil, nil, err
		}
	}
	active, defaults, err := chooseProfiles(binderSources, scope, all)
	if err != nil {
		return nil, nil, nil, err
	}
	accepted := active
	if len(accepted) == 0 {
		accepted = defaults
	}
	isAccepted := func(p string) bool {
		for _, a := range accepted {
			if a == p {
				return true
			}
		}
		return false
	}

	// Phase 2: per entry, the files without a profile and then those of
	// each profile in turn, all the entry's locations for one profile
	// before the next profile.
	var lowToHigh []*configDoc
	for i, group := range groups {
		lowToHigh = append(lowToHigh, general[i]...)
		for _, p := range accepted {
			for _, loc := range group {
				rs, err := l.resources(loc, names, p)
				if err != nil {
					return nil, nil, nil, err
				}
				for _, r := range rs {
					ds, err := l.parseResource(r, true)
					if err != nil {
						return nil, nil, nil, err
					}
					for _, d := range ds {
						if err := d.evaluate(scope); err != nil {
							return nil, nil, nil, err
						}
					}
					lowToHigh = append(lowToHigh, ds...)
				}
			}
		}
	}
	var sources []*source
	for i := len(lowToHigh) - 1; i >= 0; i-- {
		d := lowToHigh[i]
		ok, err := d.active(isAccepted)
		if err != nil {
			return nil, nil, nil, err
		}
		if !ok {
			continue
		}
		if importsIn(d.src) {
			return nil, nil, nil, unsupported(propConfigImport, "in "+d.name())
		}
		sources = append(sources, d.src)
	}
	return sources, active, defaults, nil
}

// mergeSources puts the documents read from config files between the
// initial sources that sit above them and those below.
func mergeSources(initial []*source, docs []*configDoc) []*source {
	var out []*source
	placed := false
	for _, s := range initial {
		if !placed && (s.name == "applicationInfo" || s.name == "defaultProperties") {
			out = append(out, docSources(docs)...)
			placed = true
		}
		out = append(out, s)
	}
	if !placed {
		out = append(out, docSources(docs)...)
	}
	return out
}

// docSources lists documents (given lowest precedence first) as sources,
// highest first.
func docSources(docs []*configDoc) []*source {
	out := make([]*source, 0, len(docs))
	for i := len(docs) - 1; i >= 0; i-- {
		out = append(out, docs[i].src)
	}
	return out
}

// chooseProfiles is Boot's Profiles: spring.profiles.active from the
// first source that sets it, preceded by every spring.profiles.include,
// expanded through spring.profiles.group.
func chooseProfiles(sources, scope []*source, docs []*configDoc) (active, defaults []string, err error) {
	b := &binder{scope: scope, strict: true}
	include := mustName(propIncludeProfiles)
	var includes []string
	byName := map[*source]*configDoc{}
	for _, d := range docs {
		byName[d.src] = d
	}
	for _, s := range sources {
		items, ok, err := b.bindList([]*source{s}, include)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		if d := byName[s]; d != nil && d.hasOnProfile {
			return nil, nil, fmt.Errorf("config: Inactive property source '%s' imported from location '%s' cannot contain property '%s'", d.name(), d.res.display, propIncludeProfiles)
		}
		includes = append(includes, items...)
	}
	if err := checkProfileNames(propIncludeProfiles, includes); err != nil {
		return nil, nil, err
	}
	act, _, err := b.bindList(sources, mustName(propActiveProfiles))
	if err != nil {
		return nil, nil, err
	}
	if err := checkProfileNames(propActiveProfiles, act); err != nil {
		return nil, nil, err
	}
	def, ok, err := b.bindList(sources, mustName(propDefaultProfiles))
	if err != nil {
		return nil, nil, err
	}
	if err := checkProfileNames(propDefaultProfiles, def); err != nil {
		return nil, nil, err
	}
	if !ok {
		def = []string{defaultProfileName} // an empty value means no default profile
	}
	groups, err := profileGroups(b, sources)
	if err != nil {
		return nil, nil, err
	}
	return expandProfiles(unique(append(includes, act...)), groups), expandProfiles(unique(def), groups), nil
}

func profileGroups(b *binder, sources []*source) (map[string][]string, error) {
	root := mustName(propProfileGroups)
	type group struct {
		key  string
		name *propName
	}
	var found []group
	seen := map[string]bool{}
	for _, s := range sources {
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
			// The group's name is what follows the prefix, minus the list
			// indexes of its members: group.prod[0] is group "prod",
			// group.c.d[0] is group "c.d" and group[a.b][0] is "a.b".
			end := len(n.elems)
			for end > len(root.elems)+1 && n.elems[end-1].typ == typeNumericallyIndexed {
				end--
			}
			gname := &propName{elems: append([]element{}, n.elems[:end]...)}
			key := gname.keyAfter(len(root.elems))
			if seen[key] {
				continue
			}
			seen[key] = true
			found = append(found, group{key, gname})
		}
	}
	groups := map[string][]string{}
	for _, g := range found {
		items, ok, err := b.bindList(sources, g.name)
		if err != nil {
			return nil, err
		}
		if ok {
			if err := checkProfileNames(propProfileGroups+"."+g.key, items); err != nil {
				return nil, err
			}
			groups[g.key] = items
		}
	}
	return groups, nil
}

// checkProfileNames rejects what Boot's profile binding rejects: a name
// with anything but letters, digits and "-_.+@" in it, which includes the
// empty name and a leading "!".
func checkProfileNames(property string, names []string) error {
	for _, n := range names {
		ok := n != ""
		for _, c := range n {
			if !(unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("-_.+@", c)) {
				ok = false
			}
		}
		if !ok {
			return fmt.Errorf("config: Invalid profile property value %q found under '%s'", n, property)
		}
	}
	return nil
}

func unique(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range items {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// expandProfiles adds the members of each profile's group right after
// it, depth first, each profile once.
func expandProfiles(profiles []string, groups map[string][]string) []string {
	stack := make([]string, 0, len(profiles))
	for i := len(profiles) - 1; i >= 0; i-- {
		stack = append(stack, profiles[i])
	}
	seen := map[string]bool{}
	var out []string
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		members := groups[cur]
		for i := len(members) - 1; i >= 0; i-- {
			stack = append(stack, members[i])
		}
	}
	return out
}
