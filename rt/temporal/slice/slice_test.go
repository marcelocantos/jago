// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package slice

import "testing"

func TestKey(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{"namespace", "prod", true},
		{"connection.target", "127.0.0.1:7233", true},
		{"connection.target", "temporal.example:7233", true},
		{"connection.target", "local", false},
		{"connection.target", "LOCAL", false},
		{"connection.target", "127.0.0.1", false},
		{"connection.target", "", false},
		{"connection.target", "host:0", false},
		{"connection.target", "https://temporal.example:7233", false},
		{"connection.target", "dns:///temporal.example:7233", false},
		{"connection.target", "user@temporal.example:7233", false},
		{"connection.target", "temporal example:7233", false},
		{"connection.target", "[::1]:7233", true},
		{"connection.enable-https", "false", true},
		{"connection.enableHttps", "true", false},
		{"connection.api-key", "k", false},
		{"connection.mtls.key-file", "f", false},
		{"test-server.enabled", "false", true},
		{"testServer.enabled", "true", false},
		{"testserver.enabled", "true", false},
		{"namespaces.0.namespace", "other", false},
		{"workers-auto-discovery.packages", "a.b", true},
		{"workersAutoDiscovery.packages.0", "a.b", true},
		{"workers.0.task-queue", "q", true},
		{"workflow-cache.max-instances", "5", true},
		{"start-workers", "false", true},
		{"some-new-key", "x", false},
	} {
		if ok, why := Key(tc.key, tc.value); ok != tc.ok {
			t.Errorf("Key(%q, %q) = %v (%s), want %v", tc.key, tc.value, ok, why, tc.ok)
		}
	}
}
