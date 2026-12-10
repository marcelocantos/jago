// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.beans.Introspector;
import java.beans.PropertyDescriptor;

/**
 * Prints the properties HikariConfig and pgjdbc's PGProperty define, for
 * the configuration audit (rt/jdbc/testdata/config/extract runs it with the
 * recorder's class path, in Java's source-file mode).
 */
public class ListProperties {
    public static void main(String[] args) throws Exception {
        for (Object p : Class.forName("org.postgresql.PGProperty").getEnumConstants()) {
            String name = (String) p.getClass().getMethod("getName").invoke(p);
            String def = (String) p.getClass().getMethod("getDefaultValue").invoke(p);
            System.out.println("@@pg " + name + "\t" + (def == null ? "" : def));
        }
        for (PropertyDescriptor d : Introspector.getBeanInfo(Class.forName("com.zaxxer.hikari.HikariConfig")).getPropertyDescriptors()) {
            if (d.getWriteMethod() != null) {
                System.out.println("@@hikari " + d.getName() + "\t" + d.getPropertyType().getName());
            }
        }
    }
}
