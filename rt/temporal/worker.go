// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/worker"

	"github.com/marcelocantos/jago/rt/java"
)

// A Worker is the starter's worker for one task queue whose every
// registered type converted: activities (🎯T40) and workflows (🎯T39). A queue with
// any type that stays on Java keeps its worker on the JVM; jago build
// makes none for it, so the two never poll the same queue.
type Worker struct {
	Queue string
	w     worker.Worker
	names map[string]bool
}

// NewWorker is WorkerFactory.newWorker(queue) for a queue Go serves.
func (c *Client) NewWorker(queue string) *Worker {
	return &Worker{Queue: queue, w: worker.New(c.sdk, queue, worker.Options{}), names: map[string]bool{}}
}

// RegisterActivity registers fn as the activity type name, the name
// temporalCandidates decides (@ActivityMethod(name), else the
// interface's namePrefix and the method name, capitalised). fn is a
// func(context.Context, args...) (R, error) whose body is Invoke.
func (w *Worker) RegisterActivity(name string, fn any) {
	if w.names[name] {
		panic(fmt.Sprintf("rt/temporal: activity type %q is registered twice on task queue %q", name, w.Queue))
	}
	w.names[name] = true
	w.w.RegisterActivityWithOptions(fn, activity.RegisterOptions{Name: name})
}

// Start starts polling, as the starter's WorkerFactory.start does once
// the context is ready.
func (w *Worker) Start() error { return w.w.Start() }

// Stop stops polling and waits for running activities.
func (w *Worker) Stop() { w.w.Stop() }

// Invoke runs translated activity code on its own Java thread. A Java
// exception leaving it is the failure the Java SDK reports for it
// (javaFailure): the exception's class as the application failure
// type, its message, retryable, and its causes. A Go panic that is not
// a Java exception is a runtime fault and is not swallowed.
func Invoke[R any](ctx context.Context, w *Worker, body func(th *java.Thread) R) (r R, err error) {
	th := java.NewThread(ctx, fmt.Sprintf("Activity Executor taskQueue=%q, namespace=%q", w.Queue, activity.GetInfo(ctx).WorkflowNamespace))
	defer func() {
		if p := recover(); p != nil {
			t := java.Caught(p)
			if t == nil {
				panic(p)
			}
			err = &JavaError{Throwable: t}
		}
	}()
	return body(th), nil
}

// JavaError is a Java exception that left converted code: the failure
// converter writes it as the Java SDK does. cause is set when the Go
// SDK must see a particular error underneath, a cancelled workflow:
// the SDK cancels the execution only when the returned error unwraps
// to a CanceledError. Activity failures leave it nil.
type JavaError struct {
	Throwable java.Throwable
	cause     error
}

func (e *JavaError) Error() string { return e.Throwable.ToString() }

func (e *JavaError) Unwrap() error { return e.cause }
