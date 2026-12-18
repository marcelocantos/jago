// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"go.temporal.io/sdk/client"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/temporal/slice"
)

// Env is the part of *config.Environment the client bean reads.
type Env interface {
	Bind(prefix string) (map[string]string, error)
}

// NewClient is the starter's root WorkflowClient bean
// (RootNamespaceAutoConfiguration.client, 1.38.0), built from
// spring.temporal as Boot binds it. Every key the slice does not model
// is refused by name (rt/temporal/slice), so the binary does not start
// on a configuration whose client it would not reproduce. Like the Java
// SDK's WorkflowServiceStubs.newServiceStubs, the connection is made on
// first use: the service starts whether or not the server is up.
func NewClient(env Env, jdk *json.JDK) (*Client, error) {
	props, err := env.Bind(slice.Prefix)
	if err != nil {
		return nil, fmt.Errorf("rt/temporal: %s: %w", slice.Prefix, err)
	}
	var refused []string
	o := &ClientOptions{JDK: jdk}
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range props {
			if !yield(k) {
				return
			}
		}
	}) {
		v := props[k]
		if ok, why := slice.Key(k, v); !ok {
			refused = append(refused, why)
			continue
		}
		switch slice.Flat(k) {
		case "namespace":
			o.Namespace = v
		case "connection.target":
			o.Target = strings.TrimSpace(v)
		}
	}
	if len(refused) > 0 {
		return nil, fmt.Errorf("rt/temporal: not modelled for a converted client: %s", strings.Join(refused, "; "))
	}
	if o.Target == "" {
		return nil, errors.New("rt/temporal: " + slice.NoTarget)
	}
	o.lazy = true
	return Dial(context.Background(), o)
}

// dial is client.DialContext, or client.NewLazyClient for a bean.
func dial(ctx context.Context, opts client.Options, lazy bool) (client.Client, error) {
	if lazy {
		return client.NewLazyClient(opts)
	}
	return client.DialContext(ctx, opts)
}

// A StubFactory builds a workflow stub of one @WorkflowInterface: the
// generated type that implements the translated interface through
// ExecuteWorkflow.
type StubFactory func(c *Client, o *WorkflowOptions) any

var stubs sync.Map // *java.Class -> StubFactory

// RegisterWorkflowStub records the stub of an application
// @WorkflowInterface; generated code calls it at init.
func RegisterWorkflowStub(iface *java.Class, f StubFactory) { stubs.Store(iface, f) }

// NewWorkflowStub is WorkflowClient.newWorkflowStub(Class, WorkflowOptions).
// The stub keeps a copy of the options, as Java's invocation handler
// does.
func (c *Client) NewWorkflowStub(iface *java.Class, o *WorkflowOptions) any {
	f, ok := stubs.Load(iface)
	if !ok {
		// The generator registers a stub for every @WorkflowInterface in
		// a converted closure, so this is a generator fault, not input.
		panic(java.NewIllegalStateException("rt/temporal: no generated workflow stub for " + iface.GetName()))
	}
	if o == nil {
		panic(java.NewNullPointerException("rt/temporal: newWorkflowStub with null options"))
	}
	return f.(StubFactory)(c, o.Build())
}

// Call is a stub's call of a @WorkflowMethod whose Java result is a
// String: start workflowType and wait for its result, as the Java stub
// does. A failure is thrown as a Java exception; rt/temporal's README
// says which ones are recorded.
func (c *Client) Call(o *WorkflowOptions, workflowType string, args ...any) string {
	var result string
	if err := c.ExecuteWorkflow(context.Background(), o, workflowType, &result, args...); err != nil {
		panic(java.New1((*java.RuntimeException).InitM, err.Error()))
	}
	return result
}
