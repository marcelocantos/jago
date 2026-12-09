// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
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

// defaultLocations are Boot's default config locations, lowest
// precedence first.
var defaultLocations = []string{
	"optional:classpath:/",
	"optional:classpath:/config/",
	"optional:file:./",
	"optional:file:./config/",
	"optional:file:./config/*/",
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

func checkInitialImport(sources []*source) error {
	n, _ := strictName(propConfigImport)
	for _, s := range sources {
		if _, ok := s.relaxed(n); ok {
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
// do: trimmed items, empty items dropped.
func listOf(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// bindList binds a List/Set<String> property under name over sources:
// the first source that has the name, as one comma-delimited value or as
// name[0], name[1], ... decides.
func bindList(sources []*source, name *propName) ([]string, bool) {
	for _, s := range sources {
		if v, ok := s.relaxed(name); ok {
			return listOf(v), true
		}
		var items []string
		for i := 0; ; i++ {
			idx := &propName{elems: append(append([]element{}, name.elems...), element{text: strconv.Itoa(i), typ: typeNumericallyIndexed})}
			v, ok := s.relaxed(idx)
			if !ok {
				break
			}
			items = append(items, strings.TrimSpace(v))
		}
		if len(items) > 0 {
			return items, true
		}
	}
	return nil, false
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
	case strings.Contains(rest, ":") && !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "."):
		// Any other scheme (optional:foo:bar, vault:, ...) is a config data importer.
		if i := strings.Index(rest, ":"); i > 0 && !strings.Contains(rest[:i], "/") {
			return nil, unsupported("config data location scheme", "the location "+text)
		}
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
			r := mk(loc.dir, ext)
			if profile == "" && l.exists(r) {
				return nil, unsupported("config files with an unknown extension", "the location "+loc.text)
			}
			if profile == "" && !loc.optional {
				return nil, fmt.Errorf("config: Config data location '%s' cannot be found", loc.text)
			}
			return nil, nil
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
	onProfile    string
	hasOnProfile bool
	specific     bool // from a profile-specific file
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
		if v, ok := cd.src.relaxed(mustName(propOnProfile)); ok {
			cd.onProfile, cd.hasOnProfile = v, true
		}
		if _, ok := cd.src.relaxed(mustName(propOnCloud)); ok {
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
	bad := []*propName{mustName(propActiveProfiles), mustName(propIncludeProfiles)}
	for i, k := range cd.src.doc.keys {
		n := cd.src.names[i]
		if n == nil {
			continue
		}
		if n.equals(legacy) || (n.hasPrefix(legacy) && len(n.elems) == len(legacy.elems)+1 && n.elems[len(n.elems)-1].typ.indexed()) {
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

func (d *configDoc) active(accepted func(string) bool) (bool, error) {
	if !d.hasOnProfile {
		return true, nil
	}
	for _, part := range strings.Split(d.onProfile, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		expr, err := parseProfileExpr(part)
		if err != nil {
			return false, err
		}
		if expr.matches(accepted) {
			return true, nil
		}
	}
	return false, nil
}

// loadConfigData is Boot's ConfigDataEnvironment: read the files that
// do not depend on a profile, choose the profiles from everything that
// has been read, then read the profile-specific files. It returns the
// config file sources, highest precedence first.
func (l *loader) loadConfigData(initial []*source) ([]*source, []string, []string, error) {
	// Where to look and what to call the files come from the sources
	// that exist before any file is read.
	names := []string{defaultConfigName}
	if v, ok := bindList(initial, mustName(propConfigName)); ok && len(v) > 0 {
		names = v
	}
	locTexts := append([]string(nil), defaultLocations...)
	if v, ok := bindList(initial, mustName(propConfigLocation)); ok && len(v) > 0 {
		locTexts = splitLocations(v)
	}
	if v, ok := bindList(initial, mustName(propConfigAdditonal)); ok {
		locTexts = append(locTexts, splitLocations(v)...)
	}
	var locs []*location
	for _, t := range locTexts {
		loc, err := parseLocation(t)
		if err != nil {
			return nil, nil, nil, err
		}
		locs = append(locs, loc)
	}

	// Phase 1: files without a profile, lowest precedence first.
	general := make([][]*configDoc, len(locs))
	var all []*configDoc
	for i, loc := range locs {
		rs, err := l.resources(loc, names, "")
		if err != nil {
			return nil, nil, nil, err
		}
		for _, r := range rs {
			docs, err := l.parseResource(r, false)
			if err != nil {
				return nil, nil, nil, err
			}
			general[i] = append(general[i], docs...)
		}
		all = append(all, general[i]...)
	}

	// The profiles are chosen from the sources above, the documents just
	// read (including those whose on-profile does not match yet), and
	// the default properties.
	binderSources := mergeSources(initial, all)
	active, defaults, err := chooseProfiles(binderSources, all)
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

	// Phase 2: per location, the general files and then each profile's.
	var lowToHigh []*configDoc
	for i, loc := range locs {
		tiers := [][]*configDoc{general[i]}
		if loc.wildcard {
			// Boot lists the profile-specific files of every subdirectory
			// after the general files of every subdirectory.
			_ = loc
		}
		for _, p := range accepted {
			rs, err := l.resources(loc, names, p)
			if err != nil {
				return nil, nil, nil, err
			}
			var docs []*configDoc
			for _, r := range rs {
				ds, err := l.parseResource(r, true)
				if err != nil {
					return nil, nil, nil, err
				}
				docs = append(docs, ds...)
			}
			tiers = append(tiers, docs)
		}
		for _, t := range tiers {
			lowToHigh = append(lowToHigh, t...)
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
		if _, has := d.src.relaxed(mustName(propConfigImport)); has {
			return nil, nil, nil, unsupported(propConfigImport, "in "+d.name())
		}
		sources = append(sources, d.src)
	}
	return sources, active, defaults, nil
}

func splitLocations(items []string) []string {
	var out []string
	for _, it := range items {
		for _, p := range strings.Split(it, ";") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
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
func chooseProfiles(sources []*source, docs []*configDoc) (active, defaults []string, err error) {
	include := mustName(propIncludeProfiles)
	var includes []string
	byName := map[*source]*configDoc{}
	for _, d := range docs {
		byName[d.src] = d
	}
	for _, s := range sources {
		items, ok := bindList([]*source{s}, include)
		if !ok {
			continue
		}
		if d := byName[s]; d != nil && d.hasOnProfile {
			return nil, nil, fmt.Errorf("config: Inactive property source '%s' imported from location '%s' cannot contain property '%s'", d.name(), d.res.display, propIncludeProfiles)
		}
		includes = append(includes, items...)
	}
	act, _ := bindList(sources, mustName(propActiveProfiles))
	def, ok := bindList(sources, mustName(propDefaultProfiles))
	if !ok || len(def) == 0 {
		def = []string{defaultProfileName}
	}
	groups := profileGroups(sources)
	return expandProfiles(unique(append(includes, act...)), groups), expandProfiles(unique(def), groups), nil
}

func profileGroups(sources []*source) map[string][]string {
	root := mustName(propProfileGroups)
	keys := map[string]bool{}
	for _, s := range sources {
		var names []*propName
		switch s.kind {
		case kindMap:
			names = s.names
		case kindEnv:
			names = s.envNames
		}
		for _, n := range names {
			if n != nil && n.hasPrefix(root) {
				keys[n.original(len(root.elems))] = true
			}
		}
	}
	groups := map[string][]string{}
	for k := range keys {
		name := &propName{elems: append(append([]element{}, root.elems...), element{text: k, typ: typeUniform})}
		if items, ok := bindList(sources, name); ok {
			groups[k] = items
		}
	}
	return groups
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

var _ = errors.New
