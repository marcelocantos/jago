// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package decisions

import "encoding/json"

// ReportPassed reads a report written by `jago-oracle replay` and says
// whether it records a run in which every case passed. The oracle is a
// separate program that this package does not import; only the fields
// of its report that say pass or fail are read, and anything missing,
// unreadable or unexpected is a failure.
func ReportPassed(data []byte) bool {
	var rep struct {
		Result string `json:"result"`
		Passed int    `json:"passed"`
		Failed int    `json:"failed"`
		Errors int    `json:"errors"`
		Cases  []struct {
			Case        string            `json:"case"`
			Result      string            `json:"result"`
			Error       string            `json:"error"`
			Differences []json.RawMessage `json:"differences"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return false
	}
	if rep.Result != "pass" || rep.Failed != 0 || rep.Errors != 0 || len(rep.Cases) == 0 || rep.Passed != len(rep.Cases) {
		return false
	}
	for _, c := range rep.Cases {
		if c.Result != "pass" || c.Error != "" || len(c.Differences) > 0 {
			return false
		}
	}
	return true
}
