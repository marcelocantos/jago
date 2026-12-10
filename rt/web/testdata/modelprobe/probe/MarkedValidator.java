// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package probe;

import jakarta.validation.ConstraintValidator;
import jakarta.validation.ConstraintValidatorContext;

/** A custom constraint's validator: application code that plugs into the pack. */
public class MarkedValidator implements ConstraintValidator<Marked, String> {
    @Override
    public boolean isValid(String value, ConstraintValidatorContext context) {
        if (value == null) {
            return true;
        }
        if (value.isEmpty()) {
            context.disableDefaultConstraintViolation();
            context.buildConstraintViolationWithTemplate(context.getDefaultConstraintMessageTemplate() + ": empty")
                    .addConstraintViolation();
            return false;
        }
        return value.startsWith("*");
    }
}
