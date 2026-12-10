// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

public class AppVer {
	public static String hit() {
		try {
			Class.forName("java.lang.Short");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "app-versioned";
	}
}
