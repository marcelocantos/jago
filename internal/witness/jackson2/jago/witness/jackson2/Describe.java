// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness.jackson2;

import com.fasterxml.jackson.annotation.JsonFormat;
import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.core.JsonGenerator;
import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.core.StreamReadConstraints;
import com.fasterxml.jackson.databind.BeanDescription;
import com.fasterxml.jackson.databind.DeserializationConfig;
import com.fasterxml.jackson.databind.DeserializationContext;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JavaType;
import com.fasterxml.jackson.databind.JsonDeserializer;
import com.fasterxml.jackson.databind.JsonSerializer;
import com.fasterxml.jackson.databind.MapperFeature;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.PropertyName;
import com.fasterxml.jackson.databind.SerializationConfig;
import com.fasterxml.jackson.databind.SerializationFeature;
import com.fasterxml.jackson.databind.SerializerProvider;
import com.fasterxml.jackson.databind.deser.BeanDeserializerBase;
import com.fasterxml.jackson.databind.deser.DefaultDeserializationContext;
import com.fasterxml.jackson.databind.deser.SettableBeanProperty;
import com.fasterxml.jackson.databind.deser.ValueInstantiator;
import com.fasterxml.jackson.databind.deser.impl.BeanPropertyMap;
import com.fasterxml.jackson.databind.deser.std.ContainerDeserializerBase;
import com.fasterxml.jackson.databind.deser.std.EnumDeserializer;
import com.fasterxml.jackson.databind.deser.std.MapDeserializer;
import com.fasterxml.jackson.databind.introspect.AnnotatedConstructor;
import com.fasterxml.jackson.databind.introspect.AnnotatedField;
import com.fasterxml.jackson.databind.introspect.AnnotatedMember;
import com.fasterxml.jackson.databind.introspect.AnnotatedMethod;
import com.fasterxml.jackson.databind.introspect.AnnotatedParameter;
import com.fasterxml.jackson.databind.introspect.AnnotatedWithParams;
import com.fasterxml.jackson.databind.introspect.BeanPropertyDefinition;
import com.fasterxml.jackson.databind.ser.BeanPropertyWriter;
import com.fasterxml.jackson.databind.ser.PropertyWriter;
import com.fasterxml.jackson.databind.ser.std.BeanSerializerBase;
import com.fasterxml.jackson.databind.util.ClassUtil;
import com.fasterxml.jackson.databind.util.CompactStringObjectMap;
import java.lang.reflect.Field;
import java.text.DateFormat;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/**
 * Asks a real ObjectMapper what it resolved for a set of types and
 * writes the answer as plain data. This is the JSON half of the witness:
 * rt/json/README.md ("For the witness") specifies the format, and
 * rt/json/witness reads it. Nothing here re-derives Jackson's rules; it
 * reads the serializers and deserializers Jackson actually built.
 *
 * It reads a few private fields of Jackson's classes. Where one is
 * missing (another Jackson version) the entry carries "unavailable" and
 * the Go side refuses the type by name.
 */
public final class Describe {
    private final ObjectMapper mapper;
    private final SerializationConfig sc;
    private final DeserializationConfig dc;
    private final SerializerProvider provider;
    private final DeserializationContext ctxt;
    private final Map<String, Object> types = new LinkedHashMap<>();

    public Describe(ObjectMapper mapper) {
        this.mapper = mapper;
        this.sc = mapper.getSerializationConfig();
        this.dc = mapper.getDeserializationConfig();
        this.provider = mapper.getSerializerProviderInstance();
        JsonParser p;
        try {
            p = mapper.getFactory().createParser("null");
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
        this.ctxt = ((DefaultDeserializationContext) mapper.getDeserializationContext())
                .createInstance(dc, p, mapper.getInjectableValues());
    }

    public Map<String, Object> dump(List<String> roots) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("format", 1);
        out.put("jackson", com.fasterxml.jackson.databind.cfg.PackageVersion.VERSION.toString());
        out.put("mapper", mapperInfo());
        List<String> rootKeys = new ArrayList<>();
        for (String r : roots) {
            rootKeys.add(describe(rootType(mapper, r)));
        }
        out.put("roots", rootKeys);
        out.put("types", types);
        return out;
    }

    /**
     * Parses a canonical type name and rebuilds it through the type
     * factory's reflective path, so that type modifiers registered by
     * modules apply (Optional becomes a reference type, as it is for a
     * declared property or a controller method's signature).
     */
    static JavaType rootType(ObjectMapper mapper, String canonical) {
        return mapper.getTypeFactory().constructType(reflect(mapper.getTypeFactory().constructFromCanonical(canonical)));
    }

    private static java.lang.reflect.Type reflect(JavaType t) {
        if (t.containedTypeCount() == 0 || t.isArrayType()) {
            return t.getRawClass();
        }
        java.lang.reflect.Type[] args = new java.lang.reflect.Type[t.containedTypeCount()];
        for (int i = 0; i < args.length; i++) {
            args[i] = reflect(t.containedType(i));
        }
        Class<?> raw = t.getRawClass();
        return new java.lang.reflect.ParameterizedType() {
            @Override
            public java.lang.reflect.Type[] getActualTypeArguments() { return args; }

            @Override
            public java.lang.reflect.Type getRawType() { return raw; }

            @Override
            public java.lang.reflect.Type getOwnerType() { return raw.getDeclaringClass(); }
        };
    }

    // ---- the mapper

    private Map<String, Object> mapperInfo() {
        Map<String, Object> m = new LinkedHashMap<>();
        Map<String, Object> f = new TreeMap<>();
        for (SerializationFeature x : SerializationFeature.values()) { f.put(x.name(), mapper.isEnabled(x)); }
        m.put("serialization", f);
        f = new TreeMap<>();
        for (DeserializationFeature x : DeserializationFeature.values()) { f.put(x.name(), mapper.isEnabled(x)); }
        m.put("deserialization", f);
        f = new TreeMap<>();
        for (MapperFeature x : MapperFeature.values()) { f.put(x.name(), mapper.isEnabled(x)); }
        m.put("mapperFeatures", f);
        f = new TreeMap<>();
        for (JsonGenerator.Feature x : JsonGenerator.Feature.values()) { f.put(x.name(), mapper.isEnabled(x)); }
        m.put("generator", f);
        f = new TreeMap<>();
        for (JsonParser.Feature x : JsonParser.Feature.values()) { f.put(x.name(), mapper.isEnabled(x)); }
        m.put("parser", f);
        m.put("timeZone", sc.getTimeZone().getID());
        m.put("explicitTimeZone", sc.hasExplicitTimeZone());
        m.put("locale", sc.getLocale().toString());
        DateFormat df = sc.getDateFormat();
        Map<String, Object> d = new LinkedHashMap<>();
        d.put("class", df.getClass().getName());
        d.put("pattern", df instanceof SimpleDateFormat ? ((SimpleDateFormat) df).toPattern() : null);
        m.put("dateFormat", d);
        JsonInclude.Value inc = sc.getDefaultPropertyInclusion();
        m.put("defaultInclusion", inc.getValueInclusion().name());
        m.put("defaultContentInclusion", inc.getContentInclusion().name());
        Object naming = mapper.getPropertyNamingStrategy();
        m.put("namingStrategy", naming == null ? null : naming.getClass().getName());
        List<String> modules = new ArrayList<>();
        for (Object id : mapper.getRegisteredModuleIds()) { modules.add(String.valueOf(id)); }
        m.put("modules", modules);
        StreamReadConstraints c = mapper.getFactory().streamReadConstraints();
        Map<String, Object> cons = new LinkedHashMap<>();
        cons.put("maxNestingDepth", c.getMaxNestingDepth());
        cons.put("maxNumberLength", c.getMaxNumberLength());
        cons.put("maxStringLength", c.getMaxStringLength());
        cons.put("maxNameLength", c.getMaxNameLength());
        cons.put("maxDocumentLength", c.getMaxDocumentLength());
        m.put("readConstraints", cons);
        return m;
    }

    // ---- one type

    private String describe(JavaType t) {
        String key = t.toCanonical();
        if (types.containsKey(key)) {
            return key;
        }
        Map<String, Object> d = new LinkedHashMap<>();
        types.put(key, d);
        d.put("java", ClassUtil.getTypeDescription(t));
        d.put("raw", t.getRawClass().getName());

        JsonSerializer<Object> ser = null;
        try {
            ser = provider.findTypedValueSerializer(t, true, null);
            // findTypedValueSerializer wraps a serializer that has type information.
            d.put("serializer", ser.getClass().getName());
        } catch (Exception e) {
            d.put("serializerError", e.getMessage());
        }
        JsonDeserializer<Object> deser = null;
        try {
            deser = ctxt.findRootValueDeserializer(t);
            d.put("deserializer", deser.getClass().getName());
        } catch (Exception e) {
            d.put("deserializerError", e.getMessage());
        }
        try {
            d.put("typeInfo", dc.findTypeDeserializer(t) != null || provider.findTypeSerializer(t) != null);
        } catch (Exception e) {
            d.put("typeInfo", true);
        }
        if (ser != null) {
            contentInclusion(d, ser);
        }

        if (t.isEnumType()) {
            d.put("kind", "enum");
            describeEnum(d, t, deser);
        } else if (t.isArrayType()) {
            d.put("kind", "array");
            d.put("elem", describe(t.getContentType()));
        } else if (t.isCollectionLikeType()) {
            d.put("kind", "collection");
            d.put("elem", describe(t.getContentType()));
            d.put("impl", implClass(deser));
        } else if (t.isMapLikeType()) {
            d.put("kind", "map");
            d.put("key", describe(t.getKeyType()));
            d.put("value", describe(t.getContentType()));
            d.put("impl", implClass(deser));
            mapKeys(d, t, ser, deser);
        } else if (t.isReferenceType()) {
            d.put("kind", "reference");
            d.put("elem", describe(t.getReferencedType()));
        } else if (ser instanceof BeanSerializerBase || deser instanceof BeanDeserializerBase) {
            d.put("kind", "bean");
            if (ser instanceof BeanSerializerBase) {
                d.put("ser", beanSer((BeanSerializerBase) ser));
            }
            if (deser instanceof BeanDeserializerBase) {
                d.put("deser", beanDeser(t, (BeanDeserializerBase) deser));
            }
        } else {
            // Strings, numbers, booleans, java.time, Object and everything
            // else Jackson handles with a dedicated (de)serializer: the Go
            // side decides by "raw" and checks the two class names.
            d.put("kind", "scalar");
        }
        return key;
    }

    private static String implClass(JsonDeserializer<?> deser) {
        try {
            if (deser instanceof ContainerDeserializerBase) {
                ValueInstantiator vi = ((ContainerDeserializerBase<?>) deser).getValueInstantiator();
                if (vi != null && vi.getValueClass() != null) {
                    return vi.getValueClass().getName();
                }
            }
        } catch (Exception e) {
            // fall through
        }
        return null;
    }

    private void mapKeys(Map<String, Object> d, JavaType t, JsonSerializer<?> ser, JsonDeserializer<?> deser) {
        try {
            JsonSerializer<Object> ks = provider.findKeySerializer(t.getKeyType(), null);
            d.put("keySerializer", ks.getClass().getName());
        } catch (Exception e) {
            d.put("keySerializerError", e.getMessage());
        }
        if (deser instanceof MapDeserializer) {
            Object kd = field(deser, "_keyDeserializer");
            d.put("keyDeserializer", kd == null ? null : kd.getClass().getName());
        }
        Object sort = field(ser, "_sortKeys");
        d.put("sortKeys", sort instanceof Boolean ? sort : null);
    }

    /** Content inclusion of a map or reference serializer as contextualised here. */
    private static void contentInclusion(Map<String, Object> d, Object ser) {
        Object suppressNulls = field(ser, "_suppressNulls");
        if (suppressNulls instanceof Boolean) {
            d.put("contentSuppressNulls", suppressNulls);
            d.put("contentSuppress", suppressKind(field(ser, "_suppressableValue")));
        }
    }

    private static String suppressKind(Object v) {
        if (v == null) {
            return "none";
        }
        if (v == BeanPropertyWriter.MARKER_FOR_EMPTY) {
            return "empty";
        }
        return "value";
    }

    // ---- enums

    private void describeEnum(Map<String, Object> d, JavaType t, JsonDeserializer<?> deser) {
        List<Object> constants = new ArrayList<>();
        Object[] values = t.getRawClass().getEnumConstants();
        for (Object v : values) {
            Enum<?> e = (Enum<?>) v;
            Map<String, Object> c = new LinkedHashMap<>();
            c.put("name", e.name());
            c.put("ordinal", e.ordinal());
            c.put("toString", e.toString());
            try {
                c.put("json", mapper.writeValueAsString(e));
            } catch (Exception ex) {
                c.put("jsonError", ex.getMessage());
            }
            try {
                c.put("key", provider.findKeySerializer(t, null) == null ? null : keyText(t, e));
            } catch (Exception ex) {
                c.put("keyError", ex.getMessage());
            }
            constants.add(c);
        }
        d.put("constants", constants);
        if (deser instanceof EnumDeserializer) {
            d.put("lookupByName", lookup(field(deser, "_lookupByName")));
            Object byToString = field(deser, "_lookupByToString");
            d.put("lookupByToString", byToString == null ? null : lookup(byToString));
            Object def = field(deser, "_enumDefaultValue");
            d.put("defaultValue", def == null ? null : ((Enum<?>) def).name());
            d.put("caseInsensitive", field(deser, "_caseInsensitive"));
            d.put("fromIntValue", field(deser, "_isFromIntValue"));
        }
        d.put("accept", probeEnum(t, false));
        d.put("keyAccept", probeEnum(t, true));
        Object factory = field(deser, "_factory");
        if (factory != null) {
            d.put("factory", String.valueOf(factory));
            Object input = field(deser, "_inputType");
            d.put("factoryInput", input instanceof JavaType ? ((JavaType) input).toCanonical() : null);
        }
        try {
            Object kd = ctxt.findKeyDeserializer(t, null);
            d.put("keyDeserializer", kd == null ? null : kd.getClass().getName());
            d.put("keyLookupByName", resolverLookup(field(kd, "_byNameResolver")));
            d.put("keyLookupByToString", resolverLookup(field(kd, "_byToStringResolver")));
            d.put("keyFactory", field(kd, "_factory") != null);
            Object kdef = field(kd, "_enumDefaultValue");
            d.put("keyDefaultValue", kdef == null ? null : ((Enum<?>) kdef).name());
        } catch (Exception e) {
            d.put("keyDeserializerError", e.getMessage());
        }
    }

    /**
     * The texts the mapper accepts for the enum, as [text, constant name]
     * pairs in the order its error message lists them. Found by asking:
     * a text that is no constant makes Jackson list what it accepts, and
     * reading each listed text says which constant it means. Null when
     * the mapper does not answer that way (a factory, or unknown values
     * allowed).
     */
    private Object probeEnum(JavaType t, boolean asKey) {
        JavaType mapType = mapper.getTypeFactory().constructMapType(LinkedHashMap.class, t, mapper.constructType(Integer.class));
        String bogus = "\u0001jago-not-a-constant\u0001";
        String listed;
        try {
            readEnum(t, mapType, bogus, asKey);
            return null;
        } catch (com.fasterxml.jackson.core.JsonProcessingException e) {
            String msg = e.getOriginalMessage();
            int i = msg == null ? -1 : msg.lastIndexOf("Enum class: [");
            if (i < 0) {
                return null;
            }
            listed = msg.substring(i + "Enum class: [".length(), msg.lastIndexOf(']'));
        } catch (Exception e) {
            return null;
        }
        List<Object> out = new ArrayList<>();
        if (listed.isEmpty()) {
            return out;
        }
        for (String text : listed.split(", ")) {
            try {
                Object v = readEnum(t, mapType, text, asKey);
                out.add(java.util.Arrays.asList(text, v == null ? null : ((Enum<?>) v).name()));
            } catch (Exception e) {
                return null;
            }
        }
        return out;
    }

    private Object readEnum(JavaType t, JavaType mapType, String text, boolean asKey) throws Exception {
        String quoted = "\"" + new String(com.fasterxml.jackson.core.io.JsonStringEncoder.getInstance().quoteAsString(text)) + "\"";
        if (asKey) {
            Map<?, ?> m = mapper.readerFor(mapType).readValue("{" + quoted + ":0}");
            return m.keySet().iterator().next();
        }
        return mapper.readerFor(t).readValue(quoted);
    }

    private String keyText(JavaType t, Enum<?> e) throws Exception {
        Map<Object, Object> m = new LinkedHashMap<>();
        m.put(e, 0);
        String s = mapper.writerFor(mapper.getTypeFactory().constructMapType(LinkedHashMap.class, t,
                mapper.constructType(Integer.class))).without(SerializationFeature.INDENT_OUTPUT).writeValueAsString(m);
        // {"<key>":0}
        return mapper.readTree(s).fieldNames().next();
    }

    /** Accepted text to constant name, as [text, name] pairs in the order Jackson lists them in its error message. */
    private static Object lookup(Object compact) {
        if (!(compact instanceof CompactStringObjectMap)) {
            return "unavailable";
        }
        CompactStringObjectMap map = (CompactStringObjectMap) compact;
        List<Object> out = new ArrayList<>();
        for (String k : map.keys()) {
            Object v = map.find(k);
            out.add(java.util.Arrays.asList(k, v instanceof Enum ? ((Enum<?>) v).name() : String.valueOf(v)));
        }
        return out;
    }

    /** The same for an EnumResolver (the map-key deserializer's). */
    private static Object resolverLookup(Object resolver) {
        if (!(resolver instanceof com.fasterxml.jackson.databind.util.EnumResolver)) {
            return null;
        }
        com.fasterxml.jackson.databind.util.EnumResolver r = (com.fasterxml.jackson.databind.util.EnumResolver) resolver;
        List<Object> out = new ArrayList<>();
        for (String k : r.getEnumIds()) {
            Enum<?> v = r.findEnum(k);
            out.add(java.util.Arrays.asList(k, v == null ? null : v.name()));
        }
        return out;
    }

    // ---- beans: writing

    private Map<String, Object> beanSer(BeanSerializerBase bs) {
        Map<String, Object> out = new LinkedHashMap<>();
        List<Object> props = new ArrayList<>();
        Iterator<PropertyWriter> it = bs.properties();
        while (it.hasNext()) {
            PropertyWriter pw = it.next();
            Map<String, Object> p = new LinkedHashMap<>();
            p.put("name", pw.getName());
            if (!(pw instanceof BeanPropertyWriter)) {
                p.put("unsupported", "property writer " + pw.getClass().getName());
                props.add(p);
                continue;
            }
            BeanPropertyWriter w = (BeanPropertyWriter) pw;
            p.put("writer", w.getClass().getName());
            p.put("type", describe(w.getType()));
            p.put("member", member(w.getMember()));
            p.put("suppressNulls", w.willSuppressNulls());
            Object sv = field(w, "_suppressableValue");
            p.put("suppress", suppressKind(sv));
            if (sv != null && sv != BeanPropertyWriter.MARKER_FOR_EMPTY) {
                try {
                    p.put("suppressValue", mapper.writer().without(SerializationFeature.INDENT_OUTPUT).writeValueAsString(sv));
                } catch (Exception e) {
                    p.put("suppressValue", null);
                }
            }
            JsonSerializer<Object> ps = w.getSerializer();
            p.put("serializer", ps == null ? null : ps.getClass().getName());
            if (ps != null) {
                contentInclusion(p, ps);
                Object sort = field(ps, "_sortKeys");
                if (sort instanceof Boolean) {
                    p.put("sortKeys", sort);
                }
            }
            p.put("format", format(w.findPropertyFormat(sc, w.getType().getRawClass())));
            p.put("unwrapped", w.isUnwrapping());
            // Views only matter under an active view; record whether any are declared.
            p.put("views", w.getViews() != null && w.getViews().length > 0);
            JsonInclude.Value incl = w.findPropertyInclusion(sc, w.getType().getRawClass());
            p.put("inclusion", incl == null ? null : incl.getValueInclusion().name());
            p.put("contentInclusion", incl == null ? null : incl.getContentInclusion().name());
            p.put("typeInfo", w.getTypeSerializer() != null);
            p.put("nullSerializer", w.hasNullSerializer());
            props.add(p);
        }
        out.put("properties", props);
        out.put("anyGetter", field(bs, "_anyGetterWriter") != null);
        out.put("filter", field(bs, "_propertyFilterId") != null);
        out.put("objectId", field(bs, "_objectIdWriter") != null);
        Object shape = field(bs, "_serializationShape");
        out.put("shape", shape == null ? null : shape.toString());
        return out;
    }

    // ---- beans: reading

    private Map<String, Object> beanDeser(JavaType t, BeanDeserializerBase bd) {
        Map<String, Object> out = new LinkedHashMap<>();
        ValueInstantiator vi = bd.getValueInstantiator();
        BeanDescription desc = dc.introspect(t);
        Map<String, List<String>> aliases = new LinkedHashMap<>();
        for (BeanPropertyDefinition def : desc.findProperties()) {
            List<String> a = new ArrayList<>();
            for (PropertyName n : def.findAliases()) { a.add(n.getSimpleName()); }
            aliases.put(def.getName(), a);
        }

        Map<String, Object> creator = new LinkedHashMap<>();
        if (vi.canCreateFromObjectWith()) {
            creator.put("kind", "properties");
            creator.put("member", member(vi.getWithArgsCreator()));
            List<Object> params = new ArrayList<>();
            for (SettableBeanProperty sp : vi.getFromObjectArguments(dc)) {
                params.add(settable(sp, aliases));
            }
            creator.put("params", params);
        } else if (vi.canCreateUsingDelegate() || vi.canCreateUsingArrayDelegate()) {
            creator.put("kind", "delegating");
            creator.put("member", member(vi.getDelegateCreator()));
            JavaType dt = vi.getDelegateType(dc);
            creator.put("delegateType", dt == null ? null : describe(dt));
        } else if (vi.canCreateUsingDefault()) {
            creator.put("kind", "default");
            creator.put("member", member(vi.getDefaultCreator()));
        } else {
            creator.put("kind", "none");
        }
        creator.put("fromString", vi.canCreateFromString());
        creator.put("fromInt", vi.canCreateFromInt());
        creator.put("fromLong", vi.canCreateFromLong());
        creator.put("fromDouble", vi.canCreateFromDouble());
        creator.put("fromBoolean", vi.canCreateFromBoolean());
        out.put("creator", creator);

        List<Object> props = new ArrayList<>();
        Iterator<SettableBeanProperty> it = bd.properties();
        while (it.hasNext()) {
            props.add(settable(it.next(), aliases));
        }
        out.put("properties", props);
        out.put("ignoreAllUnknown", field(bd, "_ignoreAllUnknown"));
        out.put("ignored", sorted(field(bd, "_ignorableProps")));
        out.put("included", sorted(field(bd, "_includableProps")));
        out.put("anySetter", field(bd, "_anySetter") != null);
        out.put("unwrapped", field(bd, "_unwrappedPropertyHandler") != null);
        out.put("externalTypeId", field(bd, "_externalTypeIdHandler") != null);
        out.put("objectId", field(bd, "_objectIdReader") != null);
        out.put("injectables", field(bd, "_injectables") != null);
        out.put("views", field(bd, "_needViewProcesing"));
        Object bpm = field(bd, "_beanProperties");
        out.put("caseInsensitive", bpm instanceof BeanPropertyMap ? field(bpm, "_caseInsensitive") : "unavailable");
        return out;
    }

    private Map<String, Object> settable(SettableBeanProperty sp, Map<String, List<String>> aliases) {
        Map<String, Object> p = new LinkedHashMap<>();
        p.put("name", sp.getName());
        p.put("property", sp.getClass().getName());
        p.put("type", describe(sp.getType()));
        p.put("member", member(sp.getMember()));
        int creatorIndex = -1;
        try {
            creatorIndex = sp.getCreatorIndex();
        } catch (IllegalStateException e) {
            // not a creator property
        }
        p.put("creatorIndex", creatorIndex);
        p.put("required", sp.isRequired());
        List<String> a = aliases.get(sp.getName());
        p.put("aliases", a == null ? new ArrayList<>() : a);
        JsonDeserializer<Object> vd = sp.getValueDeserializer();
        p.put("deserializer", vd == null ? null : vd.getClass().getName());
        p.put("typeInfo", sp.getValueTypeDeserializer() != null);
        p.put("format", format(sp.findPropertyFormat(dc, sp.getType().getRawClass())));
        p.put("nulls", sp.getMetadata().getValueNulls() == null ? null : sp.getMetadata().getValueNulls().name());
        p.put("contentNulls", sp.getMetadata().getContentNulls() == null ? null : sp.getMetadata().getContentNulls().name());
        p.put("views", sp.hasViews());
        p.put("managedReference", sp.getManagedReferenceName());
        p.put("injectable", sp.getInjectableValueId() != null);
        return p;
    }

    // ---- shared pieces

    private static Map<String, Object> member(AnnotatedMember m) {
        if (m == null) {
            return null;
        }
        Map<String, Object> out = new LinkedHashMap<>();
        if (m instanceof AnnotatedMethod) {
            out.put("kind", "method");
            out.put("params", paramTypes((AnnotatedWithParams) m));
        } else if (m instanceof AnnotatedField) {
            out.put("kind", "field");
        } else if (m instanceof AnnotatedConstructor) {
            out.put("kind", "constructor");
            out.put("params", paramTypes((AnnotatedWithParams) m));
        } else if (m instanceof AnnotatedParameter) {
            AnnotatedParameter ap = (AnnotatedParameter) m;
            out.put("kind", "parameter");
            out.put("index", ap.getIndex());
            out.put("owner", member(ap.getOwner()));
        } else {
            out.put("kind", m.getClass().getName());
        }
        out.put("class", m.getDeclaringClass().getName());
        out.put("name", m.getName());
        out.put("static", java.lang.reflect.Modifier.isStatic(m.getMember() == null ? 0 : m.getMember().getModifiers()));
        return out;
    }

    private static List<String> paramTypes(AnnotatedWithParams m) {
        List<String> out = new ArrayList<>();
        for (int i = 0; i < m.getParameterCount(); i++) {
            out.add(m.getRawParameterType(i).getName());
        }
        return out;
    }

    private static Map<String, Object> format(JsonFormat.Value f) {
        if (f == null) {
            return null;
        }
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("shape", f.getShape().name());
        out.put("pattern", f.hasPattern() ? f.getPattern() : null);
        out.put("timezone", f.hasTimeZone() ? f.getTimeZone().getID() : null);
        out.put("locale", f.hasLocale() ? f.getLocale().toString() : null);
        out.put("lenient", f.hasLenient() ? f.getLenient() : null);
        Map<String, Object> feats = new TreeMap<>();
        for (JsonFormat.Feature x : JsonFormat.Feature.values()) {
            Boolean b = f.getFeature(x);
            if (b != null) {
                feats.put(x.name(), b);
            }
        }
        out.put("features", feats);
        return out;
    }

    private static Object sorted(Object set) {
        if (set == null) {
            return new ArrayList<>();
        }
        if (set instanceof java.util.Collection) {
            List<String> out = new ArrayList<>();
            for (Object o : (java.util.Collection<?>) set) { out.add(String.valueOf(o)); }
            java.util.Collections.sort(out);
            return out;
        }
        return "unavailable";
    }

    /** Reads a private field through the class hierarchy; "unavailable" never collides with a real value we test for. */
    private static Object field(Object target, String name) {
        if (target == null) {
            return null;
        }
        for (Class<?> c = target.getClass(); c != null; c = c.getSuperclass()) {
            try {
                Field f = c.getDeclaredField(name);
                f.setAccessible(true);
                return f.get(target);
            } catch (NoSuchFieldException e) {
                // keep looking up
            } catch (Exception e) {
                return null;
            }
        }
        return null;
    }
}
