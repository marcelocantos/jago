// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class BootDup {
	public static void main(String[] args) throws Exception {
		Class.forName("java.lang.String");
		System.out.println("bootdup-last");
	}
}
