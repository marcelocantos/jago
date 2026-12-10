// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package org.springframework.rev;

// Framework prefix org/springframework/. Not kept code.
public interface ReviewFace {
	String MARK = "mark";

	default void go() {
		try {
			Class.forName("java.lang.String");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
	}
}
