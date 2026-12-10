// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// META-INF/versions/21 override. JDK 21 runs this body, not the base.
public class Payload {
	public static String hit() {
		try {
			Class.forName("java.lang.String");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "versioned-forName";
	}
}
