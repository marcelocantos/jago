// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package temporal starts the case's Temporal dev server and reads what
// it recorded. The server and the comparison rules are temporaltest's:
// this package does not keep a second copy.
package temporal

import (
	"context"
	"fmt"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/deps"
	"github.com/marcelocantos/jago/rt/temporal/temporaltest"
)

// Image is the pinned dev-server image. A suite that names another is
// refused: the histories are held to this server.
func Image() string { return temporaltest.Image }

// ServerVersion is the server that image runs.
func ServerVersion() string { return temporaltest.ServerVersion }

// Server is one case's dev server, bound to 127.0.0.1 on a port chosen
// at run time.
type Server struct {
	Target    string
	Namespace string
	Started   time.Time
	inner     *temporaltest.Server
	c         *deps.Container
}

// Start runs a fresh dev server. The caller stops it.
func Start(ctx context.Context, runID, namespace string) (*Server, error) {
	if namespace == "" {
		namespace = "default"
	}
	started := time.Now()
	c, err := deps.Run(ctx, &deps.RunArgs{
		RunID: runID,
		Image: temporaltest.Image,
		Ports: []string{"7233/tcp"},
		Cmd:   []string{"server", "start-dev", "--ip", "0.0.0.0", "--headless", "--log-level", "error"},
	})
	if err != nil {
		return nil, err
	}
	s := &Server{Namespace: namespace, Started: started, c: c, inner: temporaltest.Observe("", started)}
	hp, err := c.HostPort(ctx, "7233/tcp")
	if err != nil {
		s.Stop()
		return nil, err
	}
	s.Target = hp
	s.inner = temporaltest.Observe(hp, started)
	if err := s.inner.Ready(ctx); err != nil {
		logs := c.LogsTail(context.Background(), 0)
		s.Stop()
		return nil, fmt.Errorf("%w\n%s", err, logs)
	}
	got, err := s.inner.Version(ctx)
	if err != nil {
		s.Stop()
		return nil, fmt.Errorf("temporal server version: %w", err)
	}
	if got != temporaltest.ServerVersion {
		s.Stop()
		return nil, fmt.Errorf("temporal image %s reports server %s, pinned %s", temporaltest.Image, got, temporaltest.ServerVersion)
	}
	return s, nil
}

// Stop removes the container.
func (s *Server) Stop() {
	if s != nil && s.c != nil {
		s.c.Stop()
	}
}

// Counts is how many executions the namespace holds, and how many of
// those are still running.
func (s *Server) Counts(ctx context.Context) (total, running int, err error) {
	return s.inner.Counts(ctx, s.Namespace)
}

// WaitClosed waits until every execution in the namespace has closed.
func (s *Server) WaitClosed(ctx context.Context) error {
	return s.inner.WaitClosed(ctx, s.Namespace)
}

// Executions are the namespace's executions in start order, each with
// its history.
func (s *Server) Executions(ctx context.Context) ([]temporaltest.Execution, error) {
	return s.inner.Executions(ctx, s.Namespace)
}
