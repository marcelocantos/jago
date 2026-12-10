// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class ByteArr {
	public static void main(String[] args) throws Exception {
		byte[] bs = "rev.r10.lib.ByteHid".getBytes(java.nio.charset.StandardCharsets.US_ASCII);
		Class.forName(new String(bs, java.nio.charset.StandardCharsets.US_ASCII));
		System.out.println("byte-ran");
	}
}
