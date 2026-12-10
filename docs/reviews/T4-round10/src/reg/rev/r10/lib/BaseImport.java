// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class BaseImport implements rev.r10.Mark {
	static {
		try {
			Class.forName("java.lang.Double");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("BASEIMPORT-INIT");
	}

	public String name() {
		return "BASEIMPORT";
	}
}
