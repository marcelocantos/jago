// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;

// application.properties names rev.r10.lib.PropHid as a source.
public class PropApp {
	public static void main(String[] args) {
		SpringApplication app = new SpringApplication(PropApp.class);
		app.setWebApplicationType(WebApplicationType.NONE);
		var ctx = app.run(args);
		System.out.println("prop-app beans " + ctx.getBeanDefinitionCount());
		ctx.close();
	}
}
