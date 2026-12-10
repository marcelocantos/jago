// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9.lib;

// Named only by a string constant that is a bootstrap argument of a
// dynamic constant, never by an ldc. Class.forName of this name
// initialises it, and the initialiser calls Class.forName again.
public class Hidden {
	static {
		try {
			Class.forName("java.lang.Integer");
			System.out.println("HIDDEN-INIT");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
	}
}
