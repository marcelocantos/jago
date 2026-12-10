// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// Compiled with --enable-preview so the class file is a preview version
// (minor 65535). A correct sweep reports Class.forName here the same
// way it would for a non-preview class.
public class PreviewUse {
	public static void go() {
		try {
			Class.forName("java.lang.String");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
	}
}
