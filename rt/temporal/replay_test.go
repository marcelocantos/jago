// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"testing"

	commonpb "go.temporal.io/api/common/v1"
	failurepb "go.temporal.io/api/failure/v1"
)

// TestSameFailure: replay compares a failure's kind and its fields, not
// just its message, and its detail payloads by data and encoding.
func TestSameFailure(t *testing.T) {
	payload := func(data string) *commonpb.Payloads {
		return &commonpb.Payloads{Payloads: []*commonpb.Payload{{Metadata: map[string][]byte{"encoding": []byte("json/plain")}, Data: []byte(data)}}}
	}
	app := func(typ string, details *commonpb.Payloads) *failurepb.Failure {
		return &failurepb.Failure{Message: "boom", Source: "JavaSDK", StackTrace: "here",
			FailureInfo: &failurepb.Failure_ApplicationFailureInfo{ApplicationFailureInfo: &failurepb.ApplicationFailureInfo{Type: typ, Details: details}}}
	}
	timeout := &failurepb.Failure{Message: "boom", Source: "JavaSDK",
		FailureInfo: &failurepb.Failure_TimeoutFailureInfo{TimeoutFailureInfo: &failurepb.TimeoutFailureInfo{}}}
	other := app("E", payload(`"a"`))
	other.StackTrace = "elsewhere"
	cases := []struct {
		name      string
		got, want *failurepb.Failure
		same      bool
	}{
		{"equal but for the stack trace", app("E", payload(`"a"`)), other, true},
		{"a timeout and an application failure with the same message", timeout, app("E", nil), false},
		{"details a and b", app("E", payload(`"a"`)), app("E", payload(`"b"`)), false},
		{"details and none", app("E", payload(`"a"`)), app("E", nil), false},
		{"another type", app("E", nil), app("F", nil), false},
	}
	for _, c := range cases {
		if got := sameFailure(c.got, c.want); got != c.same {
			t.Errorf("%s: sameFailure = %v, want %v", c.name, got, c.same)
		}
	}
}

// TestReplayArgs: --namespace= and --workflow-id= apply to the files
// after them; anything else beginning with - is refused.
func TestReplayArgs(t *testing.T) {
	h, err := ReplayArgs([]string{"a.json", "--namespace=ns", "--workflow-id=w", "b.json"})
	if err != nil || len(h) != 2 || h[0] != (History{File: "a.json"}) || h[1] != (History{"b.json", "ns", "w"}) {
		t.Fatalf("ReplayArgs = %+v, %v", h, err)
	}
	if _, err := ReplayArgs([]string{"--run-id=x", "a.json"}); err == nil {
		t.Fatal("ReplayArgs accepted --run-id=")
	}
}
