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

    boolean directPages() {
        return mapper.getSerializationConfig().findMixInClassFor(org.springframework.data.domain.PageImpl.class)==null;
    }

    Map<String,Method> getters(Class<?> type) throws Exception {
        var cfg=mapper.getSerializationConfig();
        var provider=mapper.getSerializerProviderInstance();
        ReadWitness.require(cfg.getDefaultPropertyInclusion(type).equals(com.fasterxml.jackson.annotation.JsonInclude.Value.empty())
            && cfg.getPropertyNamingStrategy()==null && cfg.findMixInClassFor(type)==null
            && cfg.getAnnotationIntrospector().getClass().getName().equals("com.fasterxml.jackson.databind.introspect.AnnotationIntrospectorPair")
            && mapper.getClass().getName().equals("com.fasterxml.jackson.databind.ObjectMapper"),
            "unsupported Jackson inclusion, naming, mixin or introspection");
        for (var feature:com.fasterxml.jackson.databind.SerializationFeature.values()) {
            boolean enabled=feature.enabledByDefault();
            if (feature.name().equals("WRITE_DATES_AS_TIMESTAMPS") || feature.name().equals("WRITE_DURATIONS_AS_TIMESTAMPS"))
                enabled=false;
            ReadWitness.require(cfg.isEnabled(feature)==enabled,"unsupported Jackson feature "+feature);
        }
        var modules=mapper.getRegisteredModuleIds().stream().map(Object::toString).toList();
        for (String module:modules) {
            ReadWitness.require(Set.of("com.fasterxml.jackson.datatype.jdk8.Jdk8Module",
                "jackson-module-parameter-names","jackson-datatype-jsr310",
                "org.springframework.boot.jackson.JsonMixinModule","org.springframework.boot.jackson.JsonComponentModule",
                "Spring Data Geo Mixins","org.springframework.data.web.config.SpringDataJacksonConfiguration$PageModule")
                .contains(module),"unsupported Jackson module "+module);
        }
        for (var t0:List.of(type,String.class,Integer.class,Boolean.class,Long.class)) {
            var actual=provider.findValueSerializer(t0).getClass().getName();
            String expected=t0==String.class?"std.StringSerializer":
                t0==Boolean.class?"std.BooleanSerializer":
                t0==Long.class?"std.NumberSerializers$LongSerializer":
                t0==Integer.class?"std.NumberSerializers$IntegerSerializer":"BeanSerializer";
            ReadWitness.require(actual.equals("com.fasterxml.jackson.databind.ser."+expected),
                "unsupported Jackson serializer "+actual);
        }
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
