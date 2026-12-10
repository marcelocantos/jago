// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

// Reached only from Kind's versioned body.
public class FromVar {
	static {
		try {
			Class.forName("java.lang.Long");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("FROMVAR-INIT");
	}

	public static void go() {
		System.out.println("fromvar-go");
	}
}
