package review.dto;

import jakarta.validation.ConstraintValidator;
import jakarta.validation.ConstraintValidatorContext;

public class SkuValidator implements ConstraintValidator<Sku, String> {
    @Override
    public boolean isValid(String value, ConstraintValidatorContext context) {
        if (value == null || value.isEmpty()) {
            return true;
        }
        if ("BAD".equals(value)) {
            context.disableDefaultConstraintViolation();
            context.buildConstraintViolationWithTemplate("code is bad").addConstraintViolation();
            return false;
        }
        return value.matches("[A-Z]{2}-\\d{3}");
    }
}
