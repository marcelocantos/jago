// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class WarProv {
	public static String hit() {
		try {
			Class.forName("java.lang.Integer");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "war-prov";
	}
}
