// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r10;

import org.springframework.context.support.GenericXmlApplicationContext;

public class XmlMain {
	public static void main(String[] args) {
		var ctx = new GenericXmlApplicationContext();
		ctx.setValidating(false);
		ctx.load("beans.xml");
		ctx.refresh();
		System.out.println("xml-bean " + ctx.getBean("hid").getClass().getName());
		ctx.close();
	}
}
