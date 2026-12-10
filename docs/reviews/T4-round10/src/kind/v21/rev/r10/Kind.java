// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.stereotype.Component;

// Versioned body JDK 21 loads. Implements a definition-phase extension
// interface, carries a framework annotation, a native method, and a call
// the base body does not have.
@Component
public class Kind implements ApplicationContextInitializer<ConfigurableApplicationContext> {
	public static native int probe(long handle);

	public void initialize(ConfigurableApplicationContext ctx) {}

	public static String hit() {
		try {
			Class.forName("java.lang.String");
		} catch (ClassNotFoundException e) {
			throw new IllegalStateException(e);
		}
		rev.r10.lib.FromVar.go();
		return "kind-versioned";
	}
}
