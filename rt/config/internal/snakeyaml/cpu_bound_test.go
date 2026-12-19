// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"syscall"
	"testing"
	"time"
)

// inputCPUBound is the most CPU time one ComposeAll may take. Wall time
// grows when the machine is loaded (cv 6102 failed a 5s wall check on a
// healthy input); CPU time does not. A linear scan of the megabyte-scale
// pathological inputs needs milliseconds. 20s is far above that and still
// fails a quadratic recount of the column on each advance.
const inputCPUBound = 20 * time.Second

func cpuNow(t testing.TB) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("getrusage: %v", err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
