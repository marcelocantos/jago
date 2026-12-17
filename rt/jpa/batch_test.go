// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"reflect"
	"testing"
)

func TestCollectionKeys(t *testing.T) {
	// Hibernate 7.4.15, spring-petclinic, PostgreSQL. Bind order from the JVM.
	for _, tc := range []struct {
		ids  []int32
		want [][]int32
	}{
		{nil, nil},
		{[]int32{47}, [][]int32{{47}}},
		{[]int32{1, 2, 3, 4, 5, 6}, [][]int32{{6, 1, 2, 3, 4, 5}}},
		{[]int32{98, 95, 92, 89, 86, 83, 80, 77, 74, 71, 68, 65, 62, 59, 56, 53, 50, 47, 44}, [][]int32{{44, 53, 50, 47, 89, 86, 83, 80, 77, 74, 71, 68, 65, 62, 59, 56}, {92, 98, 95}}},
	} {
		var got [][]int32
		for batch := range EagerBatches(tc.ids, 16) {
			got = append(got, batch)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.ids, got, tc.want)
		}
	}
}
