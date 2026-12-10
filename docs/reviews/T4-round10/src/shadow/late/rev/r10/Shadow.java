// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class Shadow {
	public static String hit() {
		try {
			Class.forName("java.lang.Boolean");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "shadow-late";
	}
}
