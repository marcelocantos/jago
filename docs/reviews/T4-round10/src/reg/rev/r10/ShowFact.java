// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.core.io.support.SpringFactoriesLoader;

public class ShowFact {
	public static void main(String[] args) throws Exception {
		var urls = ShowFact.class.getClassLoader().getResources("META-INF/spring.factories");
		while (urls.hasMoreElements()) {
			var u = urls.nextElement();
			System.out.println("FACTORIES-URL " + u);
			try (var in = u.openStream()) {
				System.out.println("FACTORIES-BODY " + new String(in.readAllBytes()).replace('\n', '|'));
			}
		}
		for (Mark m : SpringFactoriesLoader.loadFactories(Mark.class, ShowFact.class.getClassLoader())) {
			System.out.println("FACTORY " + m.getClass().getName() + " " + m.name());
		}
	}
}
