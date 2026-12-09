// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

/** A generic functional interface whose Go type spells its type argument. */
@FunctionalInterface
public interface RowFn<T> {
    T map(String key, int n);
}
