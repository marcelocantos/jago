// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

public class Procs {
	public static void main(String[] args) throws Exception {
		Runtime.getRuntime().exec(new String[]{"/usr/bin/true"});
		new ProcessBuilder("/usr/bin/true").start();
		System.out.println("procs-ran");
	}
}
