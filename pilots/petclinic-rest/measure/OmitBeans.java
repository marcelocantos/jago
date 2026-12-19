// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.measure;

import org.springframework.beans.factory.config.BeanFactoryPostProcessor;
import org.springframework.beans.factory.support.AbstractBeanDefinition;
import org.springframework.beans.factory.support.BeanDefinitionRegistry;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;

/**
 * Leaves beans out of the application context of the original
 * application, to measure what a participant does (jago measure).
 *
 * -Djago.omit=a,b removes the bean definitions named a and b, and
 * -Djago.downgrade=name=class,... gives a definition another class. It
 * runs as a BeanFactoryPostProcessor, after every configuration class
 * and registrar has registered what it registers and before any bean is
 * made. A name that has no definition is an error: an omission that
 * left nothing out would measure nothing.
 */
public class OmitBeans implements ApplicationContextInitializer<ConfigurableApplicationContext> {
	@Override
	public void initialize(ConfigurableApplicationContext context) {
		context.addBeanFactoryPostProcessor((BeanFactoryPostProcessor) factory -> {
			BeanDefinitionRegistry registry = (BeanDefinitionRegistry) factory;
			for (String name : System.getProperty("jago.omit", "").split(",")) {
				name = name.trim();
				if (name.isEmpty()) {
					continue;
				}
				if (!registry.containsBeanDefinition(name)) {
					throw new IllegalStateException("jago measure: no bean definition " + name + " to omit");
				}
				registry.removeBeanDefinition(name);
				System.err.println("jago measure: omitted " + name);
			}
			for (String pair : System.getProperty("jago.downgrade", "").split(",")) {
				pair = pair.trim();
				if (pair.isEmpty()) {
					continue;
				}
				String name = pair.substring(0, pair.indexOf('='));
				String type = pair.substring(pair.indexOf('=') + 1);
				if (!registry.containsBeanDefinition(name)) {
					throw new IllegalStateException("jago measure: no bean definition " + name + " to downgrade");
				}
				((AbstractBeanDefinition) registry.getBeanDefinition(name)).setBeanClassName(type);
				System.err.println("jago measure: " + name + " is now a " + type);
			}
		});
	}
}
