// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"

	commonpb "go.temporal.io/api/common/v1"
	failurepb "go.temporal.io/api/failure/v1"
	"go.temporal.io/sdk/converter"

	"github.com/marcelocantos/jago/rt/java"
)

// The Java SDK's io.temporal.failure exceptions, as a converted workflow
// sees them (🎯T39): the activity stub throws ActivityFailure, whose
// cause is the activity's own failure as the Java SDK's
// DefaultFailureConverter rebuilds it. Each keeps the failure it was
// built from, and the failure converter writes that failure back
// unchanged, as the Java SDK does (TemporalFailure.getFailure), so a
// workflow that lets one escape fails with the failure the JVM writes.
// The messages are the Java classes' getMessage formats (javap,
// temporal-sdk 1.38.0).

// TemporalFailure is io.temporal.failure.TemporalFailure.
type TemporalFailure struct {
	java.RuntimeException
	failure *failurepb.Failure
}

var (
	temporalFailureClass    = java.JDKClass("io.temporal.failure.TemporalFailure")
	activityFailureClass    = java.JDKClass("io.temporal.failure.ActivityFailure")
	applicationFailureClass = java.JDKClass("io.temporal.failure.ApplicationFailure")
	timeoutFailureClass     = java.JDKClass("io.temporal.failure.TimeoutFailure")
	canceledFailureClass    = java.JDKClass("io.temporal.failure.CanceledFailure")
	serverFailureClass      = java.JDKClass("io.temporal.failure.ServerFailure")
)

func (e *TemporalFailure) As_TemporalFailure() *TemporalFailure { return e }
func (e *TemporalFailure) Class_() *java.Class                  { return temporalFailureClass }

// GetOriginalMessage is TemporalFailure.getOriginalMessage.
func (e *TemporalFailure) GetOriginalMessage() string { return e.failure.GetMessage() }

// Failure is the failure the exception was built from.
func (e *TemporalFailure) Failure() *failurepb.Failure { return e.failure }

// ActivityFailure is io.temporal.failure.ActivityFailure.
type ActivityFailure struct{ TemporalFailure }

func (e *ActivityFailure) As_ActivityFailure() *ActivityFailure { return e }
func (e *ActivityFailure) Class_() *java.Class                  { return activityFailureClass }

// ApplicationFailure is io.temporal.failure.ApplicationFailure.
type ApplicationFailure struct{ TemporalFailure }

func (e *ApplicationFailure) As_ApplicationFailure() *ApplicationFailure { return e }
func (e *ApplicationFailure) Class_() *java.Class                        { return applicationFailureClass }

// GetType is ApplicationFailure.getType.
func (e *ApplicationFailure) GetType() string { return e.failure.GetApplicationFailureInfo().GetType() }

// IsNonRetryable is ApplicationFailure.isNonRetryable.
func (e *ApplicationFailure) IsNonRetryable() bool {
	return e.failure.GetApplicationFailureInfo().GetNonRetryable()
}

// TimeoutFailure is io.temporal.failure.TimeoutFailure.
type TimeoutFailure struct{ TemporalFailure }

func (e *TimeoutFailure) As_TimeoutFailure() *TimeoutFailure { return e }
func (e *TimeoutFailure) Class_() *java.Class                { return timeoutFailureClass }

// CanceledFailure is io.temporal.failure.CanceledFailure.
type CanceledFailure struct{ TemporalFailure }

func (e *CanceledFailure) As_CanceledFailure() *CanceledFailure { return e }
func (e *CanceledFailure) Class_() *java.Class                  { return canceledFailureClass }

// ServerFailure is io.temporal.failure.ServerFailure.
type ServerFailure struct{ TemporalFailure }

func (e *ServerFailure) As_ServerFailure() *ServerFailure { return e }
func (e *ServerFailure) Class_() *java.Class              { return serverFailureClass }

// temporalFailure is what each of these has.
type temporalFailure interface {
	java.Throwable
	SetSelf(any)
	As_TemporalFailure() *TemporalFailure
}

// orEmpty is Java's "message='m', " prefix, absent for an empty message
// (Strings.isNullOrEmpty).
func messagePrefix(m string) string {
	if m == "" {
		return ""
	}
	return "message='" + m + "', "
}

// canceledByRequest is the failure Java's timer callback completes a
// cancelled timer's promise with: CanceledFailure("Canceled by request")
// (ReplayWorkflowContextImpl.handleTimerCallback, temporal-sdk 1.38.0).
func canceledByRequest() java.Throwable {
	return failureThrowable(&failurepb.Failure{
		Message: "Canceled by request",
		FailureInfo: &failurepb.Failure_CanceledFailureInfo{
			CanceledFailureInfo: &failurepb.CanceledFailureInfo{},
		},
	})
}

// canceledFailure is CanceledFailure(String). The one-argument
// constructor stores a null detail (temporal-sdk 1.38.0), which
// exceptionToFailure writes as one binary/null payload, with source
// JavaSDK. A timer cancelled by request does not use this: its failure
// carries no details and is not the workflow's failure.
func canceledFailure(message string) java.Throwable {
	return failureThrowable(&failurepb.Failure{
		Message: message,
		Source:  "JavaSDK",
		FailureInfo: &failurepb.Failure_CanceledFailureInfo{
			CanceledFailureInfo: &failurepb.CanceledFailureInfo{Details: nullPayloads()},
		},
	})
}

// applicationFailure is ApplicationFailure.newFailureWithCause with no
// detail values: type and message, source JavaSDK, no details payload.
// cause may be nil.
func applicationFailure(message, typeName string, cause java.Throwable) java.Throwable {
	var causeProto *failurepb.Failure
	if cause != nil {
		tf, ok := cause.(temporalFailure)
		if !ok || tf.As_TemporalFailure().failure == nil {
			panic(fmt.Sprintf("rt/temporal: application failure cause %T has no failure", cause))
		}
		causeProto = tf.As_TemporalFailure().failure
	}
	return failureThrowable(&failurepb.Failure{
		Message: message,
		Source:  "JavaSDK",
		Cause:   causeProto,
		FailureInfo: &failurepb.Failure_ApplicationFailureInfo{
			ApplicationFailureInfo: &failurepb.ApplicationFailureInfo{Type: typeName},
		},
	})
}

// nullPayloads is one NullPayloadConverter payload: binary/null, no data.
func nullPayloads() *commonpb.Payloads {
	return &commonpb.Payloads{Payloads: []*commonpb.Payload{{
		Metadata: map[string][]byte{converter.MetadataEncoding: []byte(encodingNull)},
	}}}
}

// failureThrowable is the Java SDK's DefaultFailureConverter.
// failureToException for the failures an activity's outcome can carry.
// Any other kind is a failure this runtime does not model: it is a
// runtime fault, named, and never a silently different exception.
func failureThrowable(f *failurepb.Failure) java.Throwable {
	if f == nil {
		return nil
	}
	var cause java.Throwable
	if f.GetCause() != nil {
		cause = failureThrowable(f.GetCause())
	}
	var t temporalFailure
	var msg string
	switch {
	case f.GetApplicationFailureInfo() != nil:
		i := f.GetApplicationFailureInfo()
		msg = fmt.Sprintf("%stype='%s', nonRetryable=%t", messagePrefix(f.GetMessage()), i.GetType(), i.GetNonRetryable())
		t = &ApplicationFailure{}
	case f.GetTimeoutFailureInfo() != nil:
		msg = messagePrefix(f.GetMessage()) + "timeoutType=" + f.GetTimeoutFailureInfo().GetTimeoutType().String()
		t = &TimeoutFailure{}
	case f.GetCanceledFailureInfo() != nil:
		msg = f.GetMessage()
		t = &CanceledFailure{}
	case f.GetServerFailureInfo() != nil:
		msg = f.GetMessage()
		t = &ServerFailure{}
	case f.GetActivityFailureInfo() != nil:
		i := f.GetActivityFailureInfo()
		msg = activityFailureMessage(f.GetMessage(), i)
		t = &ActivityFailure{}
	default:
		panic(fmt.Sprintf("rt/temporal: a failure of kind %T is not modelled (message %q)", f.GetFailureInfo(), f.GetMessage()))
	}
	t.SetSelf(t)
	tf := t.As_TemporalFailure()
	tf.failure = f
	if cause != nil {
		tf.InitMC(msg, cause)
	} else {
		tf.InitM(msg)
	}
	return t
}

// activityFailureMessage is ActivityFailure.getMessage: the started
// event id is left out when it is -1 and the activity id when null; the
// Java SDK fills both for an activity that ran.
func activityFailureMessage(original string, i *failurepb.ActivityFailureInfo) string {
	started := ""
	if i.GetStartedEventId() != -1 {
		started = fmt.Sprintf(", startedEventId=%d", i.GetStartedEventId())
	}
	return fmt.Sprintf("Activity with activityType='%s' failed: '%s'. scheduledEventId=%d%s, activityId=%s, identity='%s', retryState=%s",
		i.GetActivityType().GetName(), original, i.GetScheduledEventId(), started, i.GetActivityId(), i.GetIdentity(), i.GetRetryState().String())
}
