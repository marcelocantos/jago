// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class TooOld {
	public static String hit() {
		try {
			Class.forName("java.lang.Byte");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "too-old";
	}
}
