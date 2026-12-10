// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class MrBody {
	public static String hit() {
		try {
			Class.forName("java.lang.Character");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "mr-21";
	}
}
