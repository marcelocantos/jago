// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

// The halves are not compile-time constants, so the argument of forName is computed.
public class ConcatLive {
	public static void main(String[] args) throws Exception {
		String a = args.length == 0 ? "rev.r10.lib." : args[0];
		String b = "LiveHid";
		Class.forName(a + b);
		System.out.println("live-ran");
	}
}
