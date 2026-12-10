// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import org.springframework.beans.factory.support.BeanDefinitionBuilder;
import org.springframework.beans.factory.support.BeanDefinitionRegistry;
import org.springframework.context.annotation.ImportBeanDefinitionRegistrar;
import org.springframework.core.type.AnnotationMetadata;

/** Registers StampFilter and Extra with no static bean definition. */
public class StampRegistrar implements ImportBeanDefinitionRegistrar {
    @Override
    public void registerBeanDefinitions(AnnotationMetadata metadata, BeanDefinitionRegistry registry) {
        registry.registerBeanDefinition("stampFilter",
                BeanDefinitionBuilder.rootBeanDefinition(StampFilter.class).getBeanDefinition());
        registry.registerBeanDefinition("extra",
                BeanDefinitionBuilder.rootBeanDefinition(Extra.class).getBeanDefinition());
    }
}
