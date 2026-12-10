// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class WarLib {
	public static String hit() {
		try {
			Class.forName("java.lang.String");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "war-lib";
	}
}
