// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// DefaultPort is Boot's server.port when none is set.
const DefaultPort = "8080"

// ListenAddress is where the server listens, from the two properties that
// say so (server.port and server.address; get answers a property's value
// and whether it is set). They are honoured by whoever opens the listener,
// not by the App: the generated main passes this address to net.Listen.
// An empty server.port is Boot's 8080 (Boot binds an empty string to the
// default); a port that is not an integer from 0 to 65535 fails as Boot's
// binder does (the application does not start), and 0 is any free port.
// An empty server.address is every address. What the property does is
// recorded in testdata/fixtures/boot-*/listener/probes.txt: the recorded
// server answers on the address and port it was given, and on no other
// port of that address, and not on another address of the host.
func ListenAddress(get func(name string) (string, bool)) (string, error) {
	port := DefaultPort
	if v, ok := get("server.port"); ok && strings.TrimSpace(v) != "" {
		port = strings.TrimSpace(v)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return "", fmt.Errorf("server.port=%q is not a port number (0 to 65535)", port)
	}
	host := ""
	if v, ok := get("server.address"); ok {
		host = strings.TrimSpace(v)
	}
	return net.JoinHostPort(host, port), nil
}
