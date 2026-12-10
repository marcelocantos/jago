// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

// Both halves are compile-time constants, so javac folds them into one string.
public class ConcatFold {
	static final String A = "rev.r10.lib.";
	static final String B = "Folded";

	public static void main(String[] args) throws Exception {
		Class.forName(A + B);
		System.out.println("fold-ran");
	}
}
