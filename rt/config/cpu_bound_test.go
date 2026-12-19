// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"syscall"
	"testing"
	"time"
)

// inputCPUBound is the most CPU time one Load and its reads may take.
// Wall time grows when the machine is loaded (cv 6102: "long placeholder
// chain: took longer than 5s"); CPU time does not. 20s is far above a
// healthy input and still fails a quadratic YAML scan.
const inputCPUBound = 20 * time.Second

func cpuNow(t *testing.T) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("getrusage: %v", err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
