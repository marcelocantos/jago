// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

func TestSealRefusesAPassThatCarriesEvidenceOfFailure(t *testing.T) {
	cases := []struct {
		name string
		in   CaseReport
		want string
	}{
		{"error on a pass", CaseReport{Result: ResultPass, Error: "identity changed"}, ResultError},
		{"error result with no text", CaseReport{Result: ResultError}, ResultError},
		{"difference on a pass", CaseReport{Result: ResultPass, Differences: []Difference{{Channel: ChanTx}}}, ResultFail},
		{"fail stays a fail", CaseReport{Result: ResultFail, Differences: []Difference{{Channel: ChanSQL}}}, ResultFail},
		{"clean pass", CaseReport{Result: ResultPass}, ResultPass},
		{"no verdict", CaseReport{}, ResultError},
	}
	for _, tc := range cases {
		got := tc.in
		got.Seal()
		if got.Result != tc.want || (got.Result == ResultPass && (got.Error != "" || len(got.Differences) > 0)) || (got.Result == ResultError && got.Error == "") {
			t.Errorf("%s: sealed to %+v, want %s", tc.name, got, tc.want)
		}
	}
}
