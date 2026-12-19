// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package temporal is the runtime pack for the Temporal Java SDK and its
// Spring Boot starter (1.38). Converted code runs on Temporal's Go SDK
// (go.temporal.io/sdk); this package supplies what makes the Go side
// indistinguishable from the Java side on the server: the payload
// converter, the client identity and the start request. The design is
// docs/design/temporal.md; what is held to JVM fixtures is in README.md.
package temporal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	taskqueuepb "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"github.com/marcelocantos/jago/rt/json"
)

// ClientOptions are what the starter reads to build its WorkflowClient.
type ClientOptions struct {
	// Target is spring.temporal.connection.target: host:port. The
	// starter's "local" (its in-process test server) has no Go
	// counterpart and is refused.
	Target string
	// Namespace is spring.temporal.namespace; empty is "default".
	Namespace string
	// JDK binds the JDK types for payloads (rt/web/webjava.JDK).
	JDK *json.JDK
	// lazy connects on first use, as the starter's service stubs do.
	lazy bool
	// failures replaces javaFailures (the activity test's seeds).
	failures func(converter.DataConverter) converter.FailureConverter
}

// Client is the starter's WorkflowClient bean.
type Client struct {
	sdk client.Client
	// start maps the options onto the start request: startOptions,
	// unless a test seeds a fault in it.
	start func(o *WorkflowOptions) client.StartWorkflowOptions
}

// JavaIdentity is the Java SDK's default client and worker identity,
// ManagementFactory.getRuntimeMXBean().getName(): "pid@hostname". The
// Go SDK's default adds a trailing "@" and the task queue, and the
// server records the identity in the history. It reads the host
// (os.Hostname) for the client and the workers only: workflow code does
// not reach it (TestWorkflowReachableCodeReadsNoHost), and the history
// records it as noise.
func JavaIdentity() string {
	host, err := os.Hostname()
	if err != nil {
		host = "localhost"
	}
	return fmt.Sprintf("%d@%s", os.Getpid(), host)
}

// Dial connects as the starter's WorkflowClient does.
func Dial(ctx context.Context, o *ClientOptions) (*Client, error) {
	switch {
	case o.Target == "local":
		return nil, errors.New("rt/temporal: spring.temporal.connection.target=local (the starter's in-process test server) is not supported by the Go binary")
	case o.Target == "" || !strings.Contains(o.Target, ":"):
		return nil, fmt.Errorf("rt/temporal: spring.temporal.connection.target %q is not host:port", o.Target)
	}
	dc, err := NewDataConverter(o.JDK)
	if err != nil {
		return nil, err
	}
	ns := o.Namespace
	if ns == "" {
		ns = "default"
	}
	failures := newJavaFailures(dc)
	if o.failures != nil {
		failures = o.failures(dc)
	}
	c, err := dial(ctx, client.Options{
		HostPort:         o.Target,
		Namespace:        ns,
		Identity:         JavaIdentity(),
		DataConverter:    dc,
		FailureConverter: failures,
		ConnectionOptions: client.ConnectionOptions{
			DialOptions: []grpc.DialOption{grpc.WithChainUnaryInterceptor(javaRequests)},
		},
	}, o.lazy)
	if err != nil {
		return nil, fmt.Errorf("rt/temporal: connecting to %s: %w", o.Target, err)
	}
	return &Client{sdk: c, start: startOptions}, nil
}

// Close is the bean's shutdown.
func (c *Client) Close() { c.sdk.Close() }

// SDK is the Go SDK client, for workers built on the same connection.
func (c *Client) SDK() client.Client { return c.sdk }

// WorkflowOptions is io.temporal.client.WorkflowOptions as its modeled
// builder leaves it. A setter the model does not list keeps the
// operation on Java; nothing here is defaulted differently from Java.
type WorkflowOptions struct {
	WorkflowID string
	TaskQueue  string
}

// NewWorkflowOptionsBuilder is WorkflowOptions.newBuilder().
func NewWorkflowOptionsBuilder() *WorkflowOptions { return &WorkflowOptions{} }

// SetWorkflowID is WorkflowOptions.Builder.setWorkflowId.
func (o *WorkflowOptions) SetWorkflowID(id string) *WorkflowOptions { o.WorkflowID = id; return o }

// SetTaskQueue is WorkflowOptions.Builder.setTaskQueue.
func (o *WorkflowOptions) SetTaskQueue(q string) *WorkflowOptions { o.TaskQueue = q; return o }

// Build is WorkflowOptions.Builder.build: a copy, as Java's is.
func (o *WorkflowOptions) Build() *WorkflowOptions { c := *o; return &c }

// ExecuteWorkflow is a call on a workflow stub's @WorkflowMethod: it
// starts workflowType with args and waits for its result, as the Java
// stub does. result points at the Go value of the method's return type.
func (c *Client) ExecuteWorkflow(ctx context.Context, o *WorkflowOptions, workflowType string, result any, args ...any) error {
	if o.TaskQueue == "" {
		// Java's WorkflowOptions.validateBuildWithDefaults refuses the same.
		return errors.New("rt/temporal: WorkflowOptions has no task queue")
	}
	run, err := c.sdk.ExecuteWorkflow(ctx, c.start(o), workflowType, args...)
	if err != nil {
		return fmt.Errorf("rt/temporal: starting %s: %w", workflowType, err)
	}
	if err := run.Get(ctx, result); err != nil {
		return fmt.Errorf("rt/temporal: %s: %w", workflowType, err)
	}
	return nil
}

// startOptions maps the modelled WorkflowOptions onto the Go SDK's start
// options; every field the model does not set keeps the Go SDK's zero,
// which TestStartFromGoMatchesJVM holds to the Java SDK's start request.
// That test seeds a fault in it per client (a retry policy, a timeout, a
// lost workflow id, another task queue) and shows that the history
// comparison names each.
func startOptions(o *WorkflowOptions) client.StartWorkflowOptions {
	return client.StartWorkflowOptions{ID: o.WorkflowID, TaskQueue: o.TaskQueue}
}

// javaRequests brings each request the Go SDK sends to the form the Java
// SDK sends, where the server records the difference in the history.
// Each rule here was found by TestStartFromGoMatchesJVM,
// TestActivityFromGoMatchesJVM or TestWorkflowFromGoMatchesJVM comparing
// the two histories; a request not listed passes unchanged. Timer ids
// are rewritten on the way out and translated on the way back
// (timer_wire.go): the Go SDK will not let a caller set one.
func javaRequests(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	switch r := req.(type) {
	case *workflowservice.StartWorkflowExecutionRequest:
		// The Go SDK names the task queue's kind NORMAL; the Java SDK
		// leaves it unspecified. Server 1.33.0 records TASK_QUEUE_KIND_NORMAL
		// either way, so this rewrite matches the Java request form; it is
		// not a history difference.
		r.TaskQueue = javaTaskQueue(r.TaskQueue)
	case *workflowservice.PollActivityTaskQueueRequest:
		// The Go SDK reports its binary's checksum as the worker's build
		// id; the Java SDK sends the capabilities empty without
		// versioning, and the server records them on ActivityTaskStarted
		// as an empty workerVersion (found by TestActivityFromGoMatchesJVM).
		if c := r.GetWorkerVersionCapabilities(); c != nil && !c.GetUseVersioning() {
			r.WorkerVersionCapabilities = &commonpb.WorkerVersionCapabilities{}
		}
	case *workflowservice.PollWorkflowTaskQueueRequest:
		// The same build id on workflow tasks (🎯T39), and the sticky
		// queue's name in the Java form (javaStickyQueue).
		if c := r.GetWorkerVersionCapabilities(); c != nil && !c.GetUseVersioning() {
			r.WorkerVersionCapabilities = &commonpb.WorkerVersionCapabilities{}
		}
		if q := r.GetTaskQueue(); q.GetKind() == enumspb.TASK_QUEUE_KIND_STICKY {
			q.Name = javaStickyQueue(q.GetName())
		}
	case *workflowservice.RespondWorkflowTaskCompletedRequest:
		// The Java SDK stamps a completed workflow task with an empty
		// version, and the server records it on WorkflowTaskCompleted.
		if v := r.GetWorkerVersionStamp(); v == nil || !v.GetUseVersioning() {
			r.WorkerVersionStamp = &commonpb.WorkerVersionStamp{}
		}
		if q := r.GetStickyAttributes().GetWorkerTaskQueue(); q != nil {
			q.Name = javaStickyQueue(q.GetName())
		}
	case *workflowservice.RespondWorkflowTaskFailedRequest:
		if v := r.GetWorkerVersion(); v != nil && !v.GetUseVersioning() {
			r.WorkerVersion = &commonpb.WorkerVersionStamp{}
		}
	case *workflowservice.ShutdownWorkerRequest:
		r.StickyTaskQueue = javaStickyQueue(r.GetStickyTaskQueue())
	case *workflowservice.RespondActivityTaskCompletedRequest:
		// The same build id, stamped on the activity's outcome: the
		// server records this stamp on ActivityTaskStarted, and the Java
		// SDK's is empty.
		if v := r.GetWorkerVersion(); v != nil && !v.GetUseVersioning() {
			r.WorkerVersion = &commonpb.WorkerVersionStamp{}
		}
	case *workflowservice.RespondActivityTaskFailedRequest:
		if v := r.GetWorkerVersion(); v != nil && !v.GetUseVersioning() {
			r.WorkerVersion = &commonpb.WorkerVersionStamp{}
		}
	case *workflowservice.RespondActivityTaskCanceledRequest:
		if v := r.GetWorkerVersion(); v != nil && !v.GetUseVersioning() {
			r.WorkerVersion = &commonpb.WorkerVersionStamp{}
		}
	}
	if err := timerIDs.outgoing(req); err != nil {
		return err
	}
	if err := invoker(ctx, method, req, reply, cc, opts...); err != nil {
		return err
	}
	// Commit and evict before incoming. The response may carry the next
	// task, and registering its token abandons the previous task's
	// queue. That must not drop ids this RPC just accepted, and a
	// closing completion must still find its token. A failed RPC
	// returns above, so a retry still has the queue.
	timerIDs.commitPending(req)
	timerIDs.evictClosed(req)
	timerIDs.incoming(req, reply)
	return nil
}

// javaStickyQueue names a worker's sticky queue as the Java SDK does,
// "<identity>:<uuid4>", where the Go SDK's is "<hostname>:<uuid4>"; the
// server records the name on each workflow task sent to it. The Go
// worker keeps its own random part, so the name stays its own.
func javaStickyQueue(name string) string {
	host, err := os.Hostname()
	if err != nil || !strings.HasPrefix(name, host+":") {
		return name
	}
	return JavaIdentity() + name[len(host):]
}

func javaTaskQueue(q *taskqueuepb.TaskQueue) *taskqueuepb.TaskQueue {
	if q.GetKind() != enumspb.TASK_QUEUE_KIND_NORMAL {
		return q
	}
	c := proto.Clone(q).(*taskqueuepb.TaskQueue)
	c.Kind = enumspb.TASK_QUEUE_KIND_UNSPECIFIED
	return c
}
