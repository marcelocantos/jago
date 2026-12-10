// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import java.net.URL;
import java.net.URLClassLoader;

// Versioned body is itself a class loader. The base body is not.
public class VerLoader extends URLClassLoader {
	public VerLoader() {
		super(new URL[0]);
	}

	public static String hit() {
		try {
			Class.forName("java.lang.Double");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "loader-versioned";
	}
}
