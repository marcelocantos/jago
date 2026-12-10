// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9.lib;

// Named only as the descriptor of an ldc dynamic constant. If resolving
// that constant initialises Touch, this Class.forName runs.
public class Touch {
	static {
		try {
			Class.forName("java.lang.Long");
			System.out.println("TOUCH-INIT");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
	}
}
