// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"strings"
	"testing"
)

// TestUnknownProcessorOptionNamesTheTable: a processor option that is
// not in processorOptions is refused, and the error says how to accept
// a new one (🎯T25 review).
func TestUnknownProcessorOptionNamesTheTable(t *testing.T) {
	_, err := CheckJavacArgs([]string{"-Ashop.flag=true"})
	if err == nil {
		t.Fatal("an unknown processor option was accepted")
	}
	if !strings.Contains(err.Error(), "processorOptions") {
		t.Errorf("error %q does not say to add the option to the processorOptions table", err)
	}
}
