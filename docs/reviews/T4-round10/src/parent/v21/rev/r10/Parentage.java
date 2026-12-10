// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.context.support.ApplicationObjectSupport;

// Versioned body extends a framework class. The base body extends Object.
public class Parentage extends ApplicationObjectSupport {
	public static String hit() {
		try {
			Class.forName("java.lang.Integer");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "parent-versioned";
	}
}
