// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package appjar loads a built application: its own classes, the
// classes of every dependency jar, and its packaged resources.
package appjar

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
)

// OriginApp is the Origin of the application's own classes.
const OriginApp = "app"

// Entry is one class with where it came from.
type Entry struct {
	Class  *classfile.Class
	Origin string // OriginApp or the dependency jar's file name
	// Module is the dependency jar a class of one of the project's own
	// modules came from (see AdoptModules); empty otherwise.
	Module string
	Raw    []byte // the class file as packaged
	// VersionDir is the directory under META-INF/versions the class
	// came from when its jar has no unversioned copy; empty otherwise.
	VersionDir string
	// Resource is the archive path of a class file that is not named
	// *.class (a loader of the application's own may define it);
	// empty for an ordinary class file.
	Resource string
}

// Variant is another body of a class besides the one in App.Classes.
// Every other body the archive holds under the same name is one: a
// copy under META-INF/versions of a multi-release jar, another entry
// of the same name in the same jar, and the copy in any other jar.
// Which body a JVM loads depends on the runtime's version, on the
// loader and on the order it gives the class path; four rounds of
// review each found a case where choosing one was wrong, so a caller
// that must not miss code reads AllBodies (the first body met, then every
// other). Only ClassIssue says when the first body is
// proven to be the one that loads: an ordinary class-path copy in
// another jar is shadowed by it, as the JVM resolves it.
type Variant struct {
	Class *classfile.Class
	// Origin is set for an ordinary class-path entry in a dependency jar.
	Origin string
	// Label says what the variant is, for a report.
	Label string
	Raw   []byte
}

// App is a loaded application.
type App struct {
	// Classes is keyed by internal name. When a name occurs more than
	// once the first in class-path order wins, as the JVM resolves it.
	Classes map[string]*Entry
	// Jars are the dependency jar file names in class-path order.
	Jars []string
	// classPathIndex is the position of each jar named by the archive's
	// BOOT-INF/classpath.idx, by file name. Only a jar in the index has an
	// order the Boot launcher states; nil when the archive has no index.
	classPathIndex map[string]int
	// nested are the jars loaded from inside a Boot archive, by file name.
	nested map[string]bool
	// Resources are the application's own non-class files by path.
	Resources map[string][]byte
	// DuplicateConfiguration lists packaged configuration resource paths
	// with multiple application entries.
	DuplicateConfiguration []string
	// LibMeta holds the files under META-INF/ of each dependency jar
	// that Spring reads at the definition phase (spring.factories,
	// META-INF/spring/*, configuration metadata), by path, in
	// class-path order.
	LibMeta map[string][]LibFile
	// LibResources records which non-class paths exist in dependency
	// jars (for resource conditions), without their content.
	LibResources map[string]bool
	// LibDirectories are explicit archive entries visible to class-path scanners.
	LibDirectories map[string]map[string]bool
	// Skipped lists class files that could not be parsed, with the error.
	Skipped []string
	// Duplicates lists application class files that name a class
	// already loaded from an earlier entry; the earlier one is used.
	Duplicates []string
	// ModuleInfo is set when the application has a module-info class,
	// which is not loaded as a class.
	ModuleInfo bool
	// ModuleDescriptor is the application's parsed module-info class,
	// nil when it has none. It is not in Classes: it is no class of
	// the application's code, but it carries annotations.
	ModuleDescriptor *classfile.Class
	// variants are the alternative bodies of classes, by internal
	// name, in the order found. They are private: whether a class has one
	// definition is ClassIssue's answer, and a caller that must not miss
	// code a JVM can run (the sweep) reads AllBodies.
	variants map[string][]*Variant
	// Modules are the dependency jars adopted as the project's own
	// modules (see AdoptModules), sorted.
	Modules []string
}

// LibFile is one metadata file from a dependency jar.
type LibFile struct {
	Jar  string
	Data []byte
}

// LoadArchive loads an archive from the bytes already read by the caller.
func LoadArchive(data []byte) (*App, error) {
	app := newApp()
	if err := app.loadJar(data, OriginApp); err != nil {
		return nil, err
	}
	sort.Strings(app.Skipped)
	return app, nil
}

func newApp() *App {
	return &App{Classes: map[string]*Entry{}, Resources: map[string][]byte{}, LibMeta: map[string][]LibFile{}, LibResources: map[string]bool{}, LibDirectories: map[string]map[string]bool{}, variants: map[string][]*Variant{}}
}

// Clone is a copy of the application that can be changed (AdoptModules,
// AdoptClasses, AddVariant) without changing this one. The parsed class
// files, resource bytes and raw class bytes are shared: nothing changes
// them after loading. Loading a large archive is most of what a test
// that builds the same application many times costs, and a test that
// keeps the loaded application and clones it per build pays it once.
func (app *App) Clone() *App {
	c := *app
	c.Classes = make(map[string]*Entry, len(app.Classes))
	for k, e := range app.Classes {
		ce := *e
		c.Classes[k] = &ce
	}
	c.Jars = append([]string(nil), app.Jars...)
	if app.classPathIndex != nil {
		c.classPathIndex = make(map[string]int, len(app.classPathIndex))
		for k, v := range app.classPathIndex {
			c.classPathIndex[k] = v
		}
	}
	if app.nested != nil {
		c.nested = make(map[string]bool, len(app.nested))
		for k, v := range app.nested {
			c.nested[k] = v
		}
	}
	c.Resources = make(map[string][]byte, len(app.Resources))
	for k, v := range app.Resources {
		c.Resources[k] = v
	}
	c.DuplicateConfiguration = append([]string(nil), app.DuplicateConfiguration...)
	c.LibMeta = make(map[string][]LibFile, len(app.LibMeta))
	for k, v := range app.LibMeta {
		c.LibMeta[k] = append([]LibFile(nil), v...)
	}
	c.LibResources = make(map[string]bool, len(app.LibResources))
	for k, v := range app.LibResources {
		c.LibResources[k] = v
	}
	c.LibDirectories = make(map[string]map[string]bool, len(app.LibDirectories))
	for k, v := range app.LibDirectories {
		d := make(map[string]bool, len(v))
		for n, b := range v {
			d[n] = b
		}
		c.LibDirectories[k] = d
	}
	c.Skipped = append([]string(nil), app.Skipped...)
	c.Duplicates = append([]string(nil), app.Duplicates...)
	c.Modules = append([]string(nil), app.Modules...)
	c.variants = make(map[string][]*Variant, len(app.variants))
	for k, vs := range app.variants {
		out := make([]*Variant, len(vs))
		for i, v := range vs {
			cv := *v
			out[i] = &cv
		}
		c.variants[k] = out
	}
	return &c
}

// Load reads a Spring Boot executable jar (BOOT-INF layout), a plain
// jar, or a directory of classes. extraJars are added to the class path
// after the application's own entries, in the order given.
func Load(path string, extraJars []string) (*App, error) {
	app := newApp()
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(path, p)
			app.add(filepath.ToSlash(rel), data, OriginApp)
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := app.loadJar(data, OriginApp); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	for _, j := range extraJars {
		data, err := os.ReadFile(j)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(j)
		app.Jars = append(app.Jars, name)
		if err := app.loadJar(data, name); err != nil {
			return nil, fmt.Errorf("%s: %w", j, err)
		}
	}
	sort.Strings(app.Skipped)
	return app, nil
}

func (app *App) loadJar(data []byte, origin string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	// Boot layout: classes first, then libraries in the order of
	// BOOT-INF/classpath.idx when present, else in archive order.
	var nested []*zip.File
	boot := false
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "BOOT-INF/") || strings.HasPrefix(f.Name, "WEB-INF/classes/") {
			boot = true
			break
		}
	}
	// A multi-release jar says so in its manifest; without the
	// attribute the JVM ignores META-INF/versions. The versioned copies
	// of a Boot archive's own BOOT-INF/classes are not read by Boot's
	// launcher, so only dependency and plain jars are treated here.
	multiRelease := false
	for _, f := range zr.File {
		if f.Name == "META-INF/MANIFEST.MF" {
			b, err := readZip(f)
			if err != nil {
				return err
			}
			multiRelease = manifestMultiRelease(b)
			break
		}
	}
	type versioned struct {
		version int // the directory name as a number, -1 when it is not one
		dir     string
		data    []byte
		path    string
	}
	var versions []versioned
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			if origin != OriginApp {
				if app.LibDirectories[origin] == nil {
					app.LibDirectories[origin] = map[string]bool{}
				}
				app.LibDirectories[origin][strings.TrimSuffix(f.Name, "/")] = true
			}
			continue
		}
		name := f.Name
		if rest, ok := strings.CutPrefix(name, versionsPrefix); ok && multiRelease && !boot {
			// Every directory is read, whatever its name: the JDK was
			// measured loading versions/8, which its specification
			// excludes, so the name is not trusted to say what loads.
			dir, file, found := strings.Cut(rest, "/")
			if found && strings.HasSuffix(file, ".class") && !strings.HasSuffix(file, "module-info.class") {
				b, err := readZip(f)
				if err != nil {
					return err
				}
				n, err := strconv.Atoi(dir)
				if err != nil {
					n = -1
				}
				versions = append(versions, versioned{n, dir, b, name})
			}
			continue
		}
		switch {
		case boot && (strings.HasPrefix(name, "BOOT-INF/lib/") || strings.HasPrefix(name, "WEB-INF/lib/") || strings.HasPrefix(name, "WEB-INF/lib-provided/")) && strings.HasSuffix(name, ".jar"):
			nested = append(nested, f)
			continue
		case boot && strings.HasPrefix(name, "BOOT-INF/classes/"):
			name = strings.TrimPrefix(name, "BOOT-INF/classes/")
		case boot && strings.HasPrefix(name, "WEB-INF/classes/"):
			name = strings.TrimPrefix(name, "WEB-INF/classes/")
		case boot && origin == OriginApp:
			// The Boot loader and archive metadata are not application code.
			if name == "BOOT-INF/classpath.idx" || name == "META-INF/MANIFEST.MF" ||
				name == "WEB-INF/web.xml" || name == "META-INF/context.xml" {
				b, err := readZip(f)
				if err != nil {
					return err
				}
				app.Resources[name] = b
			}
			continue
		}
		b, err := readZip(f)
		if err != nil {
			return err
		}
		app.add(name, b, origin)
	}
	// Versioned classes, highest version first. With no body of the
	// class yet, the first stands for it; every other is a variant.
	sort.SliceStable(versions, func(i, j int) bool { return versions[i].version > versions[j].version })
	for _, v := range versions {
		c, err := classfile.Parse(v.data)
		if err != nil {
			app.Skipped = append(app.Skipped, origin+": "+v.path+": "+err.Error())
			continue
		}
		if _, ok := app.Classes[c.Name]; !ok {
			app.Classes[c.Name] = &Entry{Class: c, Origin: origin, Raw: v.data, VersionDir: v.dir}
			continue
		}
		app.variants[c.Name] = append(app.variants[c.Name], &Variant{Class: c, Label: versionsPrefix + v.dir + " in " + origin, Raw: v.data})
	}
	if idx, ok := app.Resources["BOOT-INF/classpath.idx"]; ok && origin == OriginApp {
		order := map[string]int{}
		app.classPathIndex = map[string]int{}
		for i, line := range strings.Split(string(idx), "\n") {
			line = strings.Trim(strings.TrimPrefix(strings.TrimSpace(line), "- "), `"`)
			if line != "" {
				order[line] = i
				app.classPathIndex[path.Base(line)] = i
			}
		}
		sort.SliceStable(nested, func(i, j int) bool {
			oi, iok := order[nested[i].Name]
			oj, jok := order[nested[j].Name]
			if iok && jok {
				return oi < oj
			}
			return iok && !jok
		})
	}
	for _, f := range nested {
		b, err := readZip(f)
		if err != nil {
			return err
		}
		name := filepath.Base(f.Name)
		app.Jars = append(app.Jars, name)
		if app.nested == nil {
			app.nested = map[string]bool{}
		}
		app.nested[name] = true
		if err := app.loadJar(b, name); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

// classMagic is the four bytes every class file starts with.
var classMagic = []byte{0xCA, 0xFE, 0xBA, 0xBE}

// versionsPrefix is where a multi-release jar keeps the copies of
// its classes for newer runtimes, in directories named by release.
const versionsPrefix = "META-INF/versions/"

// MainAttributes parses the main section of a jar manifest into its
// attributes, joining continuation lines. Names keep the manifest's
// spelling; look them up with ManifestAttribute.
func MainAttributes(manifest []byte) map[string]string {
	out := map[string]string{}
	text := strings.ReplaceAll(string(manifest), "\r\n", "\n")
	main, _, _ := strings.Cut(text, "\n\n")
	last := ""
	for _, line := range strings.Split(main, "\n") {
		if rest, ok := strings.CutPrefix(line, " "); ok && last != "" {
			out[last] += rest
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			last = strings.TrimSpace(k)
			out[last] = strings.TrimSpace(v)
		}
	}
	return out
}

// ManifestAttribute returns the value of a main attribute, matching
// the name without regard to case as the JDK does.
func ManifestAttribute(attrs map[string]string, name string) string {
	for k, v := range attrs {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// manifestMultiRelease reports whether a manifest's main section sets
// Multi-Release to true.
func manifestMultiRelease(manifest []byte) bool {
	return strings.EqualFold(ManifestAttribute(MainAttributes(manifest), "Multi-Release"), "true")
}

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// IsBootConfiguration identifies the conventional packaged Boot
// and Cloud configuration names, including profile documents.
func IsBootConfiguration(name string) bool {
	base := path.Base(name)
	ext := path.Ext(base)
	if ext != ".properties" && ext != ".yaml" && ext != ".yml" {
		return false
	}
	base = strings.TrimSuffix(base, ext)
	return base == "application" || base == "bootstrap" ||
		strings.HasPrefix(base, "application-") || strings.HasPrefix(base, "bootstrap-")
}

func (app *App) add(name string, data []byte, origin string) {
	if !strings.HasSuffix(name, ".class") {
		// A class file under another name: a loader of the
		// application's own can read it as a resource and define it.
		// It is a body of the class it declares.
		if bytes.HasPrefix(data, classMagic) {
			if c, err := classfile.Parse(data); err == nil {
				if _, ok := app.Classes[c.Name]; ok {
					app.variants[c.Name] = append(app.variants[c.Name], &Variant{Class: c, Label: "the resource " + name + " in " + origin, Raw: data})
				} else {
					app.Classes[c.Name] = &Entry{Class: c, Origin: origin, Raw: data, Resource: name}
				}
			}
		}
		if origin == OriginApp {
			if _, duplicate := app.Resources[name]; duplicate && (IsBootConfiguration(name) || strings.HasSuffix(name, ".properties")) {
				app.DuplicateConfiguration = append(app.DuplicateConfiguration, name)
			}
			app.Resources[name] = data
			return
		}
		app.LibResources[name] = true
		if IsBootConfiguration(name) || strings.HasSuffix(name, ".properties") || name == "META-INF/web-fragment.xml" ||
			name == "META-INF/context.xml" || name == "META-INF/spring.factories" || name == "META-INF/spring.components" || strings.HasPrefix(name, "META-INF/services/") || strings.HasPrefix(name, "META-INF/spring/") || strings.HasSuffix(name, "spring-configuration-metadata.json") || name == "META-INF/spring-autoconfigure-metadata.properties" {
			app.LibMeta[name] = append(app.LibMeta[name], LibFile{Jar: origin, Data: data})
		}
		return
	}
	if name == "module-info.class" || strings.HasSuffix(name, "/module-info.class") || strings.HasPrefix(name, "META-INF/versions/") {
		if origin == OriginApp && name == "module-info.class" {
			app.ModuleInfo = true
			// The descriptor is a class file; its annotations are read
			// by reflection like any other (Module.getAnnotations).
			if c, err := classfile.Parse(data); err == nil {
				app.ModuleDescriptor = c
			}
		}
		return
	}
	c, err := classfile.Parse(data)
	if err != nil {
		app.Skipped = append(app.Skipped, origin+": "+name+": "+err.Error())
		return
	}
	entryOrigin, resource := origin, ""
	if name != c.Name+".class" {
		entryOrigin, resource = "", name
	}
	if prev, dup := app.Classes[c.Name]; dup {
		if prev.Origin == origin && prev.VersionDir == "" {
			// Two entries of one name in one archive. The JDK's zip
			// reader answers a lookup with the last, so the last
			// stands for the class and the earlier one is a variant.
			if origin == OriginApp {
				app.Duplicates = append(app.Duplicates, name)
			}
			priorOrigin := origin
			if prev.Resource != "" {
				priorOrigin = ""
			}
			app.variants[c.Name] = append(app.variants[c.Name], &Variant{Class: prev.Class, Origin: priorOrigin, Label: "an earlier entry of the same name in " + origin, Raw: prev.Raw})
			prev.Class, prev.Raw, prev.Resource = c, data, resource
			return
		}
		app.variants[c.Name] = append(app.variants[c.Name], &Variant{Class: c, Origin: entryOrigin, Label: "the copy in " + origin, Raw: data})
		return
	}
	app.Classes[c.Name] = &Entry{Class: c, Origin: origin, Raw: data, Resource: resource}
}

// AllBodies returns every body the archive holds for a class: the first
// in class-path order, then each variant. The sweep reads it so that it
// misses no code a JVM could run, whichever body loads.
func (app *App) AllBodies(name string) []*classfile.Class {
	entry := app.Classes[name]
	if entry == nil {
		return nil
	}
	out := []*classfile.Class{entry.Class}
	for _, v := range app.variants[name] {
		out = append(out, v.Class)
	}
	return out
}

// Alternates returns the bodies of a class other than the first. A caller
// that needs only to know whether the class is one definition asks
// ClassIssue, not this: it exists for the class-path scan, which reads
// every copy it can see.
func (app *App) Alternates(name string) []*Variant { return app.variants[name] }

// AddVariant records another body of a class, as the loader does for a
// copy it meets after the first. A test that needs a class with a second
// body builds it with this.
func (app *App) AddVariant(name string, v *Variant) {
	if app.variants == nil {
		app.variants = map[string][]*Variant{}
	}
	app.variants[name] = append(app.variants[name], v)
}

// ClassIssue says why the class has no single ordinary class-path
// definition, or "" when it has one. A class has one when its first body
// in class-path order is an ordinary class file of a dependency jar or the
// application, and every other body is an ordinary class-path copy in
// another jar: a byte-identical copy is the same definition, and a
// differing copy is shadowed by the first, which is the one the JVM
// loads (see ClassConflict). A body that is not a class-path entry of
// another jar (a class file under another name, a META-INF/versions
// copy, a second entry of one archive that differs) is chosen by the
// runtime or the loader, so it is not proven and stays refused. The
// text names every body with its jar and short digest.
func (app *App) ClassIssue(name string) string {
	entry := app.Classes[name]
	if entry == nil {
		return "no definition on the class path"
	}
	reason := ""
	switch {
	case entry.Resource != "":
		reason = "its first body is the class file " + entry.Resource + ", not a class-path entry"
	case entry.VersionDir != "":
		reason = "its first body is a copy under " + versionsPrefix + entry.VersionDir
	}
	for _, v := range app.variants[name] {
		if reason != "" {
			break
		}
		switch {
		case v.Origin == "":
			reason = "another body is not a class-path entry of a jar: " + v.Label
		case v.Origin == entry.Origin && !bytes.Equal(v.Raw, entry.Raw):
			reason = "one archive holds differing entries of the name: " + v.Label
		case !bytes.Equal(v.Raw, entry.Raw) && !app.loadsBefore(entry, v.Origin):
			reason = "the class-path order of " + app.loadingJar(name) + " and " + v.Origin + " is not stated by BOOT-INF/classpath.idx"
		}
	}
	if reason == "" {
		return ""
	}
	return reason + "; bodies: " + strings.Join(app.bodyList(name), "; ")
}

// loadsBefore reports whether the launcher's class path puts the jar of the
// entry's body before another jar. It is proven only for the
// application's own classes against a nested jar (BOOT-INF/classes come
// first) and for two jars that BOOT-INF/classpath.idx lists. Without an
// index the order of the libraries is the archive's, and a JVM started
// another way (a different launcher, an IDE, a hand-written class path)
// may differ.
func (app *App) loadsBefore(entry *Entry, other string) bool {
	jar := entry.Origin
	if entry.Module != "" {
		jar = entry.Module
	}
	if jar == OriginApp {
		return app.nested[other] // the launcher puts BOOT-INF/classes first
	}
	at, ok := app.classPathIndex[jar]
	otherAt, otherOK := app.classPathIndex[other]
	return ok && otherOK && at < otherAt
}

// OrdinaryClass reports whether ClassIssue finds the class acceptable:
// the body the class path loads first is the definition, wherever it has
// byte-identical or shadowed ordinary copies.
func (app *App) OrdinaryClass(name string) bool { return app.ClassIssue(name) == "" }

// ClassConflict names the differing definitions of an ordinary class, or
// returns "" when the copies are byte-identical or the class is not
// ordinary (ClassIssue then says why). The jar first in class-path order
// is the one Boot's loader and the JVM use; the others are shadowed.
func (app *App) ClassConflict(name string) string {
	entry := app.Classes[name]
	if entry == nil || app.ClassIssue(name) != "" {
		return ""
	}
	differ := false
	for _, v := range app.variants[name] {
		differ = differ || !bytes.Equal(v.Raw, entry.Raw)
	}
	if !differ {
		return ""
	}
	return name + ": differing definitions on the class path; the first in class-path order loads and shadows the rest; bodies: " + strings.Join(app.bodyList(name), "; ")
}

// ClassConflicts groups the conflicts of the named classes by the jars
// involved, one line for each set of jars, so an operation that reaches a
// whole library copied twice (every class of org.objectweb.asm) reads as
// one fact, not one line per class. Each line says which jar loads first
// and shadows which, and gives every class with the short digest of the
// body that loads and of the shadowed one. Classes without a conflict, or
// not ordinary (ClassIssue), are left out.
func (app *App) ClassConflicts(names []string) []string {
	byJars := map[string][]string{}
	for _, name := range names {
		if app.ClassConflict(name) == "" {
			continue
		}
		entry := app.Classes[name]
		var shadowed, digests []string
		seen := map[string]bool{}
		for _, v := range app.variants[name] {
			jar := v.Origin
			if bytes.Equal(v.Raw, entry.Raw) || seen[jar] {
				continue
			}
			seen[jar] = true
			shadowed = append(shadowed, jar)
			digests = append(digests, "sha256:"+ShortDigest(v.Raw))
		}
		key := app.loadingJar(name) + " loads first and shadows " + strings.Join(shadowed, ", ") + " for classes with differing definitions: "
		byJars[key] = append(byJars[key], name+" sha256:"+ShortDigest(entry.Raw)+" vs "+strings.Join(digests, ", "))
	}
	var out []string
	for key, classes := range byJars {
		sort.Strings(classes)
		out = append(out, fmt.Sprintf("%s%d: %s", key, len(classes), strings.Join(classes, "; ")))
	}
	sort.Strings(out)
	return out
}

// loadingJar names where the first body of a class is: its jar, or the
// application's own classes.
func (app *App) loadingJar(name string) string {
	entry := app.Classes[name]
	where := entry.Origin
	if entry.Module != "" {
		where = entry.Module // adopted: the jar it came from, not "app"
	}
	if where == OriginApp {
		where = "the application's own classes"
	}
	return where
}

// bodyList describes every body of a class, the first in class-path
// order first, each with its jar and a short SHA-256.
func (app *App) bodyList(name string) []string {
	entry := app.Classes[name]
	if entry == nil {
		return nil
	}
	where := app.loadingJar(name)
	switch {
	case entry.Resource != "":
		where = "the class file " + entry.Resource + " in " + where
	case entry.VersionDir != "":
		where = versionsPrefix + entry.VersionDir + " in " + where
	}
	out := []string{"loads first: " + where + " sha256:" + ShortDigest(entry.Raw)}
	for _, v := range app.variants[name] {
		out = append(out, v.Label+" sha256:"+ShortDigest(v.Raw))
	}
	return out
}

// ShortDigest is the first eight hex digits of the SHA-256 of a class
// file, enough to tell the bodies of a class apart in a message.
func ShortDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:4])
}

// AdoptModules makes the classes of some dependency jars the
// application's own. A multi-module project packages every module but
// the one holding the main class as a jar under BOOT-INF/lib; to the
// loader those are indistinguishable from third-party libraries, yet
// they are the code being converted. own is asked once per dependency
// jar, with the names of the classes the application takes from it,
// sorted, and says whether the jar is a module of the project. The
// adopted jar names are returned, sorted, and kept in Modules.
func (app *App) AdoptModules(own func(jar string, classes []string) bool) []string {
	byJar := map[string][]string{}
	for name, e := range app.Classes {
		if e.Origin != OriginApp {
			byJar[e.Origin] = append(byJar[e.Origin], name)
		}
	}
	var adopted []string
	for jar, classes := range byJar {
		sort.Strings(classes)
		if !own(jar, classes) {
			continue
		}
		adopted = append(adopted, jar)
		for _, name := range classes {
			e := app.Classes[name]
			e.Module = jar
			e.Origin = OriginApp
		}
		for i, skipped := range app.Skipped {
			if rest, ok := strings.CutPrefix(skipped, jar+": "); ok {
				app.Skipped[i] = OriginApp + ": " + rest
			}
		}
	}
	sort.Strings(adopted)
	sort.Strings(app.Skipped)
	app.Modules = adopted
	return adopted
}

// AdoptClasses makes individual dependency classes the application's
// own, whatever jar holds them: a module may be packaged with shaded
// copies of its dependencies, and then only some of the jar's classes
// are the project's. The jars that gave a class are returned, sorted,
// and added to Modules.
func (app *App) AdoptClasses(own func(class string) bool) []string {
	jars := map[string]bool{}
	for name, e := range app.Classes {
		if e.Origin != OriginApp && own(name) {
			jars[e.Origin] = true
			e.Module = e.Origin
			e.Origin = OriginApp
		}
	}
	var out []string
	for jar := range jars {
		out = append(out, jar)
	}
	sort.Strings(out)
	app.Modules = append(app.Modules, out...)
	sort.Strings(app.Modules)
	return out
}

// AppClasses returns the names of the application's own classes, sorted.
func (app *App) AppClasses() []string {
	var out []string
	for name, e := range app.Classes {
		if e.Origin == OriginApp {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
