// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporaltest

import (
	"context"
	"fmt"
	"sort"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
)

// Ready waits until the frontend answers, or the context ends.
func (s *Server) Ready(ctx context.Context) error {
	var last error
	for {
		c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Logger: quiet{}})
		if err == nil {
			_, err = c.CheckHealth(ctx, &client.CheckHealthRequest{})
			c.Close()
		}
		if err == nil {
			return nil
		}
		last = err
		if ctx.Err() != nil {
			return fmt.Errorf("temporaltest: dev server at %s not ready: %v", s.Target, last)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Version is the server's own version, from GetSystemInfo.
func (s *Server) Version(ctx context.Context) (string, error) {
	c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Logger: quiet{}})
	if err != nil {
		return "", err
	}
	defer c.Close()
	info, err := c.WorkflowService().GetSystemInfo(ctx, &workflowservice.GetSystemInfoRequest{})
	if err != nil {
		return "", err
	}
	return info.GetServerVersion(), nil
}

// Execution is one workflow execution on the server, with the history
// the server recorded for that run.
type Execution struct {
	WorkflowID   string
	RunID        string
	WorkflowType string
	TaskQueue    string
	History      Run
}

// WaitClosed waits until no execution in the namespace is still running.
// A namespace with nothing in it is already closed. The wait is the
// caller's context.
func (s *Server) WaitClosed(ctx context.Context, namespace string) error {
	c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Namespace: namespace, Logger: quiet{}})
	if err != nil {
		return err
	}
	defer c.Close()
	var idleSince time.Time
	for {
		resp, err := c.ListWorkflow(ctx, &workflowservice.ListWorkflowExecutionsRequest{
			Namespace: namespace,
			PageSize:  1,
			Query:     `ExecutionStatus="Running"`,
		})
		if err != nil {
			return fmt.Errorf("temporaltest: list running workflows: %w", err)
		}
		if len(resp.Executions) == 0 {
			if idleSince.IsZero() {
				idleSince = time.Now()
			}
			// One beat, so a workflow that closes as the caller looks
			// is not missed, and a case that started nothing returns.
			if time.Since(idleSince) >= 300*time.Millisecond {
				return nil
			}
		} else {
			idleSince = time.Time{}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("temporaltest: workflows still running in %s: %w", namespace, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Counts is how many executions the namespace holds, and how many of
// those are still running. Histories are not read.
func (s *Server) Counts(ctx context.Context, namespace string) (total, running int, err error) {
	infos, err := s.list(ctx, namespace)
	if err != nil {
		return 0, 0, err
	}
	for _, info := range infos {
		if info.GetStatus() == enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING {
			running++
		}
	}
	return len(infos), running, nil
}

func (s *Server) list(ctx context.Context, namespace string) ([]*workflowpb.WorkflowExecutionInfo, error) {
	c, err := client.DialContext(ctx, client.Options{HostPort: s.Target, Namespace: namespace, Logger: quiet{}})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var infos []*workflowpb.WorkflowExecutionInfo
	var page []byte
	for {
		resp, err := c.ListWorkflow(ctx, &workflowservice.ListWorkflowExecutionsRequest{
			Namespace:     namespace,
			PageSize:      1000,
			NextPageToken: page,
		})
		if err != nil {
			return nil, fmt.Errorf("temporaltest: list workflows: %w", err)
		}
		infos = append(infos, resp.Executions...)
		if len(resp.NextPageToken) == 0 {
			break
		}
		page = resp.NextPageToken
	}
	return infos, nil
}

// Executions lists every execution in the namespace in start order and
// reads each history. The server is the case's own, so the list is the
// case's.
func (s *Server) Executions(ctx context.Context, namespace string) ([]Execution, error) {
	infos, err := s.list(ctx, namespace)
	if err != nil {
		return nil, err
	}
	sort.Slice(infos, func(i, j int) bool {
		a, b := startOf(infos[i]), startOf(infos[j])
		if !a.Equal(b) {
			return a.Before(b)
		}
		if idOf(infos[i]) != idOf(infos[j]) {
			return idOf(infos[i]) < idOf(infos[j])
		}
		return runOf(infos[i]) < runOf(infos[j])
	})
	out := make([]Execution, 0, len(infos))
	for _, info := range infos {
		h, err := s.HistoryOf(ctx, namespace, idOf(info), runOf(info))
		if err != nil {
			return nil, fmt.Errorf("temporaltest: history %s: %w", idOf(info), err)
		}
		out = append(out, Execution{
			WorkflowID:   idOf(info),
			RunID:        runOf(info),
			WorkflowType: info.GetType().GetName(),
			TaskQueue:    info.GetTaskQueue(),
			History:      h,
		})
	}
	return out, nil
}

func startOf(e *workflowpb.WorkflowExecutionInfo) time.Time {
	if e.GetStartTime() == nil {
		return time.Time{}
	}
	return e.GetStartTime().AsTime()
}

func idOf(e *workflowpb.WorkflowExecutionInfo) string {
	return e.GetExecution().GetWorkflowId()
}

func runOf(e *workflowpb.WorkflowExecutionInfo) string {
	return e.GetExecution().GetRunId()
}
