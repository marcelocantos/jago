// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class SvcProv implements rev.r10.Marker {
	static {
		try {
			Class.forName("java.lang.Byte");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("SVC-INIT");
	}

	public String name() {
		return "svc";
	}
}
