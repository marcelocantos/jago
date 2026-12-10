package review.dto;

import jakarta.validation.Constraint;
import jakarta.validation.Payload;
import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

@Target(ElementType.TYPE)
@Retention(RetentionPolicy.RUNTIME)
@Constraint(validatedBy = EvenSumValidator.class)
public @interface EvenSum {
    String message() default "sum must be even";
    Class<?>[] groups() default {};
    Class<? extends Payload>[] payload() default {};
}
