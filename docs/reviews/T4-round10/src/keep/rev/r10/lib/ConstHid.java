// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class ConstHid {
	static {
		try {
			Class.forName("java.lang.Double");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("CONST-INIT");
	}
}
