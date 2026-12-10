package rev.r6;

/** Redeclares Validator.supports as abstract, so the library type "has" it. */
public interface LibValAbs extends org.springframework.validation.Validator {
    @Override
    boolean supports(Class<?> clazz);
}
