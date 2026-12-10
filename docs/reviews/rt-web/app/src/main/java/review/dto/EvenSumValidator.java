package review.dto;

import jakarta.validation.ConstraintValidator;
import jakarta.validation.ConstraintValidatorContext;

public class EvenSumValidator implements ConstraintValidator<EvenSum, Pair> {
    @Override
    public boolean isValid(Pair value, ConstraintValidatorContext context) {
        return value == null || ((value.getA() + value.getB()) % 2 == 0);
    }
}
