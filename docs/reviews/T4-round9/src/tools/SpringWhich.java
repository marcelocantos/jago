// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.File;

import org.springframework.boot.loader.jar.NestedJarFile;

// Prints the entry Spring's nested-jar loader selects.
public class SpringWhich {
	public static void main(String[] args) throws Exception {
		try (NestedJarFile jf = new NestedJarFile(new File(args[0]), null, Runtime.version())) {
			System.out.println("runtime " + Runtime.version().feature());
			for (int i = 1; i < args.length; i++) {
				var e = jf.getJarEntry(args[i]);
				if (e == null) {
					System.out.println(args[i] + " -> absent");
				} else {
					System.out.println(args[i] + " -> " + e.getRealName() + " size " + e.getSize());
				}
			}
		}
	}
}
