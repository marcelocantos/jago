// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"os"
	"sync"
)

// Method coverage for the JDK generators (internal/translate's
// TestJDKCoverage): code translated with Args.Cover calls CoverMethod
// at the start of each method body, and the first call of each method
// is appended to the file JAGO_COVER_OUT names, at once, so that the
// record survives os.Exit.

var (
	coverMu   sync.Mutex
	coverSeen = map[string]bool{}
	coverFile *os.File
	coverOff  bool
)

// CoverMethod records that the method key ran.
func CoverMethod(key string) {
	coverMu.Lock()
	defer coverMu.Unlock()
	if coverOff || coverSeen[key] {
		return
	}
	coverSeen[key] = true
	if coverFile == nil {
		path := os.Getenv("JAGO_COVER_OUT")
		if path == "" {
			coverOff = true
			return
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			coverOff = true
			return
		}
		coverFile = f
	}
	_, _ = coverFile.WriteString(key + "\n")
}
