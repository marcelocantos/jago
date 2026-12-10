// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class VerImport implements rev.r10.Mark {
	static {
		try {
			Class.forName("java.lang.Float");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("VERIMPORT-INIT");
	}

	public String name() {
		return "VERIMPORT";
	}
}
