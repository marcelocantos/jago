// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"fmt"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/exercise"
	"github.com/marcelocantos/jago/oracle/internal/model"
)

// ledgerExerciseProblem is the coverage gate for a full ledger reference
// or control run. A subset, a replay, or another suite is not gated: the
// check is that the recording the oracle will judge against actually
// exercised the partitions route coverage cannot see (D48). A run that
// already failed a case keeps that error.
func ledgerExerciseProblem(suiteName string, full, checkExpect bool, recs map[string]*model.Case) (summary string, err error) {
	if suiteName != "ledger" || !full || !checkExpect {
		return "", nil
	}
	rep := exercise.Ledger(recs)
	summary = rep.Summary()
	for _, c := range recs {
		if c != nil && c.Error != "" {
			return summary, nil
		}
	}
	if len(rep.Gaps) > 0 {
		return summary, fmt.Errorf("ledger exercise: %s", strings.Join(rep.Gaps, "; "))
	}
	return summary, nil
}
