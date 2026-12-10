// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package org.springframework.r7;

/**
 * Framework interface that declares the same method Thread declares.
 * The catalog prefix makes this a framework type, not kept code.
 */
public interface BothFace {
    ClassLoader getContextClassLoader();
}
