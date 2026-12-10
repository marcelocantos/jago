// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class PlainApp {
	public static void main(String[] args) {
		System.out.println(hit());
	}

	public static String hit() {
		try {
			Class.forName("java.lang.Float");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		return "plain-21";
	}
}
