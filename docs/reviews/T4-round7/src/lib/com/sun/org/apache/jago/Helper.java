// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package com.sun.org.apache.jago;

/**
 * Not a JDK package. The prefix com/sun/org/apache/ still matches it.
 * The JVM loads this class from the class path; main is the witness.
 */
public class Helper {
    public static Class<?> go() throws ClassNotFoundException {
        return Class.forName("java.lang.String");
    }

    public static void main(String[] args) throws Exception {
        System.out.println(go().getName());
    }
}
