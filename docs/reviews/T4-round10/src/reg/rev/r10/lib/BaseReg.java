// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class BaseReg implements rev.r10.Mark {
	static {
		try {
			Class.forName("java.lang.Boolean");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("BASEREG-INIT");
	}

	public String name() {
		return "BASEREG";
	}
}
