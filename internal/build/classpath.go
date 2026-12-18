// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// classpathEntries parses the manifest's classpath_file.
//
// Every entry is an absolute path to a jar or a class directory that is
// there. A relative entry is refused: javac would resolve it against the
// directory jago happens to run in. A missing one is refused: javac
// passes over it in silence.
func classpathEntries(file string, data []byte) ([]string, error) {
	var out []string
	for _, e := range strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == os.PathListSeparator }) {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		if !filepath.IsAbs(e) {
			return nil, fmt.Errorf("compile class path %s: entry %q is not an absolute path", file, e)
		}
		if _, err := os.Stat(e); err != nil {
			return nil, fmt.Errorf("compile class path %s: %w", file, err)
		}
		out = append(out, e)
	}
	return out, nil
}

// fileSum is the SHA-256 of a regular file.
func fileSum(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
