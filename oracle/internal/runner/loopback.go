// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/deps"
)

// checkLoopback refuses a stand whose processes listen on anything but a
// loopback address once the service is ready: such a listener is open
// to the network and makes macOS ask the owner about incoming
// connections. Without lsof nothing can be told and nothing is refused.
func checkLoopback(pgid int) error {
	ls, known := deps.GroupListeners(pgid)
	if !known {
		return nil
	}
	var open []string
	for _, l := range ls {
		if !deps.IsLoopback(l.Addr) {
			open = append(open, fmt.Sprintf("%s (pid %d)", l.Addr, l.Pid))
		}
	}
	if len(open) > 0 {
		return fmt.Errorf("the stand listens beyond loopback on %s: bind every listener to 127.0.0.1 (the oracle sets %s=127.0.0.1, which Spring Boot and jago's binaries read as server.address; a stand that overrides it, or a listener that ignores it, must bind loopback itself)",
			strings.Join(open, ", "), LoopbackEnv)
	}
	return nil
}
