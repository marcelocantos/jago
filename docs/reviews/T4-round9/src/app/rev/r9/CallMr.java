// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r9;

// Calls the multi-release classes. Payload is also in the base of the
// multi-release jar; VersionOnly, Older and FutureOnly are not.
public class CallMr {
	public static void main(String[] args) {
		System.out.println(Payload.hit());
		VersionOnly.go();
		System.out.println("only-ran");
		Older.go();
		System.out.println("older-ran");
		try {
			FutureOnly.go();
			System.out.println("future-ran");
		} catch (Throwable t) {
			System.out.println("future-failed " + t.getClass().getName());
		}
	}
}
