// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Input kinds for an assessment. An executable jar is the only kind
// the default path analyses. Anything else is an incomplete analysis,
// which is not the same as a service that declares no operations.
const (
	kindExecutable = "executable-jar"
	kindThin       = "thin-jar"
	kindSource     = "source-directory"
	kindDirectory  = "directory"
	kindNotJar     = "not-a-jar"
)

// incompleteInput is a path jago will not treat as a built application.
type incompleteInput struct {
	Path string
	Kind string
}

func (e incompleteInput) Error() string {
	return incompleteText(e.Path, e.Kind)
}

func incompleteText(path, kind string) string {
	return fmt.Sprintf(`%s is a %s, not a Spring Boot executable jar.
Incomplete analysis: this is not a service with zero operations.
jago did not analyse it and did not run anything from it.

Build an executable jar (the archive contains BOOT-INF/), then pass that jar:
  Maven:  mvn -DskipTests package
          the jar is under target/ and its listing contains BOOT-INF/
  Gradle: ./gradlew bootJar
          the jar is under build/libs/
The default jago try command does not run that build and makes no network calls.
Pass jago try --build <project directory> only when you want jago to run it.`, path, kindLabel(kind))
}

func kindLabel(kind string) string {
	switch kind {
	case kindThin:
		return "thin jar (classes without the BOOT-INF/ layout and without the dependency jars)"
	case kindSource:
		return "source checkout"
	case kindDirectory:
		return "directory"
	case kindNotJar:
		return "file that is not a jar"
	default:
		return kind
	}
}

// classify reports what path is. A missing path is an error.
func classify(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		if projectBuildFile(path) {
			return kindSource, nil
		}
		return kindDirectory, nil
	}
	ok, err := executableJar(path)
	if errors.Is(err, errNotZip) {
		return kindNotJar, nil
	}
	if err != nil {
		return "", err
	}
	if ok {
		return kindExecutable, nil
	}
	return kindThin, nil
}

func projectBuildFile(dir string) bool {
	for _, name := range []string{"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"} {
		if fileExists(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

var errNotZip = errors.New("not a zip archive")

// executableJar reports whether path is a Spring Boot (or WAR) archive
// whose own classes live under BOOT-INF/ or WEB-INF/classes/.
func executableJar(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	return inspectExecutableJar(f, info.Size())
}

func inspectExecutableJar(f io.ReaderAt, size int64) (bool, error) {
	r, err := zip.NewReader(f, size)
	if errors.Is(err, zip.ErrFormat) {
		return false, errNotZip
	}
	if err != nil {
		return false, err
	}
	for _, zf := range r.File {
		if strings.HasPrefix(zf.Name, "BOOT-INF/") || strings.HasPrefix(zf.Name, "WEB-INF/classes/") {
			return true, nil
		}
	}
	return false, nil
}

// requireExecutable rejects a source checkout or a thin jar before any
// command prints an empty result for it.
func requireExecutable(path string) error {
	kind, err := classify(path)
	if err != nil {
		return err
	}
	if kind != kindExecutable {
		return incompleteInput{Path: path, Kind: kind}
	}
	return nil
}
