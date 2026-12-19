// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporaltest

import (
	"context"
	"os"
	"testing"
	"time"

	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
)

// TestImageRunsServerVersion: Image runs the server ServerVersion
// names, so code that copies that server's behaviour (rt/temporal's
// activity normalisation) is told when the image changes.
func TestImageRunsServerVersion(t *testing.T) {
	if os.Getenv("JAGO_TEMPORAL_E2E") == "" {
		t.Skip("set JAGO_TEMPORAL_E2E=1 (cv -d temporal-test): the Temporal dev server runs in Docker")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s, err := Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Logger: quiet{}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	info, err := c.WorkflowService().GetSystemInfo(ctx, &workflowservice.GetSystemInfoRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got := info.GetServerVersion(); got != ServerVersion {
		t.Fatalf("%s runs Temporal Server %s, and ServerVersion says %s: update it, and check what copies that server's behaviour (rt/temporal normalisedFor)", Image, got, ServerVersion)
	}
}
