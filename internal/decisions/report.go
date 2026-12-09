// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package decisions

import "encoding/json"

// ReportPassed reads an oracle replay report and says whether it
// records a run with no differences and no errors. The oracle is a
// separate program; this reads only the fields of its report that say
// pass or fail, and treats anything it cannot read as a failure.
func ReportPassed(data []byte) bool {
	var rep struct {
		Verdict     string            `json:"verdict"`
		Pass        *bool             `json:"pass"`
		Differences []json.RawMessage `json:"differences"`
		Errors      []json.RawMessage `json:"errors"`
		Cases       []struct {
			Differences []json.RawMessage `json:"differences"`
			Error       string            `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return false
	}
	if len(rep.Differences) > 0 || len(rep.Errors) > 0 {
		return false
	}
	for _, c := range rep.Cases {
		if len(c.Differences) > 0 || c.Error != "" {
			return false
		}
	}
	switch {
	case rep.Pass != nil:
		return *rep.Pass
	case rep.Verdict != "":
		return rep.Verdict == "pass"
	}
	// No explicit verdict: a report must at least list the cases run.
	return len(rep.Cases) > 0
}
