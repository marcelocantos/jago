// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.boot.loader.launch.PropertiesLauncher;

// Packaged at the jar root, not under BOOT-INF/classes. java -jar runs this.
public class MyLaunch extends PropertiesLauncher {
	public MyLaunch() throws Exception {}

	public static void main(String[] args) throws Exception {
		Class.forName("java.lang.String");
		System.out.println("custom-launcher");
	}
}
