// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// A stand that already names 127.0.0.1 must not be given a second
// --server.address. Spring binds the two as one comma-joined value and
// InetAddress rejects "127.0.0.1,127.0.0.1" (FACT hybrid, 2026-12-17).
func TestHybridAddressOnce(t *testing.T) {
	spring := []string{
		"--spring.config.location=file:/tmp/app.yaml",
		"--server.address=127.0.0.1",
		"--server.port=64003",
		"--spring.datasource.password=fact",
	}
	java, _ := hybridJavaArgs(spring, 18081)
	if got := countPrefix(java, "--server.address="); got != 1 {
		t.Fatalf("java server.address count = %d, args %v", got, java)
	}
	if got := countPrefix(java, "--server.port="); got != 1 || !containsArg(java, "--server.port=18081") {
		t.Fatalf("java port args %v", java)
	}
	if containsArg(java, "--server.port=64003") {
		t.Fatal("java kept the public port")
	}
	goa := hybridGoArgs(spring, "http://127.0.0.1:9")
	if got := countPrefix(goa, "--server.address="); got != 1 {
		t.Fatalf("go server.address count = %d, args %v", got, goa)
	}
	if !containsArg(goa, "--server.address=127.0.0.1") {
		t.Fatalf("go address args %v", goa)
	}
	if !containsArg(goa, "--server.port=64003") {
		t.Fatal("go dropped the public port")
	}
	// A stand that names another address, or none, still listens on loopback.
	open := hybridGoArgs([]string{"--server.address=0.0.0.0", "--server.port=1"}, "http://127.0.0.1:9")
	if !containsArg(open, "--server.address=127.0.0.1") || countPrefix(open, "--server.address=") != 1 {
		t.Fatalf("go did not force loopback: %v", open)
	}
	none := hybridGoArgs([]string{"--server.port=1"}, "http://127.0.0.1:9")
	if !containsArg(none, "--server.address=127.0.0.1") {
		t.Fatalf("go left the address unset: %v", none)
	}
}

func countPrefix(args []string, prefix string) int {
	n := 0
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			n++
		}
	}
	return n
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
