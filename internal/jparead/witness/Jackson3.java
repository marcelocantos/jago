// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.lang.reflect.Method;
import java.util.*;
import org.springframework.context.ApplicationContext;
import tools.jackson.databind.ObjectMapper;

class JsonProperties {
    final ObjectMapper mapper;
    JsonProperties(ApplicationContext ctx) { mapper = ctx.getBean(ObjectMapper.class); }
    static String encode(Object data) throws Exception { return new ObjectMapper().writeValueAsString(data); }

    boolean directPages() {
        return mapper.serializationConfig().findMixInClassFor(org.springframework.data.domain.PageImpl.class)==null;
    }

    Map<String,Method> getters(Class<?> type) throws Exception {
        var cfg=mapper.serializationConfig();
        var provider=mapper._serializationContext();
        ReadWitness.require(cfg.getDefaultPropertyInclusion(type).equals(com.fasterxml.jackson.annotation.JsonInclude.Value.empty())
            && cfg.getPropertyNamingStrategy()==null && cfg.findMixInClassFor(type)==null
            && cfg.getAnnotationIntrospector().getClass().getName().equals("tools.jackson.databind.introspect.JacksonAnnotationIntrospector")
            && mapper.getClass().getName().equals("tools.jackson.databind.json.JsonMapper"),
            "unsupported Jackson inclusion, naming, mixin or introspection");
        for (var feature:tools.jackson.databind.SerializationFeature.values()) {
            boolean enabled=feature.enabledByDefault();
            ReadWitness.require(cfg.isEnabled(feature)==enabled,"unsupported Jackson feature "+feature);
        }
        var modules=mapper.registeredModules().stream().map(m->m.getClass().getName()).toList();
        for (String module:modules) {
            ReadWitness.require(Set.of("org.springframework.data.geo.GeoJacksonModule",
                "org.springframework.data.web.config.SpringDataJackson3Configuration$PageModule",
                "org.springframework.boot.jackson.JacksonMixinModule","org.springframework.boot.jackson.JacksonComponentModule")
                .contains(module),"unsupported Jackson module "+module);
        }
        for (var t0:List.of(type,String.class,Integer.class,Boolean.class,Long.class)) {
            var actual=provider.findValueSerializer(t0).getClass().getName();
            String expected=t0==String.class?"jdk.StringSerializer":
                t0==Boolean.class?"jdk.BooleanSerializer":
                t0==Long.class?"jdk.NumberSerializers$LongSerializer":
                t0==Integer.class?"jdk.NumberSerializers$IntegerSerializer":"BeanSerializer";
            ReadWitness.require(actual.equals("tools.jackson.databind.ser."+expected)
                || t0==type && actual.equals("tools.jackson.databind.ser.UnrolledBeanSerializer"),
                "unsupported Jackson serializer "+actual);
        }
        var config = mapper.serializationConfig();
        var introspector = config.classIntrospectorInstance().forOperation(config);
        var t = mapper.constructType(type);
        var desc = introspector.introspectForSerialization(t, introspector.introspectClassAnnotations(t));
        var result = new TreeMap<String,Method>();
        for (var p : desc.findProperties()) {
            if (!p.couldSerialize()) continue;
            ReadWitness.require(p.getGetter()!=null, "field-only JSON property " + p.getName());
            result.put(p.getName(), p.getGetter().getAnnotated());
        }
        return result;
    }
}
