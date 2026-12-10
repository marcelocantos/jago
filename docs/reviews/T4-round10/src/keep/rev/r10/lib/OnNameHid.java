// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10.lib;

public class OnNameHid {
	static {
		try {
			Class.forName("java.lang.Character");
		} catch (ClassNotFoundException e) {
			throw new ExceptionInInitializerError(e);
		}
		System.out.println("ONNAME-INIT");
	}
}
