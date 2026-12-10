// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.context.annotation.ImportCandidates;

public class ShowImp {
	public static void main(String[] args) throws Exception {
		String path = "META-INF/spring/" + AutoConfiguration.class.getName() + ".imports";
		var urls = ShowImp.class.getClassLoader().getResources(path);
		while (urls.hasMoreElements()) {
			var u = urls.nextElement();
			System.out.println("IMPORTS-URL " + u);
			try (var in = u.openStream()) {
				System.out.println("IMPORTS-BODY " + new String(in.readAllBytes()).replace('\n', '|'));
			}
		}
		for (String n : ImportCandidates.load(AutoConfiguration.class, ShowImp.class.getClassLoader()).getCandidates()) {
			System.out.println("IMPORT " + n);
		}
	}
}
