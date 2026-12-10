// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package javax.xml.bind;

/** Compile-only. Not shipped in the jar. Not a JDK 21 package. */
public class NotReal {
    public static Object enter(String name) throws ClassNotFoundException {
        return Class.forName(name);
    }
}
