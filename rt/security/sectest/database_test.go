// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sectest

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
)

// TestDatabaseWithoutSharingLeavesNoContainer: a process that never
// called ShareServer (the fixture recorder, a test package with no
// TestMain) gets a container of its own, and Close removes it. Before
// sharing was opt-in, such a process left one postgres container
// running per process (review R-D of jago/gate-speed).
func TestDatabaseWithoutSharingLeavesNoContainer(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is required: database tests fail without it rather than passing unrun")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db, err := openDatabase(ctx)
	if err != nil {
		t.Fatal(err)
	}
	container := db.Container
	if name := db.dropName; name != "" {
		db.Close()
		CloseShared()
		t.Fatalf("a process that did not call ShareServer got the shared server (database %s)", name)
	}
	if shared.pg != nil {
		CloseShared()
		t.Fatal("a process that did not call ShareServer started a shared container")
	}
	db.Close()
	out, err := child.Command("docker", "ps", "-a", "-q", "--no-trunc", "--filter", "id="+container).Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "" {
		child.Command("docker", "rm", "-f", "-v", container).Run()
		t.Fatalf("container %s is still there after Close", container)
	}
}
