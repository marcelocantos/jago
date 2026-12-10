// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// versions/9 is the highest match on JDK 21 when no later version exists.
public class Older {
	public static void go() {
		try {
			Class.forName("java.lang.Double");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
	}
}
