// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r8;

/**
 * Calls a class in jdk.incubator.vector, a package of a system module
 * the default boot layer does not resolve. The class is shipped in a
 * dependency jar. The JVM loads that jar class unless the module is
 * added.
 */
public class CallProbe {
    public Object go(String name) throws Exception {
        return jdk.incubator.vector.JagoProbe.enter(name);
    }
}
