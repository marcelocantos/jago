// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package deps

import (
	"net"
	"syscall"
	"testing"
)

func TestParseListenersAndLoopback(t *testing.T) {
	ls := ParseListeners("p101\nn127.0.0.1:8080\nn*:9090\np102\nn[::1]:7070\nn[::]:6060\nn10.0.0.5:5050\n")
	want := []struct {
		pid      int
		addr     string
		loopback bool
	}{
		{101, "127.0.0.1:8080", true}, {101, "*:9090", false},
		{102, "[::1]:7070", true}, {102, "[::]:6060", false}, {102, "10.0.0.5:5050", false},
	}
	if len(ls) != len(want) {
		t.Fatalf("parsed %+v", ls)
	}
	for i, w := range want {
		if ls[i].Pid != w.pid || ls[i].Addr != w.addr || IsLoopback(ls[i].Addr) != w.loopback {
			t.Errorf("%d: %+v loopback=%v, want %+v", i, ls[i], IsLoopback(ls[i].Addr), w)
		}
	}
}

// TestGroupListenersSeesThisProcess: a loopback listener of this test's
// own process group is found by lsof. Only loopback is opened here: a
// listener on every address would make macOS prompt the owner.
func TestGroupListenersSeesThisProcess(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ls, known := GroupListeners(syscall.Getpgrp())
	if !known {
		t.Skip("no lsof")
	}
	for _, l := range ls {
		if l.Addr == ln.Addr().String() {
			return
		}
	}
	t.Fatalf("%s not among %+v", ln.Addr(), ls)
}
