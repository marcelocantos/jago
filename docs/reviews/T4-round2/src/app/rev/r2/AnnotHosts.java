package rev.r2;

import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import rev.r2lib.ArrayEdge;
import rev.r2lib.NestedEdge;

@Retention(RetentionPolicy.RUNTIME)
@interface ClassArray {
    Class<?>[] value();
}

@Retention(RetentionPolicy.RUNTIME)
@interface Holds {
    Class<?> value();
}

@Retention(RetentionPolicy.RUNTIME)
@interface Wrap {
    Holds value();
}

@ClassArray({ArrayEdge.class})
class AnnotArrayHost {}

@Wrap(@Holds(NestedEdge.class))
class AnnotNestedHost {}
