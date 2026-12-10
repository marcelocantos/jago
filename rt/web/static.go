// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"io/fs"
)

// staticLocations are the places Spring Boot serves files from by
// default (spring.web.resources.static-locations, plus the webjars of
// META-INF/resources): a file under any of them is the answer to a
// request that no handler maps, which this package answers 404.
var staticLocations = []string{"META-INF/resources", "resources", "static", "public"}

// CheckStaticResources refuses, naming the first file, an application
// whose packaged resources hold static content: the resource handler
// would serve it, and this pack serves nothing. classpath is the
// application's packaged resources (rt/config's Args.Classpath).
// New calls it when Config.Classpath is set and there is no upstream to
// take such a request; with an upstream the Java service serves the file.
func CheckStaticResources(classpath fs.FS) error {
	for _, dir := range staticLocations {
		var found string
		_ = fs.WalkDir(classpath, dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || found != "" {
				return fs.SkipAll
			}
			if !d.IsDir() {
				found = path
				return fs.SkipAll
			}
			return nil
		})
		if found != "" {
			return fmt.Errorf("web: not implemented: static resources: %s is served by Spring's resource handler (every path no handler maps is a 404 here)", found)
		}
	}
	return nil
}
