// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/suite"
)

func TestStartupDeadlineIncludesDocker(t *testing.T) {
	dir := t.TempDir()
	docker := filepath.Join(dir, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\n/bin/sleep 2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const limit = 100 * time.Millisecond
	for _, tc := range []struct {
		name string
		run  func(*suite.Suite) error
	}{
		{"databaseStart", func(s *suite.Suite) error {
			_, err := startPostgres(context.Background(), "test", &suite.Postgres{Image: "test"}, s)
			return err
		}},
		{"brokerStart", func(s *suite.Suite) error {
			e := &env{args: &Args{Suite: s}, logf: func(string, ...any) {}}
			defer func() {
				if e.kfwd != nil {
					e.kfwd.Close()
				}
			}()
			return e.startKafka(context.Background())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &suite.Suite{Kafka: &suite.Kafka{}}
			s.Timeouts.DatabaseStart, s.Timeouts.BrokerStart = suite.Duration(limit), suite.Duration(limit)
			start := time.Now()
			err := tc.run(s)
			if elapsed := time.Since(start); elapsed > time.Second ||
				!errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("startup with %s deadline took %s, returned %v", limit, elapsed, err)
			}
		})
	}
}
