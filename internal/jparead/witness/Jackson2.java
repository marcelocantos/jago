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
        if (converter.getClass()!=org.springframework.http.converter.json.MappingJackson2HttpMessageConverter.class) return false;
        var json=(org.springframework.http.converter.json.MappingJackson2HttpMessageConverter)converter;
        return json.getObjectMapper()==mapper && json.getObjectMappersForType(type).isEmpty();
    }

    void checkHierarchy(Class<?> type) {
        var cfg=mapper.getSerializationConfig();
        ReadContract.hierarchy(type,c->{
            ReadWitness.require(cfg.findConfigOverride(c)==null,"unsupported Jackson ConfigOverride on "+c.getName());
            ReadWitness.require(cfg.findMixInClassFor(c)==null,"unsupported Jackson mix-in on "+c.getName());
            ReadWitness.require(com.fasterxml.jackson.annotation.JsonInclude.Value.empty().equals(cfg.getDefaultPropertyInclusion(c)),
                "unsupported Jackson inclusion on "+c.getName());
        });
    }

    void bean(Class<?> type) throws Exception {
        checkHierarchy(type);
        var info=mapper.getSerializationConfig().introspectClassAnnotations(type).getClassInfo();
        var annotations=info.getAnnotations();
        ReadContract.jsonAnnotations(type,annotations.size(),annotations::has);
        var actual=mapper.getSerializerProviderInstance().findValueSerializer(type).getClass().getName();
        ReadWitness.require(actual.equals("com.fasterxml.jackson.databind.ser.BeanSerializer"),
            "unsupported Jackson serializer "+actual+" on "+type.getName());
    }

    void errorBody() { throw new UnsupportedOperationException("unmeasured Boot 3 error representation"); }

    void directPages() throws Exception {
        for (var type:List.of(org.springframework.data.domain.PageImpl.class,
                org.springframework.data.domain.PageRequest.class,org.springframework.data.domain.Sort.class)) {
            bean(type);
            properties(type);
        }
    }

    List<com.fasterxml.jackson.databind.introspect.BeanPropertyDefinition> properties(Class<?> type) {
        var desc = mapper.getSerializationConfig().introspect(mapper.constructType(type));
        var properties=desc.findProperties();
        for (var p:properties) {
            if (p.couldSerialize()) ReadWitness.require(com.fasterxml.jackson.annotation.JsonInclude.Value.empty().equals(p.findInclusion()),
                "unsupported Jackson inclusion on "+type.getName()+"."+p.getName());
        }
        return properties;
    }

    Map<String,Method> getters(Class<?> type) throws Exception {
        var cfg=mapper.getSerializationConfig();
        var provider=mapper.getSerializerProviderInstance();
        bean(type);
        for (var container:List.of(ArrayList.class,HashMap.class)) checkHierarchy(container);
        ReadWitness.require(cfg.getPropertyNamingStrategy()==null
            && cfg.getAnnotationIntrospector().getClass().getName().equals("com.fasterxml.jackson.databind.introspect.AnnotationIntrospectorPair")
            && mapper.getClass().getName().equals("com.fasterxml.jackson.databind.ObjectMapper"),
            "unsupported Jackson inclusion, naming, mixin or introspection");
        for (var feature:com.fasterxml.jackson.databind.MapperFeature.values()) {
            // Spring's Jackson2ObjectMapperBuilder disables default view inclusion.
            boolean enabled=feature!=com.fasterxml.jackson.databind.MapperFeature.DEFAULT_VIEW_INCLUSION && feature.enabledByDefault();
            ReadWitness.require(cfg.isEnabled(feature)==enabled,"unsupported Jackson mapper feature "+feature);
        }
        for (var feature:com.fasterxml.jackson.core.json.JsonWriteFeature.values())
            ReadWitness.require(cfg.isEnabled(feature.mappedFeature(),mapper.getFactory())==feature.enabledByDefault(),
                "unsupported Jackson writer feature "+feature);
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
        for (var t0:List.of(String.class,Integer.class,Boolean.class,Long.class)) {
            checkHierarchy(t0);
            var actual=provider.findValueSerializer(t0).getClass().getName();
            String expected=t0==String.class?"std.StringSerializer":
                t0==Boolean.class?"std.BooleanSerializer":
                t0==Long.class?"std.NumberSerializers$LongSerializer":
                "std.NumberSerializers$IntegerSerializer";
            ReadWitness.require(actual.equals("com.fasterxml.jackson.databind.ser."+expected),
                "unsupported Jackson serializer "+actual);
        }
        var result = new TreeMap<String,Method>();
        for (var p : properties(type)) {
            if (!p.couldSerialize()) continue;
            ReadWitness.require(p.getGetter()!=null, "field-only JSON property " + p.getName());
            result.put(p.getName(), p.getGetter().getAnnotated());
        }
        return result;
    }
}
