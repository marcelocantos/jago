// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness.jackson2;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/**
 * The JSON dump (rt/json/README.md, "For the witness") for Jackson 2:
 * Describe run on the application's own mapper, the one Spring MVC's
 * JSON converter holds. Compiled only when Jackson 2 is on the
 * application's class path; Witness reaches it by name.
 */
public final class Jackson2Dump {
    private Jackson2Dump() { }

    /** Returns the dump, and in errors the roots Jackson could not describe with why. */
    public static Map<String, Object> dump(Object objectMapper, List<String> roots, Map<String, String> errors) {
        com.fasterxml.jackson.databind.ObjectMapper mapper = (com.fasterxml.jackson.databind.ObjectMapper) objectMapper;
        try {
            return new Describe(mapper).dump(roots);
        } catch (RuntimeException | LinkageError e) {
            // Find the roots that fail, then describe the others.
            List<String> good = new ArrayList<>();
            for (String r : roots) {
                try {
                    new Describe(mapper).dump(List.of(r));
                    good.add(r);
                } catch (RuntimeException | LinkageError x) {
                    errors.put(r, x.toString());
                }
            }
            return new Describe(mapper).dump(good);
        }
    }

}
