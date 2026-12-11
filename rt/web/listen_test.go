// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestListenAddress(t *testing.T) {
	for _, tc := range []struct {
		port, address string
		set           [2]bool
		want          string
		fails         bool
	}{
		{want: ":8080"},
		{port: "9090", set: [2]bool{true, false}, want: ":9090"},
		{port: "", set: [2]bool{true, false}, want: ":8080"},
		{port: "0", address: "127.0.0.1", set: [2]bool{true, true}, want: "127.0.0.1:0"},
		{address: "::1", set: [2]bool{false, true}, want: "[::1]:8080"},
		{port: "65536", set: [2]bool{true, false}, fails: true},
		{port: "-1", set: [2]bool{true, false}, fails: true},
		{port: "http", set: [2]bool{true, false}, fails: true},
	} {
		got, err := ListenAddress(func(name string) (string, bool) {
			if name == "server.port" {
				return tc.port, tc.set[0]
			}
			return tc.address, tc.set[1]
		})
		if tc.fails != (err != nil) || got != tc.want {
			t.Errorf("port %q address %q: got %q, %v; want %q, fails %v", tc.port, tc.address, got, err, tc.want, tc.fails)
		}
	}
}

// TestListenerPropertiesHaveEffect: server.port and server.address are
// honoured by the listener, and the recording shows what they do on every
// line: the recorded server answered on the address and port it was given,
// refused a connection on another port of that address, and on another
// address of the host.
func TestListenerPropertiesHaveEffect(t *testing.T) {
	for _, line := range lines {
		data, err := os.ReadFile(filepath.Join("testdata/fixtures", "boot-"+line, "listener", "probes.txt"))
		if err != nil {
			t.Errorf("boot-%s: %v", line, err)
			continue
		}
		var probes struct {
			Probes []struct {
				What      string `json:"what"`
				Connected bool   `json:"connected"`
				Want      bool   `json:"want"`
			} `json:"probes"`
		}
		if err := json.Unmarshal(data, &probes); err != nil {
			t.Fatal(err)
		}
		if len(probes.Probes) != 4 {
			t.Errorf("boot-%s: %d probes, want 4", line, len(probes.Probes))
		}
		for _, p := range probes.Probes {
			if p.Connected != p.Want {
				t.Errorf("boot-%s: %s: connected = %v, want %v", line, p.What, p.Connected, p.Want)
			}
		}
	}
}
