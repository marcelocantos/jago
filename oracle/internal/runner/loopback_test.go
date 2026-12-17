// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// TestStandsListenOnLoopbackByDefault: every stand command gets
// SERVER_ADDRESS=127.0.0.1, which beats an inherited value; a stand that
// sets it itself is obeyed (checkLoopback then judges what it bound).
func TestStandsListenOnLoopbackByDefault(t *testing.T) {
	t.Setenv(LoopbackEnv, "0.0.0.0")
	dir := t.TempDir()
	command := []string{"/bin/sh", "-c", "printf '%s\\n' \"$" + LoopbackEnv + "\""}
	for _, tc := range []struct {
		env  map[string]string
		want string
	}{
		{nil, "127.0.0.1"},
		{map[string]string{LoopbackEnv: "::1"}, "::1"},
	} {
		log := filepath.Join(dir, tc.want+".log")
		p, err := startProc(&suite.Stand{FileDir: dir, Command: command, Env: tc.env}, map[string]string{}, log)
		if err != nil {
			t.Fatal(err)
		}
		<-p.done
		out, _ := os.ReadFile(log)
		if !strings.HasSuffix(string(out), "\n"+tc.want+"\n") {
			t.Errorf("stand env %v: the service saw %q, want %s", tc.env, out, tc.want)
		}
	}
}
