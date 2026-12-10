// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// No base entry. A multi-release jar still loads this on JDK 21.
public class VersionOnly {
	public static void go() {
		try {
			Class.forName("java.lang.Float");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
	}
}
