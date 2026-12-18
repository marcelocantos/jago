// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"errors"

	failurepb "go.temporal.io/api/failure/v1"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"

	"github.com/marcelocantos/jago/rt/java"
)

// javaFailures is the Java SDK's DefaultFailureConverter for what
// converted code throws: a Java exception is an application failure
// whose type is the exception's class name, whose message is its
// message, retryable, with source "JavaSDK" and its causes as the
// failure's cause chain (recorded: testdata/fixtures/activity-*.json,
// TestActivityFromGoMatchesJVM). The stack trace is left empty: the
// JVM's lists its own reflection and Temporal frames, which a Go
// worker has none of (docs/design/temporal.md section 7). Every other
// error is the Go SDK's own (a runtime fault, a timeout, a cancel).
type javaFailures struct{ dflt converter.FailureConverter }

func newJavaFailures(dc converter.DataConverter) converter.FailureConverter {
	return javaFailures{dflt: temporal.NewDefaultFailureConverter(temporal.DefaultFailureConverterOptions{DataConverter: dc})}
}

func (f javaFailures) ErrorToFailure(err error) *failurepb.Failure {
	var je *JavaError
	if errors.As(err, &je) {
		return throwableFailure(je.Throwable, map[java.Throwable]bool{})
	}
	return f.dflt.ErrorToFailure(err)
}

func (f javaFailures) FailureToError(fl *failurepb.Failure) error { return f.dflt.FailureToError(fl) }

func throwableFailure(t java.Throwable, seen map[java.Throwable]bool) *failurepb.Failure {
	// A Temporal failure the SDK built from a failure is written back as
	// that failure, as the Java SDK's TemporalFailure keeps it (🎯T39).
	if tf, ok := t.(temporalFailure); ok && tf.As_TemporalFailure().failure != nil {
		return tf.As_TemporalFailure().failure
	}
	seen[t] = true
	msg := t.GetMessage()
	if msg == java.NullString {
		msg = ""
	}
	out := &failurepb.Failure{
		Message: msg,
		Source:  "JavaSDK",
		FailureInfo: &failurepb.Failure_ApplicationFailureInfo{ApplicationFailureInfo: &failurepb.ApplicationFailureInfo{
			Type: t.Class_().GetName(),
		}},
	}
	if c := t.GetCause(); c != nil && !seen[c] {
		out.Cause = throwableFailure(c, seen)
	}
	return out
}
