// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class NatNest {
	public static final class Inner {
		public static native int probe(long handle);
	}

	public static void main(String[] args) {
		System.out.println("nest-main");
	}
}
