// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jdk locates the JDK that jago runs javac and the witness
// boot with.
package jdk

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
)

// Home returns the JDK home: $JAGO_JAVA_HOME, then $JAVA_HOME, then
// macOS's java_home, then the directory above a javac on the PATH.
func Home() (string, error) {
	for _, v := range []string{"JAGO_JAVA_HOME", "JAVA_HOME"} {
		if h := os.Getenv(v); h != "" {
			if _, err := os.Stat(filepath.Join(h, "bin", "javac")); err == nil {
				return h, nil
			}
		}
	}
	if out, err := child.Command("/usr/libexec/java_home").Output(); err == nil {
		h := strings.TrimSpace(string(out))
		if _, err := os.Stat(filepath.Join(h, "bin", "javac")); err == nil {
			return h, nil
		}
	}
	if p, err := exec.LookPath("javac"); err == nil {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Dir(filepath.Dir(real)), nil
		}
	}
	return "", fmt.Errorf("no JDK found: set JAVA_HOME to a JDK 21 or later")
}

// Tool returns the path of a JDK tool such as javac or java.
func Tool(name string) (string, error) {
	h, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "bin", name), nil
}
