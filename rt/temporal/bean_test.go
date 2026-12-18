// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/temporal/slice"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// TestNewClientRefusesOutsideTheSlice holds the binary's start to the
// same slice jago try reads (rt/temporal/slice): a configuration the
// converted client would not reproduce stops the service by name, from
// any property source Boot reads; one inside it starts without a
// server, as the Java SDK's lazy stubs do.
func TestNewClientRefusesOutsideTheSlice(t *testing.T) {
	cases := []struct {
		name    string
		props   string
		environ []string
		args    []string
		refused string // "" when the client is built
	}{
		{name: "target", args: []string{"--spring.temporal.connection.target=127.0.0.1:1"}},
		{name: "packaged target and namespace", props: "spring.temporal.connection.target=127.0.0.1:1\nspring.temporal.namespace=other\n"},
		{name: "worker keys", props: "spring.temporal.connection.target=127.0.0.1:1\nspring.temporal.workers-auto-discovery.packages=a.b\n"},
		{name: "no target", refused: slice.NoTarget},
		{name: "local", args: []string{"--spring.temporal.connection.target=Local"}, refused: "in-process"},
		{name: "local from the environment", environ: []string{"SPRING_TEMPORAL_CONNECTION_TARGET=local"}, refused: "in-process"},
		{name: "test server", props: "spring.temporal.connection.target=127.0.0.1:1\nspring.temporal.test-server.enabled=true\n", refused: "test-server.enabled=true"},
		{name: "https", props: "spring.temporal.connection.target=127.0.0.1:1\nspring.temporal.connection.enable-https=true\n", refused: "enable-https"},
		{name: "api key", props: "spring.temporal.connection.target=127.0.0.1:1\nspring.temporal.connection.api-key=k\n", refused: "api-key"},
		{name: "bad port", args: []string{"--spring.temporal.connection.target=host:0"}, refused: "host:0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cp := fstest.MapFS{}
			if c.props != "" {
				cp["application.properties"] = &fstest.MapFile{Data: []byte(c.props)}
			}
			env, err := config.Load(&config.Args{Dir: t.TempDir(), Classpath: cp, Environ: c.environ, Args: c.args})
			if err != nil {
				t.Fatal(err)
			}
			cl, err := NewClient(env, webjava.JDK())
			switch {
			case c.refused == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case c.refused == "":
				cl.Close()
			case err == nil:
				cl.Close()
				t.Fatalf("built; want a refusal naming %q", c.refused)
			case !strings.Contains(err.Error(), c.refused):
				t.Fatalf("refusal %q does not name %q", err, c.refused)
			}
		})
	}
}
