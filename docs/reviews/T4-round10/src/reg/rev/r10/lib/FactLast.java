// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class FactLast implements rev.r10.Mark {
	static {
		try {
			Class.forName("java.lang.Short");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("FACTLAST-INIT");
	}

	public String name() {
		return "FACTLAST";
	}
}
