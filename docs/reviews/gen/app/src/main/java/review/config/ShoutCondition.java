// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import org.springframework.context.annotation.Condition;
import org.springframework.context.annotation.ConditionContext;
import org.springframework.core.type.AnnotatedTypeMetadata;

/** Holds unless review.quiet=true. No pack implements this condition. */
public class ShoutCondition implements Condition {
    @Override
    public boolean matches(ConditionContext context, AnnotatedTypeMetadata metadata) {
        return !"true".equals(context.getEnvironment().getProperty("review.quiet"));
    }
}
