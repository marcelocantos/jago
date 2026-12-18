// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// This file is Boot's config data locations and resources: ConfigDataLocation,
// the three registered ConfigDataLocationResolvers (config trees;
// "env:"; the standard resolver for everything else), FileHint, and how a
// resource location becomes a file or class path resource.

// cdLocation is a ConfigDataLocation.
type cdLocation struct {
	optional bool
	value    string
}

const optionalPrefix = "optional:"

// locationOf is ConfigDataLocation.of: an empty value is the EMPTY location.
func locationOf(s string) cdLocation {
	optional := strings.HasPrefix(s, optionalPrefix)
	value := s
	if optional {
		value = s[len(optionalPrefix):]
	}
	if !hasText(value) {
		return cdLocation{}
	}
	return cdLocation{optional: optional, value: value}
}

func (l cdLocation) String() string {
	if l.optional {
		return optionalPrefix + l.value
	}
	return l.value
}

func (l cdLocation) empty() bool { return l.value == "" }

// isNotEmptyLocation is ConfigDataLocation.isNotEmpty of the location a
// string converts to.
func isNotEmptyLocation(s string) bool { return !locationOf(s).empty() }

// split is ConfigDataLocation.split(";"): each part converted on its own,
// from the text with its "optional:" prefix (so the prefix belongs to the
// first part only).
func (l cdLocation) split() []cdLocation {
	parts := delimitedList(l.String(), ";")
	out := make([]cdLocation, len(parts))
	for i, p := range parts {
		out[i] = locationOf(p)
	}
	return out
}

// cdResource is a ConfigDataResource: a StandardConfigDataResource (a file
// or class path resource, or an empty directory) or a
// SystemEnvironmentConfigDataResource or ConfigTreeConfigDataResource.
type cdResource struct {
	env      bool
	tree     bool
	variable string // env: the variable
	loader   string // "properties" or "yaml"
	encoding string // a FileHint encoding, canonical name; "" for none

	// optional is ConfigDataResource.isOptional: the location the resource
	// came from (for a standard resource, the part of a ";" group) has the
	// "optional:" prefix.
	optional bool

	ref       *stdReference
	classpath bool
	path      string // class path resource path, or the file's path as java.io.File prints it
	emptyDir  bool
}

// isOptional is ConfigDataResource.isOptional.
func (r *cdResource) isOptional() bool {
	if r.env || r.tree {
		return r.optional
	}
	return r.ref != nil && r.ref.loc.optional
}

func (r *cdResource) String() string {
	switch {
	case r.env:
		name := "PropertiesPropertySourceLoader"
		if r.loader == "yaml" {
			name = "YamlPropertySourceLoader"
		}
		return "system environment variable [" + r.variable + "] content loaded using " + name
	case r.classpath:
		return "class path resource [" + r.path + "]"
	case r.tree:
		return "config tree [" + r.path + "]"
	}
	return "file [" + r.path + "]"
}

// key is the resource's identity (equals) for the importer's set of
// loaded resources.
func (r *cdResource) key(dir string) string {
	switch {
	case r.env:
		return "env\x00" + r.loader + "\x00" + r.variable
	case r.classpath:
		return "cp\x00" + boolKey(r.emptyDir) + r.path
	case r.tree:
		return "tree\x00" + r.path
	}
	abs := r.path
	if !strings.HasPrefix(abs, "/") {
		abs = javaFilePath(dir + "/" + abs)
	}
	return "file\x00" + boolKey(r.emptyDir) + abs
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// stdReference is a StandardConfigDataReference.
type stdReference struct {
	loc              cdLocation
	resourceLocation string
	directory        string
	hasDirectory     bool
	profile          string
	hasProfile       bool
	loader           string
	encoding         string
}

func (r *stdReference) skippable() bool {
	return r.loc.optional || r.hasDirectory || r.hasProfile
}

func newReference(loc cdLocation, directory string, hasDir bool, root, profile string, hasProfile bool, ext, loader, encoding string) *stdReference {
	suffix := ""
	if hasText(profile) {
		suffix = "-" + profile
	}
	rl := root + suffix
	if ext != "" {
		rl += "." + ext
	}
	return &stdReference{loc: loc, resourceLocation: rl, directory: directory, hasDirectory: hasDir,
		profile: profile, hasProfile: hasProfile, loader: loader, encoding: encoding}
}

// propertySourceLoaders are the registered PropertySourceLoaders and their
// extensions, in spring.factories order.
var propertySourceLoaders = []struct {
	name string
	exts []string
}{
	{"properties", []string{"properties", "xml"}},
	{"yaml", []string{"yml", "yaml"}},
}

// notFoundError is a ConfigDataNotFoundException: the importer ignores it
// for an optional location or when spring.config.on-not-found is ignore.
type notFoundError struct{ msg string }

func (e *notFoundError) Error() string { return "config: " + e.msg }

// resolution is a ConfigDataResolutionResult.
type resolution struct {
	loc             cdLocation
	res             *cdResource
	profileSpecific bool
}

// resolve is ConfigDataLocationResolvers.resolve: the location's resources,
// and with profiles those of each profile after them. parent is the
// resource of the document that declares the location (nil for an initial
// location): a relative location is resolved against it.
func (l *loader) resolve(loc cdLocation, parent *cdResource, profiles []string, hasProfiles bool) ([]resolution, error) {
	var res, specific []*cdResource
	var err error
	switch {
	case strings.HasPrefix(loc.value, configTreePrefix):
		res, err = l.resolveTree(loc)
		if err != nil {
			return nil, err
		}
	case strings.HasPrefix(loc.value, "env:"):
		res, err = l.resolveEnv(loc)
		if err != nil {
			return nil, err
		}
	default:
		res, err = l.resolveStandard(loc, parent, "", false)
		if err != nil {
			return nil, err
		}
		if hasProfiles {
			specific, err = l.resolveStandardProfiles(loc, parent, profiles)
			if err != nil {
				return nil, err
			}
		}
	}
	var out []resolution
	for _, r := range res {
		out = append(out, resolution{loc: loc, res: r})
	}
	for _, r := range specific {
		out = append(out, resolution{loc: loc, res: r, profileSpecific: true})
	}
	return out, nil
}

// --- the "env:" resolver ---

func (l *loader) resolveEnv(loc cdLocation) ([]*cdResource, error) {
	value := strings.TrimPrefix(loc.value, "env:")
	hint := fileHintOf(value)
	variable := removeFileHint(value)
	ext := hint.extension()
	if ext == "" {
		ext = ".properties"
	}
	loader := loaderFor(strings.TrimPrefix(ext, "."))
	if loader == "" {
		return nil, errorf("File extension '%s' is not known to any PropertySourceLoader", strings.TrimPrefix(ext, "."))
	}
	encoding, err := hint.charset()
	if err != nil {
		return nil, err
	}
	if _, ok := l.environ[variable]; ok {
		return []*cdResource{{env: true, variable: variable, loader: loader, encoding: encoding, optional: loc.optional}}, nil
	}
	if loc.optional {
		return nil, nil
	}
	return nil, &notFoundError{"Environment variable '" + variable + "' is not set"}
}

func loaderFor(ext string) string {
	for _, psl := range propertySourceLoaders {
		for _, e := range psl.exts {
			if strings.EqualFold(e, ext) {
				return psl.name
			}
		}
	}
	return ""
}

// --- FileHint ---

type fileHint struct{ attrs map[string]string }

func fileHintStart(v []rune) int {
	start, depth := -1, 0
	for i := len(v) - 1; i >= 0; i-- {
		c := v[i]
		switch {
		case c == ']':
			depth++
		case c == '[' && depth > 0:
			depth--
			if depth == 0 {
				start = i
			}
		case depth == 0:
			return start
		}
	}
	return start
}

func fileHintOf(value string) fileHint {
	v := []rune(value)
	start := fileHintStart(v)
	if start == -1 {
		return fileHint{}
	}
	var collected []string
	var buf []rune
	brackets := 0
	for _, c := range v[start:] {
		switch {
		case c == '[':
			if brackets > 0 {
				buf = append(buf, c)
			}
			brackets++
		case c == ']':
			brackets--
			if brackets > 0 {
				buf = append(buf, c)
			} else if brackets == 0 && len(buf) > 0 {
				collected = append(collected, string(buf))
				buf = nil
			}
		case brackets > 0:
			buf = append(buf, c)
		}
	}
	h := fileHint{attrs: map[string]string{}}
	for _, entry := range collected {
		cleaned := javaTrim(entry)
		if cleaned == "" {
			continue
		}
		if k, val, ok := strings.Cut(cleaned, "="); ok {
			h.attrs[javaTrim(k)] = javaTrim(val)
		} else {
			h.attrs["extension"] = cleaned
		}
	}
	return h
}

func removeFileHint(value string) string {
	v := []rune(value)
	if start := fileHintStart(v); start != -1 {
		return string(v[:start])
	}
	return value
}

func (h fileHint) extension() string {
	e := h.attrs["extension"]
	if !strings.HasPrefix(e, ".") {
		return ""
	}
	return e
}

// charset is getEncodingAsCharset, for the charsets this package reads.
func (h fileHint) charset() (string, error) {
	enc, ok := h.attrs["encoding"]
	if !ok {
		return "", nil
	}
	switch strings.ToUpper(enc) {
	case "UTF-8", "UTF8", "UNICODE-1-1-UTF-8":
		return "UTF-8", nil
	case "ISO-8859-1", "ISO8859_1", "ISO_8859_1", "ISO8859-1", "ISO_8859-1", "LATIN1", "L1", "8859_1", "CP819", "IBM819", "IBM-819", "819", "CSISOLATIN1", "ISO-IR-100", "ISO_8859-1:1987":
		return "ISO-8859-1", nil
	case "US-ASCII", "ASCII", "US", "646", "ISO646-US", "ASCII7", "DEFAULT", "CP367", "IBM367", "CSASCII", "ISO-IR-6", "ANSI_X3.4-1968", "ANSI_X3.4-1986", "ISO_646.IRV:1991":
		return "US-ASCII", nil
	}
	return "", unsupported("file hint encodings", "the encoding "+enc+" (UTF-8, ISO-8859-1 and US-ASCII are read)")
}

// --- the standard resolver ---

// urlPrefix is StandardConfigDataLocationResolver.URL_PREFIX; a location
// that starts with a "/" or matches it is a fixed path.
var urlPrefix = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9*]*?:)(.*$)`)

// resourceLocationOf is StandardConfigDataLocationResolver.getResourceLocation:
// a location that is neither absolute nor has a scheme is relative to the
// directory of the parent's resource location (the reference's location, so
// "classpath:/application.properties" for a packaged file and
// "file:./config/application.properties" for one in ./config); with no
// parent, or a parent that is not a standard resource, it is used as
// written.
func resourceLocationOf(loc cdLocation, parent *cdResource) string {
	v := strings.TrimPrefix(loc.value, "resource:")
	if strings.HasPrefix(v, "/") || urlPrefix.MatchString(v) {
		return v
	}
	if parent != nil && parent.ref != nil {
		pl := parent.ref.resourceLocation
		return pl[:strings.LastIndex(pl, "/")+1] + v
	}
	return v
}

func isDirectoryLocation(s string) bool { return strings.HasSuffix(s, "/") }

func (l *loader) resolveStandard(loc cdLocation, parent *cdResource, profile string, hasProfile bool) ([]*cdResource, error) {
	var refs []*stdReference
	seen := map[string]bool{}
	for _, part := range loc.split() {
		rl := resourceLocationOf(part, parent)
		var partRefs []*stdReference
		var err error
		if isDirectoryLocation(rl) {
			partRefs = l.directoryReferences(part, rl, profile, hasProfile)
		} else {
			partRefs, err = fileReferences(part, rl, profile, hasProfile)
			if err != nil {
				return nil, errorf("Unable to load config data from '%s': %w", part, err)
			}
		}
		for _, r := range partRefs {
			if !seen[r.resourceLocation] {
				seen[r.resourceLocation] = true
				refs = append(refs, r)
			}
		}
	}
	return l.resolveReferences(refs)
}

func (l *loader) resolveStandardProfiles(loc cdLocation, parent *cdResource, profiles []string) ([]*cdResource, error) {
	var refs []*stdReference
	seen := map[string]bool{}
	parts := loc.split()
	for _, p := range profiles {
		for _, part := range parts {
			rl := resourceLocationOf(part, parent)
			var partRefs []*stdReference
			var err error
			if isDirectoryLocation(rl) {
				partRefs = l.directoryReferences(part, rl, p, true)
			} else {
				partRefs, err = fileReferences(part, rl, p, true)
				if err != nil {
					return nil, errorf("Unable to load config data from '%s': %w", part, err)
				}
			}
			for _, r := range partRefs {
				if !seen[r.resourceLocation] {
					seen[r.resourceLocation] = true
					refs = append(refs, r)
				}
			}
		}
	}
	return l.resolveReferences(refs)
}

// directoryReferences is getReferencesForDirectory: for each config name,
// the extensions of each loader, later ones first.
func (l *loader) directoryReferences(loc cdLocation, dir, profile string, hasProfile bool) []*stdReference {
	var out []*stdReference
	seen := map[string]bool{}
	for _, name := range l.configNames {
		var forName []*stdReference
		for _, psl := range propertySourceLoaders {
			for _, ext := range psl.exts {
				r := newReference(loc, dir, true, dir+name, profile, hasProfile, ext, psl.name, "")
				dup := false
				for _, o := range forName {
					dup = dup || o.resourceLocation == r.resourceLocation
				}
				if !dup {
					forName = append([]*stdReference{r}, forName...)
				}
			}
		}
		for _, r := range forName {
			if !seen[r.resourceLocation] {
				seen[r.resourceLocation] = true
				out = append(out, r)
			}
		}
	}
	return out
}

// fileReferences is getReferencesForFile.
func fileReferences(loc cdLocation, file, profile string, hasProfile bool) ([]*stdReference, error) {
	hint := fileHintOf(file)
	file = removeFileHint(file)
	hintExt := hint.extension()
	if hintExt != "" {
		file += hintExt
	}
	encoding, err := hint.charset()
	if err != nil {
		return nil, err
	}
	rf := []rune(file)
	for _, psl := range propertySourceLoaders {
		for _, ext := range psl.exts {
			if len(rf) >= len(ext) && strings.EqualFold(string(rf[len(rf)-len(ext):]), ext) {
				cut := len(rf) - len(ext) - 1
				if cut < 0 {
					// Java's substring(0, -1) throws.
					return nil, errorf("begin 0, end -1, length %d", len(rf))
				}
				root := string(rf[:cut])
				e := ext
				if hintExt != "" {
					e = ""
				}
				return []*stdReference{newReference(loc, "", false, root, profile, hasProfile, e, psl.name, encoding)}, nil
			}
		}
	}
	if loc.optional {
		return nil, nil
	}
	return nil, errorf("File extension is not known to any PropertySourceLoader. If the location is meant to reference a directory, it must end in '/' or File.separator")
}

func (l *loader) resolveReferences(refs []*stdReference) ([]*cdResource, error) {
	var out []*cdResource
	for _, r := range refs {
		rs, err := l.resolveReference(r)
		if err != nil {
			return nil, err
		}
		out = append(out, rs...)
	}
	if len(out) > 0 {
		return out, nil
	}
	seen := map[string]bool{}
	for _, r := range refs {
		if !r.hasDirectory {
			continue
		}
		rs, err := l.emptyDirectories(r)
		if err != nil {
			return nil, err
		}
		for _, e := range rs {
			if k := e.key(l.dir); !seen[k] {
				seen[k] = true
				out = append(out, e)
			}
		}
	}
	return out, nil
}

func (l *loader) resolveReference(r *stdReference) ([]*cdResource, error) {
	if !strings.Contains(r.resourceLocation, "*") {
		res, err := l.resource(r.resourceLocation)
		if err != nil {
			return nil, err
		}
		res.ref, res.loader, res.encoding = r, r.loader, r.encoding
		if !l.exists(res) && r.skippable() {
			return nil, nil
		}
		return []*cdResource{res}, nil
	}
	files, err := l.patternResources(r.resourceLocation, false)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		f.ref, f.loader, f.encoding = r, r.loader, r.encoding
	}
	return files, nil
}

func (l *loader) emptyDirectories(r *stdReference) ([]*cdResource, error) {
	if !strings.Contains(r.resourceLocation, "*") {
		res, err := l.resource(r.directory)
		if err != nil {
			return nil, err
		}
		if res.classpath || !l.exists(res) {
			return nil, nil
		}
		res.ref, res.emptyDir = r, true
		return []*cdResource{res}, nil
	}
	dirs, err := l.patternResources(r.directory, true)
	if err != nil {
		return nil, err
	}
	if !r.loc.optional && len(dirs) == 0 {
		return nil, &notFoundError{"Config data location '" + r.loc.String() + "' contains no subdirectories"}
	}
	for _, d := range dirs {
		d.ref, d.emptyDir = r, true
	}
	return dirs, nil
}

// --- resources ---

var urlScheme = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*):`)

var javaURLSchemes = map[string]bool{"http": true, "https": true, "ftp": true, "jar": true, "jrt": true, "mailto": true, "jmod": true}

// resource is LocationResourceLoader.getResource: a class path resource
// for "classpath:", otherwise a file (any other scheme Java has no URL
// handler for is part of the file name).
func (l *loader) resource(location string) (*cdResource, error) {
	location = cleanPath(location)
	if p, ok := strings.CutPrefix(location, "classpath:"); ok {
		p = cleanPath(p)
		p = strings.TrimPrefix(p, "/")
		return &cdResource{classpath: true, path: p}, nil
	}
	rest := location
	fileScheme := false
	if m := urlScheme.FindStringSubmatch(location); m != nil {
		scheme := strings.ToLower(m[1])
		switch {
		case scheme == "file":
			rest = location[len(m[0]):]
			fileScheme = true
		case javaURLSchemes[scheme]:
			return nil, unsupported("URL config locations", "the location "+location)
		}
	}
	// The resource is the file: URL of the location; when that is not a
	// valid URI, Boot takes the URL's file part as the path, as written.
	_ = fileScheme
	for _, c := range rest {
		if c < ' ' || c == 0x7f || strings.ContainsRune("\"<>^`{|}[]", c) || (c > 0x7f && (unicode.IsSpace(c) || unicode.IsControl(c))) {
			if strings.ContainsAny(rest, "#?") {
				return nil, unsupported("file locations with URL syntax", "the location "+location+" (a query or a fragment)")
			}
			return &cdResource{path: javaFilePath(rest)}, nil
		}
	}
	if strings.ContainsAny(rest, "%#?") {
		return nil, unsupported("file locations with URL syntax", "the location "+location+" (percent escapes, a query or a fragment)")
	}
	if strings.HasPrefix(rest, "//") && !strings.HasPrefix(rest, "///") {
		return nil, unsupported("file locations with URL syntax", "the location "+location+" names a host")
	}
	if rest == "" {
		return nil, unsupported("file locations with URL syntax", "an empty file location")
	}
	return &cdResource{path: javaFilePath(rest)}, nil
}

// javaFilePath is java.io.File's normal form of a path: repeated slashes
// collapsed, a trailing slash removed.
func javaFilePath(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}

func (l *loader) fsPath(p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return l.dir + "/" + p
}

// exists is Resource.exists: a class path resource is a file in the class
// path; a file resource is anything at that path, a directory included.
func (l *loader) exists(r *cdResource) bool {
	if r.classpath {
		if l.classpath == nil || !fs.ValidPath(r.path) {
			return false
		}
		st, err := fs.Stat(l.classpath, r.path)
		if r.emptyDir {
			return err == nil && st.IsDir()
		}
		return err == nil
	}
	_, err := os.Stat(l.fsPath(r.path))
	return err == nil
}

func (l *loader) read(r *cdResource) ([]byte, error) {
	if r.env {
		return []byte(l.environ[r.variable]), nil
	}
	var st fs.FileInfo
	var err error
	if r.classpath {
		st, err = fs.Stat(l.classpath, r.path)
	} else {
		st, err = os.Stat(l.fsPath(r.path))
	}
	if err == nil && st.IsDir() {
		return nil, unsupported("directories read as config files", r.String()+" is a directory (Boot reads its listing as the file's content)")
	}
	if r.classpath {
		return fs.ReadFile(l.classpath, r.path)
	}
	l.readFile(l.fsPath(r.path))
	return os.ReadFile(l.fsPath(r.path))
}

// patternResources is LocationResourceLoader.getResources for a location
// with "*/": the visible subdirectories of the parent (or the files of
// that name in each of them), sorted by path.
func (l *loader) patternResources(location string, directories bool) ([]*cdResource, error) {
	if strings.HasPrefix(location, "classpath*:") {
		return nil, errorf("Location '%s' cannot use classpath wildcards", location)
	}
	if strings.Count(location, "*") != 1 {
		return nil, errorf("Location '%s' cannot contain multiple wildcards", location)
	}
	dirPath := location
	if !directories {
		dirPath = location[:strings.LastIndex(location, "/")+1]
	}
	if !strings.HasSuffix(dirPath, "*/") {
		return nil, errorf("Location '%s' must end with '*/'", location)
	}
	parentLoc := location[:strings.Index(location, "*/")]
	fileName := location[strings.LastIndex(location, "/")+1:]
	parent, err := l.resource(parentLoc)
	if err != nil {
		return nil, err
	}
	if parent.classpath {
		return nil, unsupported("wildcard class path locations", "the location "+location)
	}
	st, err := os.Stat(l.fsPath(parent.path))
	if err != nil || !st.IsDir() {
		return nil, nil
	}
	entries, err := os.ReadDir(l.fsPath(parent.path))
	if err != nil {
		return nil, nil
	}
	var subdirs []string
	for _, e := range entries {
		info, err := os.Stat(l.fsPath(path.Join(parent.path, e.Name())))
		if err == nil && info.IsDir() && !strings.HasPrefix(e.Name(), "..") {
			subdirs = append(subdirs, parent.path+"/"+e.Name())
		}
	}
	sort.Strings(subdirs) // File.getAbsolutePath order: one parent, so the names
	var out []*cdResource
	for _, d := range subdirs {
		if directories {
			out = append(out, &cdResource{path: d})
			continue
		}
		if _, err := os.Stat(l.fsPath(d + "/" + fileName)); err == nil {
			out = append(out, &cdResource{path: d + "/" + fileName})
		}
	}
	return out, nil
}
