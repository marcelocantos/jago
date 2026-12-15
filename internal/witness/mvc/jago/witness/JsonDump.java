// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import java.lang.reflect.Method;
import java.util.List;
import java.util.Map;
import org.springframework.context.ApplicationContext;
import org.springframework.http.MediaType;
import org.springframework.http.converter.HttpMessageConverter;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter;

/** Describes the mapper MVC selects for a regular JSON object response. */
public final class JsonDump {
    private JsonDump() { }

    @SuppressWarnings("unchecked")
    public static Map<String, Object> dump(ApplicationContext ctx, List<String> roots, Map<String, String> errors)
            throws ReflectiveOperationException {
        var adapter = ctx.getBean("requestMappingHandlerAdapter", RequestMappingHandlerAdapter.class);
        for (HttpMessageConverter<?> converter : adapter.getMessageConverters()) {
            // MVC uses the first writer that supports the response type and media type.
            if (!converter.canWrite(Map.class, MediaType.APPLICATION_JSON)) {
                continue;
            }
            for (String getter : List.of("getMapper", "getObjectMapper")) {
                Method method;
                try {
                    method = converter.getClass().getMethod(getter);
                } catch (NoSuchMethodException e) {
                    continue;
                }
                Object mapper = method.invoke(converter);
                for (Class<?> type = mapper == null ? null : mapper.getClass(); type != null; type = type.getSuperclass()) {
                    String dumpClass = switch (type.getName()) {
                        case "com.fasterxml.jackson.databind.ObjectMapper" -> "jago.witness.jackson2.Jackson2Dump";
                        case "tools.jackson.databind.ObjectMapper" -> "jago.witness.jackson3.Jackson3Dump";
                        default -> null;
                    };
                    if (dumpClass != null) {
                        return (Map<String, Object>) Class.forName(dumpClass)
                                .getMethod("dump", Object.class, List.class, Map.class)
                                .invoke(null, mapper, roots, errors);
                    }
                }
            }
            throw new IllegalStateException("jago witness: Spring MVC's JSON converter "
                    + converter.getClass().getName() + " has no supported Jackson ObjectMapper");
        }
        throw new IllegalStateException("jago witness: Spring MVC has no converter for JSON objects");
    }
}
