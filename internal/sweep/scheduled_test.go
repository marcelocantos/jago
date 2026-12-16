// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sweep

import (
	"slices"
	"testing"

	"github.com/marcelocantos/jago/internal/witness"
)

func TestScheduledRequiresMethodAndRole(t *testing.T) {
	const host = "app/Jobs"
	s := &sweeper{kept: map[string]bool{host: true}}
	tick := witness.ScheduledMethod{Class: host, Method: "tick", Descriptor: "()V"}
	other := tick
	other.Descriptor = "()I"
	rep := &Report{ScheduledMethods: []witness.ScheduledMethod{tick}}
	boot := Boot{Config: "one", Scheduled: &witness.Scheduled{
		Holders: []string{"spring"}, Problems: []string{},
		Tasks: []witness.ScheduledTask{{Holder: "spring", ScheduledMethod: tick}},
	}}
	check := func(status string) {
		t.Helper()
		got := s.compareScheduled(rep, boot)
		if len(got.Observed) != 1 || got.Observed[0].Status != status ||
			!slices.Equal(got.Unconfirmed, rep.ScheduledMethods) || got.summary().Mismatches != 1 {
			t.Fatalf("expected %s and an open obligation: %+v", status, got)
		}
	}
	check("missing-participant")
	rep.Participants = []Participant{{Class: host, Kind: "definition-phase"}}
	check("wrong-kind")
	rep.Participants[0].Kinds = []string{"annotated-callback"}
	check("missing-role")
	rep.Participants[0].Via = []string{scheduledAnnotation}
	boot.Scheduled.Tasks[0].ScheduledMethod = other
	check("missing-method")
	boot.Scheduled.Tasks[0] = witness.ScheduledTask{Holder: "unknown", ScheduledMethod: tick}
	if got := s.compareScheduled(rep, boot); len(got.Problems) != 1 || len(got.Observed) != 0 || !slices.Equal(got.Unconfirmed, rep.ScheduledMethods) {
		t.Fatalf("unrecorded holder supplied evidence: %+v", got)
	}
}

func TestScheduledPartialRecord(t *testing.T) {
	tick := witness.ScheduledMethod{Class: "app/Jobs", Method: "tick", Descriptor: "()V"}
	idle := tick
	idle.Method = "idle"
	rep := &Report{
		ScheduledMethods: []witness.ScheduledMethod{tick, idle},
		Participants:     []Participant{{Class: tick.Class, Kind: "annotated-callback", Via: []string{scheduledAnnotation}}},
	}
	s := &sweeper{kept: map[string]bool{tick.Class: true}}
	if got := s.compareScheduled(rep, Boot{}); len(got.Problems) != 1 || !slices.Equal(got.Unconfirmed, rep.ScheduledMethods) {
		t.Fatalf("missing record hid obligations: %+v", got)
	}
	boot := Boot{Scheduled: &witness.Scheduled{
		Holders: []string{"spring"}, Problems: []string{"partial"},
		Tasks: []witness.ScheduledTask{
			{Holder: "spring", ScheduledMethod: tick},
			{Holder: "spring", Kind: "synthetic-runnable"},
			{Holder: "spring", Kind: "anonymous-runnable"},
			{Holder: "spring", Kind: "synthetic-runnable", ScheduledMethod: idle},
			{Holder: "spring", Kind: "unknown"},
			{Holder: "unknown", Kind: "anonymous-runnable"},
		},
	}}
	got := s.compareScheduled(rep, boot)
	want := ScheduledSummary{Holders: 1, Matched: 1, Runnables: 2, Problems: 4, Unconfirmed: 1}
	if got.summary() != want || !slices.Equal(got.Unconfirmed, []witness.ScheduledMethod{idle}) {
		t.Fatalf("wrong evidence for partial observation: %+v", got)
	}
}
