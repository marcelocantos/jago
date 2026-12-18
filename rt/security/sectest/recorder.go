// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sectest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
)

// RecorderLib builds the recorder application for a Spring Boot
// version (gradle installDist, into <scratch-root>/jago-security-rec)
// and returns the directory of its jars: the recorder's own and real
// Spring's. It needs JDK 21 and the gradle CLI.
func RecorderLib(recorderDir, bootVersion string) (string, error) {
	parts := strings.Split(bootVersion, ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("%q is not a Spring Boot version", bootVersion)
	}
	line := parts[0] + "." + parts[1]
	root, err := child.Command("scratch-root").Output()
	if err != nil {
		return "", fmt.Errorf("scratch-root: %w", err)
	}
	scratch := filepath.Join(strings.TrimSpace(string(root)), "jago-security-rec")
	javaHome, err := child.Command("/usr/libexec/java_home", "-v", "21").Output()
	if err != nil {
		return "", fmt.Errorf("no JDK 21: %w", err)
	}
	recorder, err := filepath.Abs(recorderDir)
	if err != nil {
		return "", err
	}
	build := filepath.Join(scratch, "boot-"+line)
	gradle := child.Command("gradle", "-q", "--console=plain", "--no-daemon", "installDist",
		"-PbootVersion="+bootVersion, "-PrecorderBuildDir="+build,
		"--project-cache-dir", filepath.Join(scratch, "gradle-cache-"+line))
	gradle.Dir = recorder
	gradle.Env = append(os.Environ(), "JAVA_HOME="+strings.TrimSpace(string(javaHome)))
	if out, err := gradle.CombinedOutput(); err != nil {
		if len(out) > 4000 {
			out = out[len(out)-4000:]
		}
		return "", fmt.Errorf("gradle installDist: %w: %s", err, out)
	}
	return filepath.Join(build, "install", "recorder", "lib"), nil
}
