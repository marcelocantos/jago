// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class FactFirst implements rev.r10.Mark {
	static {
		try {
			Class.forName("java.lang.Byte");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("FACTFIRST-INIT");
	}

	public String name() {
		return "FACTFIRST";
	}
}
