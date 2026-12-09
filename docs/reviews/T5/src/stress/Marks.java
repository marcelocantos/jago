package stress;

import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

@Retention(RetentionPolicy.RUNTIME)
@Target({
    ElementType.PACKAGE,
    ElementType.TYPE,
    ElementType.FIELD,
    ElementType.METHOD,
    ElementType.PARAMETER,
    ElementType.CONSTRUCTOR,
    ElementType.LOCAL_VARIABLE,
    ElementType.RECORD_COMPONENT,
    ElementType.TYPE_USE,
    ElementType.TYPE_PARAMETER
})
public @interface Marks {
    String value() default "";

    int n() default 0;

    long big() default 0L;

    double d() default 0;

    float f() default 0;

    char c() default 'a';

    boolean b() default false;

    byte y() default 0;

    short h() default 0;

    Class<?> type() default Object.class;

    Kind e() default Kind.A;

    String[] names() default {};

    InnerAnn nested() default @InnerAnn;
}
