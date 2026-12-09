// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"--version"}, exitOK, "jago-oracle " + version},
		{[]string{"--help"}, exitOK, "jago-oracle record"},
		{[]string{"--help-agent"}, exitOK, "Stand placeholders"},
		{nil, exitError, ""},
		{[]string{"frobnicate"}, exitError, ""},
		{[]string{"record", "--suite", "x.yaml"}, exitError, ""},
		{[]string{"compare", "--suite", "../../fixture/ledger/suite.yaml", "--ref", "/nonexistent", "--cand", "/nonexistent",
			"--noise", "/nonexistent", "--report", "/nonexistent/r.json"}, exitError, ""},
	} {
		var out, errb bytes.Buffer
		code := run(c.args, &out, &errb)
		if code != c.code {
			t.Errorf("%v: exit %d, want %d (stderr %s)", c.args, code, c.code, errb.String())
		}
		if c.out != "" && !strings.Contains(out.String(), c.out) {
			t.Errorf("%v: output lacks %q", c.args, c.out)
		}
	}
}
