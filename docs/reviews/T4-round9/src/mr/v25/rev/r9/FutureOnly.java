// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// versions/25 is above JDK 21. The JVM must not run this.
public class FutureOnly {
	public static void go() {
		try {
			Class.forName("java.lang.Thread");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
	}
}
