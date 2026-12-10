// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package probe;

import jakarta.validation.Constraint;
import jakarta.validation.Payload;
import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

@Target({ElementType.FIELD})
@Retention(RetentionPolicy.RUNTIME)
@Constraint(validatedBy = MarkedValidator.class)
public @interface Marked {
    String message() default "must be marked";

    Class<?>[] groups() default {};

    Class<? extends Payload>[] payload() default {};
}
