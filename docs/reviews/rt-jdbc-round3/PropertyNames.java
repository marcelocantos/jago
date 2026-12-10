// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
import java.beans.Introspector;
import com.zaxxer.hikari.HikariConfig;
import org.postgresql.PGProperty;

class PropertyNames {
    public static void main(String[] args) throws Exception {
        for (var d : Introspector.getBeanInfo(HikariConfig.class).getPropertyDescriptors()) {
            if (d.getWriteMethod() != null) System.out.println("hikari " + d.getName());
        }
        for (var p : PGProperty.values()) System.out.println("pgjdbc " + p.getName());
    }
}
