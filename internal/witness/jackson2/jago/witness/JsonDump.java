// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.context.ApplicationContext;

/**
 * The JSON dump (rt/json/README.md, "For the witness") for Jackson 2:
 * Describe run on the application's own mapper, the one Spring MVC's
 * JSON converter holds. Compiled only when Jackson 2 is on the
 * application's class path; Witness reaches it by name.
 */
public final class JsonDump {
    private JsonDump() { }

    /** Returns the dump, and in errors the roots Jackson could not describe with why. */
    public static Map<String, Object> dump(ApplicationContext ctx, List<String> roots, Map<String, String> errors) {
        com.fasterxml.jackson.databind.ObjectMapper mapper = mapper(ctx);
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

    /** The mapper of the first JSON converter Spring MVC uses that holds a Jackson 2 mapper. */
    static com.fasterxml.jackson.databind.ObjectMapper mapper(ApplicationContext ctx) {
        Object adapter = ctx.getBean("requestMappingHandlerAdapter");
        try {
            List<?> converters = (List<?>) adapter.getClass().getMethod("getMessageConverters").invoke(adapter);
            for (Object c : converters) {
                for (String name : new String[] {"getMapper", "getObjectMapper"}) {
                    Method m;
                    try {
                        m = c.getClass().getMethod(name);
                    } catch (NoSuchMethodException e) {
                        continue;
                    }
                    Object v = m.invoke(c);
                    if (v instanceof com.fasterxml.jackson.databind.ObjectMapper om) {
                        return om;
                    }
                }
            }
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("jago witness: cannot read Spring MVC's message converters", e);
        }
        throw new IllegalStateException("jago witness: Spring MVC has no JSON converter holding a Jackson 2 ObjectMapper");
    }
}
