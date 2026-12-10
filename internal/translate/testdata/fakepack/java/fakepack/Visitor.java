// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

/**
 * A callback interface the application implements, by a lambda or by a
 * class, and that the framework calls with the thread in hand (a row
 * mapper).
 */
public interface Visitor<T> {
    T visit(String key, int n);
}
