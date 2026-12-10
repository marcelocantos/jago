// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdk.incubator.vector;

/**
 * Not a JDK class. The package belongs to the jdk.incubator.vector
 * system module, which the default boot layer does not resolve.
 * main is the JVM load witness.
 */
public class JagoProbe {
    public static Class<?> enter(String name) throws ClassNotFoundException {
        return Class.forName(name);
    }

    public static void main(String[] args) throws Exception {
        System.out.println(enter("java.lang.String").getName());
    }
}
