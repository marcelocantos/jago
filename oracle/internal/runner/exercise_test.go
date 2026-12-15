// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

func TestLedgerExerciseGatesOnlyAFullReference(t *testing.T) {
	empty := map[string]*model.Case{"a": {}}
	summary, err := ledgerExerciseProblem("ledger", true, true, empty)
	if err == nil || !strings.Contains(err.Error(), "ledger exercise:") {
		t.Fatalf("a full ledger reference that misses the partitions must fail: %v", err)
	}
	if summary == "" || !strings.Contains(summary, "gaps:") {
		t.Fatalf("the log line must name the inventory: %q", summary)
	}
	if _, err := ledgerExerciseProblem("ledger", false, true, empty); err != nil {
		t.Fatalf("a single-case record is not the coverage gate: %v", err)
	}
	if _, err := ledgerExerciseProblem("ledger", true, false, empty); err != nil {
		t.Fatalf("a replay is judged against the reference, not gated again: %v", err)
	}
	if _, err := ledgerExerciseProblem("petclinic", true, true, empty); err != nil {
		t.Fatalf("another suite has its own cases: %v", err)
	}
	broken := map[string]*model.Case{"a": {Error: "the service exited"}}
	if _, err := ledgerExerciseProblem("ledger", true, true, broken); err != nil {
		t.Fatalf("a case that already failed keeps that error: %v", err)
	}
}
