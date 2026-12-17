// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0


import java.lang.reflect.Method;
import java.util.*;
import org.springframework.context.ApplicationContext;
import com.fasterxml.jackson.databind.ObjectMapper;

class JsonProperties {
    final ObjectMapper mapper;
    JsonProperties(ApplicationContext ctx) { mapper = ctx.getBean(ObjectMapper.class); }
    static String encode(Object data) throws Exception { return new ObjectMapper().writeValueAsString(data); }

    Map<String,Method> getters(Class<?> type) {
        var desc = mapper.getSerializationConfig().introspect(mapper.constructType(type));
        var result = new TreeMap<String,Method>();
        for (var p : desc.findProperties()) {
            if (!p.couldSerialize()) continue;
            ReadWitness.require(p.getGetter()!=null, "field-only JSON property " + p.getName());
            result.put(p.getName(), p.getGetter().getAnnotated());
        }
        return result;
    }
}
