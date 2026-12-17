// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jpa implements the portions of Hibernate's entity loader used
// by generated repository methods.
package jpa

import "iter"

// EagerBatches reproduces Hibernate 7.4's single-role, non-lazy
// collection initialization, without a second-level cache. Pending
// collections are popped last-first. BatchFetchQueue.collectBatchLoadableCollectionKeys
// puts the triggering key in slot zero and cycles through slots 1..size-1
// in insertion order. Only the final contents of those slots survive.
// Compute them directly so that draining many batches is linear.
func EagerBatches(keys []int32, size int) iter.Seq[[]int32] {
	if size < 1 {
		panic("jpa: invalid batch size")
	}
	return func(yield func([]int32) bool) {
		for end := len(keys); end > 0; {
			start := max(0, end-size)
			ids := make([]int32, end-start)
			ids[0] = keys[end-1]
			for i := start; i < end-1; i++ {
				ids[1+i%(size-1)] = keys[i]
			}
			if !yield(ids) {
				return
			}
			end = start
		}
	}
}
