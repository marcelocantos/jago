package org.springframework.context.annotation;

public interface Condition {
    boolean matches(Object context, Object metadata);
}
