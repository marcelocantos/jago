// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package appjar loads a built application: its own classes, the
// classes of every dependency jar, and its packaged resources.
package appjar

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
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
}

// App is a loaded application.
type App struct {
	// Classes is keyed by internal name. When a name occurs more than
	// once the first in class-path order wins, as the JVM resolves it.
	Classes map[string]*Entry
	// Jars are the dependency jar file names in class-path order.
	Jars []string
	// Resources are the application's own non-class files by path.
	Resources map[string][]byte
	// LibMeta holds the files under META-INF/ of each dependency jar
	// that Spring reads at the definition phase (spring.factories,
	// META-INF/spring/*, configuration metadata), by path, in
	// class-path order.
	LibMeta map[string][]LibFile
	// LibResources records which non-class paths exist in dependency
	// jars (for resource conditions), without their content.
	LibResources map[string]bool
	// Skipped lists class files that could not be parsed, with the error.
	Skipped []string
	// Duplicates lists application class files that name a class
	// already loaded from an earlier entry; the earlier one is used.
	Duplicates []string
	// ModuleInfo is set when the application has a module-info class,
	// which is not loaded as a class.
	ModuleInfo bool
	// Modules are the dependency jars adopted as the project's own
	// modules (see AdoptModules), sorted.
	Modules []string
}

// LibFile is one metadata file from a dependency jar.
type LibFile struct {
	Jar  string
	Data []byte
}

// Load reads a Spring Boot executable jar (BOOT-INF layout), a plain
// jar, or a directory of classes. extraJars are added to the class path
// after the application's own entries, in the order given.
func Load(path string, extraJars []string) (*App, error) {
	app := &App{Classes: map[string]*Entry{}, Resources: map[string][]byte{}, LibMeta: map[string][]LibFile{}, LibResources: map[string]bool{}}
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
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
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
			if name == "BOOT-INF/classpath.idx" || name == "META-INF/MANIFEST.MF" {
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
	if idx, ok := app.Resources["BOOT-INF/classpath.idx"]; ok && origin == OriginApp {
		order := map[string]int{}
		for i, line := range strings.Split(string(idx), "\n") {
			line = strings.Trim(strings.TrimPrefix(strings.TrimSpace(line), "- "), `"`)
			if line != "" {
				order[line] = i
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
		if err := app.loadJar(b, name); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (app *App) add(name string, data []byte, origin string) {
	if !strings.HasSuffix(name, ".class") {
		if origin == OriginApp {
			app.Resources[name] = data
			return
		}
		app.LibResources[name] = true
		if name == "META-INF/spring.factories" || strings.HasPrefix(name, "META-INF/services/") || strings.HasPrefix(name, "META-INF/spring/") || strings.HasSuffix(name, "spring-configuration-metadata.json") || name == "META-INF/spring-autoconfigure-metadata.properties" {
			app.LibMeta[name] = append(app.LibMeta[name], LibFile{Jar: origin, Data: data})
		}
		return
	}
	if name == "module-info.class" || strings.HasSuffix(name, "/module-info.class") || strings.HasPrefix(name, "META-INF/versions/") {
		if origin == OriginApp && name == "module-info.class" {
			app.ModuleInfo = true
		}
		return
	}
	c, err := classfile.Parse(data)
	if err != nil {
		app.Skipped = append(app.Skipped, origin+": "+name+": "+err.Error())
		return
	}
	if prev, dup := app.Classes[c.Name]; dup {
		if origin == OriginApp && prev.Origin == OriginApp {
			app.Duplicates = append(app.Duplicates, name)
		}
		return
	}
	app.Classes[c.Name] = &Entry{Class: c, Origin: origin, Raw: data}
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
