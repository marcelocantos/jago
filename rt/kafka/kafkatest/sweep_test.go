// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package kafkatest

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// A container whose owning pid is gone is removed by the next start;
// one whose owner lives is kept.
func TestSweepStale(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not available")
	}
	start := func(pid int) string {
		out, err := child.Command("docker", "run", "-d", "--rm", "--label", Label,
			"--label", OwnerLabel+"="+strconv.Itoa(pid), "alpine:3", "sleep", "300").CombinedOutput()
		if err != nil {
			t.Skipf("cannot start a container: %v: %s", err, out)
		}
		id := strings.TrimSpace(string(out))
		t.Cleanup(func() { child.Command("docker", "rm", "-f", "-v", id).Run() })
		return id
	}
	// pid 2^22+ is beyond any live pid on macOS and Linux defaults.
	stale, live := start(4194000), start(os.Getpid())
	sweepStale(context.Background())
	running := func(id string) bool {
		out, _ := child.Command("docker", "ps", "-q", "--no-trunc", "--filter", "id="+id).Output()
		return strings.TrimSpace(string(out)) != ""
	}
	if running(stale) {
		t.Error("container of a dead owner survived the sweep")
	}
	if !running(live) {
		t.Error("container of a live owner was removed")
	}
}
