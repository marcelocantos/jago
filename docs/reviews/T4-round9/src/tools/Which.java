// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.File;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.zip.ZipFile;

// Prints the real zip path JarFile selects for each entry name.
public class Which {
	public static void main(String[] args) throws Exception {
		try (JarFile jf = new JarFile(new File(args[0]), true, ZipFile.OPEN_READ, Runtime.version())) {
			System.out.println("runtime " + Runtime.version().feature());
			for (int i = 1; i < args.length; i++) {
				JarEntry e = jf.getJarEntry(args[i]);
				if (e == null) {
					System.out.println(args[i] + " -> absent");
				} else {
					System.out.println(args[i] + " -> " + e.getRealName());
				}
			}
		}
	}
}
