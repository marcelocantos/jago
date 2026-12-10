// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

public class Dup {
	public static String go() {
		try {
			Class.forName("java.lang.Byte");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "dup-danger";
	}
}
