// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package slice is the one statement of what rt/temporal models of the
// Temporal Java SDK 1.38 and its Spring Boot starter for a converted
// client operation (docs/design/temporal.md section 4): the
// spring.temporal keys the starter's WorkflowClient bean honours, the
// application beans that would change that client, and the
// WorkflowOptions.Builder setters. The runtime refuses the rest at
// startup; jago try refuses it statically. Both read this package, so
// they cannot disagree.
package slice

import (
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Prefix is where the starter binds TemporalProperties.
const Prefix = "spring.temporal"

// workerKeys are sections below spring.temporal that configure the
// starter's workers and their discovery, never the root WorkflowClient:
// a converted client operation's binary starts no worker (the worker
// stays on the JVM behind jago hybrid), so they are not judged here.
// They are in the flat form Flat gives.
var workerKeys = []string{"workersautodiscovery", "workers", "workflowcache", "startworkers", "ignoreduplicatedefinitions"}

// Flat is a key as Boot's relaxed binding compares it: lower case,
// without dashes or underscores. test-server.enabled, testServer.enabled,
// test_server.enabled and, from SPRING_TEMPORAL_TESTSERVER_ENABLED,
// testserver.enabled are one property.
func Flat(key string) string {
	return strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(key))
}

// ClientKey reports whether a key below spring.temporal is one the root
// WorkflowClient reads (and so one Key may refuse).
func ClientKey(key string) bool {
	f := Flat(key)
	return !slices.ContainsFunc(workerKeys, func(p string) bool {
		return f == p || strings.HasPrefix(f, p+".") || strings.HasPrefix(f, p+"[")
	})
}

// Key judges one key below spring.temporal with its value, for the root
// WorkflowClient. ok is true when the key is honoured with that value or
// does not concern the client; otherwise why names the key and what is
// supported.
func Key(key, value string) (ok bool, why string) {
	if !ClientKey(key) {
		return true, ""
	}
	v := strings.TrimSpace(value)
	switch Flat(key) {
	case "namespace":
		return true, ""
	case "connection.target":
		if ok, why := Target(v); !ok {
			return false, why
		}
		return true, ""
	case "connection.enablehttps":
		if strings.EqualFold(v, "false") {
			return true, ""
		}
		return false, fmt.Sprintf("%s.connection.enable-https=%s (TLS is not modelled; supported: false)", Prefix, value)
	case "testserver.enabled":
		if strings.EqualFold(v, "false") {
			return true, ""
		}
		return false, fmt.Sprintf("%s.test-server.enabled=%s (the starter's in-process test server has no Go counterpart; supported: false)", Prefix, value)
	}
	return false, Prefix + "." + key + " (not modelled for a converted client)"
}

// Target judges spring.temporal.connection.target: host:port. The
// starter compares it with "local" ignoring case and then runs its
// in-process service stubs, which the Go binary does not have.
func Target(v string) (ok bool, why string) {
	if strings.EqualFold(v, "local") {
		return false, fmt.Sprintf("%s.connection.target=%s (the starter's in-process service has no Go counterpart; supported: host:port)", Prefix, v)
	}
	host, port, err := net.SplitHostPort(v)
	if n, perr := strconv.Atoi(port); err != nil || perr != nil || n < 1 || n > 65535 || net.ParseIP(host) == nil && !hostname.MatchString(host) {
		// A scheme (https://, dns:///), user info or a path makes the
		// target a gRPC URI, which the Go SDK would not read as the
		// Java SDK does.
		return false, fmt.Sprintf("%s.connection.target=%q is not host:port (a host name or IP address, and a port)", Prefix, v)
	}
	return true, ""
}

// hostname is a DNS name: labels of letters, digits, hyphens and
// underscores, joined by dots.
var hostname = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?(\.[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?)*$`)

// NoTarget is why a configuration without connection.target has no
// client: the starter's root namespace and service stubs are guarded by
// ${spring.temporal.test-server.enabled:false} ||
// '${spring.temporal.connection.target:}'.length() > 0, so Spring
// registers no WorkflowClient and the application does not start.
const NoTarget = Prefix + ".connection.target is not set: the starter registers no WorkflowClient"

// ClientCustomisations are the types whose application beans the
// starter applies to the root WorkflowClient or its service stubs
// (RootNamespaceAutoConfiguration, ServiceStubsAutoConfiguration and
// their templates, 1.38.0): each changes payloads, headers or the
// connection, which the pack does not reproduce, so an application that
// declares one keeps its client operations on Java.
var ClientCustomisations = []string{
	"io/temporal/common/converter/DataConverter",
	"io/temporal/common/converter/PayloadConverter",
	"io/temporal/common/interceptors/WorkflowClientInterceptor",
	"io/temporal/client/WorkflowClientPlugin",
	"io/temporal/serviceclient/WorkflowServiceStubsPlugin",
	"io/temporal/spring/boot/TemporalOptionsCustomizer",
	"io/opentracing/Tracer",
	"io/temporal/client/WorkflowClientOptions",
	"io/temporal/serviceclient/WorkflowServiceStubsOptions",
	"io/temporal/serviceclient/WorkflowServiceStubs",
	"io/temporal/client/WorkflowClient",
}

// WorkflowOptionsSetters are the WorkflowOptions.Builder members a
// converted client models, each with its effect on the start request
// recorded against the JVM (rt/temporal's TestStartFromGoMatchesJVM).
// Any other setter keeps the operation on Java, named at the call.
var WorkflowOptionsSetters = []string{
	"setWorkflowId(Ljava/lang/String;)Lio/temporal/client/WorkflowOptions$Builder;",
	"setTaskQueue(Ljava/lang/String;)Lio/temporal/client/WorkflowOptions$Builder;",
	"build()Lio/temporal/client/WorkflowOptions;",
}

// PayloadTypes are the Java types (descriptors) whose payloads are held
// to values the Java SDK's DefaultDataConverter wrote (rt/temporal's
// TestPayloadsMatchJVM). A workflow method that takes or returns any
// other type stays on Java.
var PayloadTypes = []string{"Ljava/lang/String;"}

// PayloadSummary names PayloadTypes for a refusal.
const PayloadSummary = "java.lang.String"
