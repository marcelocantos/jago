// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.Statement;

/**
 * A second process beside the service, as a hybrid stand has: it opens its
 * own pgjdbc connection to the case's database and runs one statement.
 * Usage: java -cp postgresql.jar CatalogProbe.java URL USER PASSWORD SQL
 */
public class CatalogProbe {
    public static void main(String[] args) throws Exception {
        try (Connection c = DriverManager.getConnection(args[0], args[1], args[2]);
             Statement s = c.createStatement();
             ResultSet r = s.executeQuery(args[3])) {
            while (r.next()) {
                System.out.println("catalog probe: " + r.getString(1));
            }
        }
    }
}
