package org.springframework.util;

public abstract class StringUtils {
    public static boolean hasText(String s) {
        return s != null && !s.isBlank();
    }
}
