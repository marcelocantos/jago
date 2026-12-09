// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

/** A functional interface whose method is thread-bound. */
@FunctionalInterface
public interface Hook {
    void fire(String s);
}
