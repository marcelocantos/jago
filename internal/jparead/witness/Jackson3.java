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

    // Boot's configuration metadata, as Boot's jars on the class path ship it.
    @SuppressWarnings("unchecked")
    static List<Map<String,Object>> metadata(java.io.InputStream in) throws Exception {
        var root=(Map<String,Object>)new ObjectMapper().readValue(in,Map.class);
        var properties=(List<Map<String,Object>>)root.get("properties");
        return properties==null?List.of():properties;
    }

    // What the app's own mapper writes for each character, through the
    // UTF-8 generator HTTP bodies use: every BMP character but the
    // surrogates, then one astral sample. Only written forms that differ
    // from the character are kept.
    Map<String,String> escapes() throws Exception {
        var chars=new ArrayList<String>();
        for (char c=0;;c++) {
            if (!Character.isSurrogate(c)) chars.add(String.valueOf(c));
            if (c==Character.MAX_VALUE) break;
        }
        chars.add("\uD83D\uDE00");
        var out=new TreeMap<String,String>();
        for (String s:chars) {
            String written=new String(mapper.writeValueAsBytes(s),java.nio.charset.StandardCharsets.UTF_8);
            ReadWitness.require(written.length()>=2 && written.startsWith("\"") && written.endsWith("\""),"unmeasured JSON string writing");
            written=written.substring(1,written.length()-1);
            if (!written.equals(s)) out.put(s,written);
        }
        return out;
    }

    boolean writes(org.springframework.http.converter.HttpMessageConverter<?> converter, Class<?> type) {
        if (converter.getClass()!=org.springframework.http.converter.json.JacksonJsonHttpMessageConverter.class) return false;
        var json=(org.springframework.http.converter.json.JacksonJsonHttpMessageConverter)converter;
        return json.getMapper()==mapper && json.getMappersForType(type).isEmpty();
    }

    void checkHierarchy(Class<?> type) {
        var cfg=mapper.serializationConfig();
        ReadContract.hierarchy(type,c->{
            ReadWitness.require(cfg.findConfigOverride(c)==null,"unsupported Jackson ConfigOverride on "+c.getName());
            ReadWitness.require(cfg.findMixInClassFor(c)==null,"unsupported Jackson mix-in on "+c.getName());
            ReadWitness.require(com.fasterxml.jackson.annotation.JsonInclude.Value.empty().equals(cfg.getDefaultPropertyInclusion(c)),
                "unsupported Jackson inclusion on "+c.getName());
        });
    }

    void bean(Class<?> type) throws Exception {
        checkHierarchy(type);
        var cfg=mapper.serializationConfig();
        var introspector=cfg.classIntrospectorInstance().forOperation(cfg);
        var annotations=introspector.introspectClassAnnotations(mapper.constructType(type)).getAnnotations();
        ReadContract.jsonAnnotations(type,annotations.size(),annotations::has);
        var actual=mapper._serializationContext().findValueSerializer(type).getClass().getName();
        ReadWitness.require(actual.equals("tools.jackson.databind.ser.BeanSerializer")
            || actual.equals("tools.jackson.databind.ser.UnrolledBeanSerializer"),
            "unsupported Jackson serializer "+actual+" on "+type.getName());
    }

    void directPages() throws Exception {
        for (var type:List.of(org.springframework.data.domain.PageImpl.class,
                org.springframework.data.domain.PageRequest.class,org.springframework.data.domain.Sort.class)) {
            bean(type);
            properties(type);
        }
    }

    List<tools.jackson.databind.introspect.BeanPropertyDefinition> properties(Class<?> type) {
        var config = mapper.serializationConfig();
        var introspector = config.classIntrospectorInstance().forOperation(config);
        var t = mapper.constructType(type);
        var desc = introspector.introspectForSerialization(t, introspector.introspectClassAnnotations(t));
        var properties=desc.findProperties();
        for (var p:properties) {
            if (p.couldSerialize()) ReadWitness.require(com.fasterxml.jackson.annotation.JsonInclude.Value.empty().equals(p.findInclusion()),
                "unsupported Jackson inclusion on "+type.getName()+"."+p.getName());
        }
        return properties;
    }

    void defaults() throws Exception {
        var cfg=mapper.serializationConfig();
        var provider=mapper._serializationContext();
        for (var container:List.of(ArrayList.class,HashMap.class)) checkHierarchy(container);
        ReadWitness.require(cfg.getPropertyNamingStrategy()==null
            && cfg.getAnnotationIntrospector().getClass().getName().equals("tools.jackson.databind.introspect.JacksonAnnotationIntrospector")
            && mapper.getClass().getName().equals("tools.jackson.databind.json.JsonMapper"),
            "unsupported Jackson inclusion, naming, mixin or introspection");
        for (var feature:tools.jackson.databind.MapperFeature.values())
            ReadWitness.require(cfg.isEnabled(feature)==feature.enabledByDefault(),"unsupported Jackson mapper feature "+feature);
        for (var feature:tools.jackson.core.json.JsonWriteFeature.values())
            ReadWitness.require(cfg.hasFormatFeature(feature)==feature.enabledByDefault(),
                "unsupported Jackson writer feature "+feature);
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
        for (var t0:List.of(String.class,Integer.class,Boolean.class,Long.class)) {
            checkHierarchy(t0);
            var actual=provider.findValueSerializer(t0).getClass().getName();
            String expected=t0==String.class?"jdk.StringSerializer":
                t0==Boolean.class?"jdk.BooleanSerializer":
                t0==Long.class?"jdk.NumberSerializers$LongSerializer":
                "jdk.NumberSerializers$IntegerSerializer";
            ReadWitness.require(actual.equals("tools.jackson.databind.ser."+expected),
                "unsupported Jackson serializer "+actual);
        }
    }

    void errorBody() throws Exception {
        defaults();
        for (var type:List.of(LinkedHashMap.class,Date.class)) checkHierarchy(type);
        var value=new LinkedHashMap<String,Object>();
        value.put("timestamp",new Date(123));
        value.put("status",500);
        ReadWitness.require(mapper.writeValueAsString(value).equals("{\"timestamp\":\"1970-01-01T00:00:00.123Z\",\"status\":500}"),
            "unsupported error timestamp serialization");
    }

    Map<String,Method> getters(Class<?> type) throws Exception {
        bean(type);
        defaults();
        var result = new TreeMap<String,Method>();
        for (var p : properties(type)) {
            if (!p.couldSerialize()) continue;
            ReadWitness.require(p.getGetter()!=null, "field-only JSON property " + p.getName());
            result.put(p.getName(), p.getGetter().getAnnotated());
        }
        return result;
    }
}
