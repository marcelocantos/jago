// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import "github.com/marcelocantos/jago/internal/appjar"

// This file and reference.go are the only code in internal/spring that
// touch an archive's resources by a computed name or by ranging over
// them (TestOnePropertyReader). The readers here never hand out a Boot
// configuration file (application*, bootstrap*): its values are Spring
// properties, and those are read only through reference.go, against a
// reference configuration. Presence is not content, so hasResource
// answers for every name.

// resourceData is the application's own copy of a resource. A Boot
// configuration file reads as absent.
func resourceData(app *appjar.App, name string) ([]byte, bool) {
	if appjar.IsBootConfiguration(name) {
		return nil, false
	}
	data, ok := app.Resources[name]
	return data, ok
}

// libMetaFiles are the dependency jars' copies of a metadata file. A
// Boot configuration file reads as none.
func libMetaFiles(app *appjar.App, name string) []appjar.LibFile {
	if appjar.IsBootConfiguration(name) {
		return nil
	}
	return app.LibMeta[name]
}

// hasResource reports whether the application or a dependency packages
// a resource of that name.
func hasResource(app *appjar.App, name string) bool {
	_, inApp := app.Resources[name]
	return inApp || app.LibResources[name]
}

// duplicatedResource reports whether the application packages name more
// than once.
func duplicatedResource(app *appjar.App, name string) bool {
	for _, d := range app.DuplicateConfiguration {
		if d == name {
			return true
		}
	}
	return false
}

// eachResource calls f for every application resource but the Boot
// configuration files.
func eachResource(app *appjar.App, f func(name string, data []byte)) {
	for name, data := range app.Resources {
		if !appjar.IsBootConfiguration(name) {
			f(name, data)
		}
	}
}

// eachLibMeta calls f for every dependency metadata file but the Boot
// configuration files.
func eachLibMeta(app *appjar.App, f func(name string, files []appjar.LibFile)) {
	for name, files := range app.LibMeta {
		if !appjar.IsBootConfiguration(name) {
			f(name, files)
		}
	}
}

// duplicatedResources names the resources the application packages more
// than once: names, not contents.
func duplicatedResources(app *appjar.App) []string {
	return append([]string(nil), app.DuplicateConfiguration...)
}
