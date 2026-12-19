// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package robusttest bounds the work and elapsed time of parser tests.
package robusttest

import (
	"syscall"
	"testing"
	"time"
)

// CPU returns process CPU time. The robustness tests run serially.
func CPU(t testing.TB) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("getrusage: %v", err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// Check runs one input. A healthy placeholder chain exceeded five wall
// seconds under load (cv 6102). Give active work up to two minutes, but
// keep the original five-second watchdog for a blocked call. Allow for
// runtime housekeeping while idle (less than 1% of one core). Process
// activity alone cannot extend either the CPU or absolute wall limit.
func Check(t testing.TB, name string, cpuLimit time.Duration, run func()) {
	t.Helper()
	const (
		window    = 5 * time.Second
		wallLimit = 2 * time.Minute
	)
	start, initial := time.Now(), CPU(t)
	lastWall, lastCPU := start, initial
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		run()
	}()
	tick := time.NewTimer(window)
	defer tick.Stop()
	for {
		finished := false
		select {
		case r := <-done:
			if r != nil {
				t.Fatalf("%s: panicked: %v", name, r)
			}
			finished = true
		case <-tick.C:
		}
		now := CPU(t)
		if used := now - initial; used > cpuLimit {
			t.Fatalf("%s: used %v CPU", name, used)
		}
		elapsed := time.Since(start)
		if elapsed > wallLimit || (time.Since(lastWall) >= window && now-lastCPU < window/100) {
			t.Fatalf("%s: stalled after %v (%v CPU)", name, elapsed, now-initial)
		}
		if finished {
			return
		}
		lastWall, lastCPU = time.Now(), now
		tick.Reset(window)
	}
}
