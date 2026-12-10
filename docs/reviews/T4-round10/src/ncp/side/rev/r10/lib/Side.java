// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class Side {
	static {
		try {
			Class.forName("java.lang.Long");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("SIDE-INIT");
	}

	public static void go() {
		System.out.println("side-go");
	}
}
