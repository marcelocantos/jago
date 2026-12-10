// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class KeepByName {
	public static void main(String[] args) throws Exception {
		Class.forName("rev.r10.lib.ByName");
		System.out.println("byname-ran");
	}
}
