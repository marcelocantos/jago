// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import jakarta.validation.Validator;
import jakarta.validation.metadata.BeanDescriptor;
import jakarta.validation.metadata.ConstraintDescriptor;
import jakarta.validation.metadata.ContainerElementTypeDescriptor;
import jakarta.validation.metadata.PropertyDescriptor;
import java.lang.annotation.Annotation;
import java.lang.reflect.Array;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import org.springframework.context.ApplicationContext;
import org.springframework.core.MethodParameter;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.core.annotation.AnnotationUtils;
import org.springframework.core.annotation.MergedAnnotation;
import org.springframework.core.annotation.MergedAnnotations;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.method.ControllerAdviceBean;
import org.springframework.web.method.HandlerMethod;
import org.springframework.web.servlet.mvc.method.RequestMappingInfo;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;

/**
 * The validation and Spring MVC halves of the witness: what Hibernate
 * Validator resolved for a class, and what Spring MVC registered. See
 * rt/web/README.md, "For the witness". The reference implementation is
 * rt/web's recorder (testdata/recorder/.../rec/Witness.java); this is
 * that code with an entry point. Compiled only when Spring MVC and
 * Jakarta Validation are on the application's class path; Witness
 * reaches it by name.
 */
public final class MvcDump {
    private MvcDump() { }

    // ---- bean validation

    static Map<String, Object> validation(Validator validator, List<String> classes) throws Exception {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("format", 1);
        Map<String, Object> types = new LinkedHashMap<>();
        // The classes asked for, and every application class validation cascades into from them.
        java.util.ArrayDeque<String> pending = new java.util.ArrayDeque<>(classes);
        while (!pending.isEmpty()) {
            String name = pending.poll();
            if (types.containsKey(name)) {
                continue;
            }
            Class<?> c = Class.forName(name);
            BeanDescriptor bd = validator.getConstraintsForClass(c);
            Map<String, Object> t = new LinkedHashMap<>();
            t.put("constrained", bd.isBeanConstrained());
            t.put("classConstraints", constraints(bd.getConstraintDescriptors()));
            Map<String, Object> props = new TreeMap<>();
            for (PropertyDescriptor pd : bd.getConstrainedProperties()) {
                Map<String, Object> p = new LinkedHashMap<>();
                p.put("type", genericType(c, pd.getPropertyName(), pd.getElementClass()));
                // Whether Spring's BeanWrapper can read the property (it has a getter):
                // binding errors carry the field's type only then.
                java.beans.PropertyDescriptor bean = org.springframework.beans.BeanUtils.getPropertyDescriptor(c, pd.getPropertyName());
                p.put("readable", bean != null && bean.getReadMethod() != null);
                p.put("cascaded", pd.isCascaded());
                p.put("constraints", constraints(pd.getConstraintDescriptors()));
                p.put("elements", elements(pd.getConstrainedContainerElementTypes()));
                props.put(pd.getPropertyName(), p);
                if (pd.isCascaded() || !pd.getConstrainedContainerElementTypes().isEmpty()) {
                    for (Class<?> reached : classesIn(genericTypeOf(c, pd.getPropertyName()))) {
                        if (!reached.isPrimitive() && !reached.getName().startsWith("java.") && !reached.isArray()) {
                            pending.add(reached.getName());
                        }
                    }
                }
            }
            t.put("properties", props);
            types.put(name, t);
        }
        out.put("types", types);
        return out;
    }

    private static java.lang.reflect.Type genericTypeOf(Class<?> c, String property) {
        for (Class<?> k = c; k != null; k = k.getSuperclass()) {
            try {
                return k.getDeclaredField(property).getGenericType();
            } catch (NoSuchFieldException e) {
                // look further up
            }
        }
        return null;
    }

    /** The classes a type names: itself, its type arguments, an array's component. */
    private static List<Class<?>> classesIn(java.lang.reflect.Type t) {
        List<Class<?>> out = new ArrayList<>();
        if (t instanceof Class<?> k) {
            out.add(k.isArray() ? k.getComponentType() : k);
        } else if (t instanceof java.lang.reflect.ParameterizedType pt) {
            out.addAll(classesIn(pt.getRawType()));
            for (java.lang.reflect.Type a : pt.getActualTypeArguments()) { out.addAll(classesIn(a)); }
        } else if (t instanceof java.lang.reflect.GenericArrayType g) {
            out.addAll(classesIn(g.getGenericComponentType()));
        }
        return out;
    }

    private static String genericType(Class<?> c, String property, Class<?> fallback) {
        for (Class<?> k = c; k != null; k = k.getSuperclass()) {
            try {
                return k.getDeclaredField(property).getGenericType().getTypeName();
            } catch (NoSuchFieldException e) {
                // look further up
            }
        }
        return fallback.getTypeName();
    }

    private static List<Object> elements(Collection<ContainerElementTypeDescriptor> in) {
        List<Object> out = new ArrayList<>();
        for (ContainerElementTypeDescriptor e : in) {
            Map<String, Object> m = new LinkedHashMap<>();
            m.put("container", e.getContainerClass().getName());
            m.put("typeArgument", e.getTypeArgumentIndex());
            m.put("cascaded", e.isCascaded());
            m.put("constraints", constraints(e.getConstraintDescriptors()));
            m.put("elements", elements(e.getConstrainedContainerElementTypes()));
            out.add(m);
        }
        return out;
    }

    private static List<Object> constraints(Collection<ConstraintDescriptor<?>> in) {
        List<Map<String, Object>> out = new ArrayList<>();
        for (ConstraintDescriptor<?> cd : in) {
            Map<String, Object> m = new LinkedHashMap<>();
            m.put("annotation", cd.getAnnotation().annotationType().getName());
            m.put("message", cd.getMessageTemplate());
            Map<String, Object> attrs = new TreeMap<>();
            for (Map.Entry<String, Object> e : cd.getAttributes().entrySet()) {
                attrs.put(e.getKey(), plain(e.getValue()));
            }
            m.put("attributes", attrs);
            // The application's own ConstraintValidator classes (the annotation's
            // @Constraint(validatedBy)); empty for the standard constraints.
            List<String> validatedBy = new ArrayList<>();
            jakarta.validation.Constraint meta = cd.getAnnotation().annotationType().getAnnotation(jakarta.validation.Constraint.class);
            if (meta != null) {
                for (Class<?> v : meta.validatedBy()) { validatedBy.add(v.getName()); }
            }
            m.put("validatedBy", validatedBy);
            m.put("reportAsSingle", cd.isReportAsSingleViolation());
            @SuppressWarnings({"unchecked", "rawtypes"})
            Collection<ConstraintDescriptor<?>> composing = (Collection) cd.getComposingConstraints();
            m.put("composing", constraints(composing));
            out.add(m);
        }
        out.sort((a, b) -> String.valueOf(a.get("annotation")).compareTo(String.valueOf(b.get("annotation"))));
        return new ArrayList<>(out);
    }

    private static Object plain(Object v) {
        if (v == null || v instanceof String || v instanceof Number || v instanceof Boolean) {
            return v;
        }
        if (v instanceof Class) {
            return ((Class<?>) v).getName();
        }
        if (v instanceof Enum) {
            return ((Enum<?>) v).name();
        }
        if (v.getClass().isArray()) {
            List<Object> out = new ArrayList<>();
            for (int i = 0; i < Array.getLength(v); i++) {
                out.add(plain(Array.get(v, i)));
            }
            return out;
        }
        if (v instanceof Annotation) {
            return AnnotationUtils.getAnnotationAttributes((Annotation) v, true, true);
        }
        return String.valueOf(v);
    }

    // ---- Spring MVC

    static Map<String, Object> mvc(ApplicationContext ctx, RequestMappingHandlerMapping mapping, Validator validator) {
        Map<?, ?> corsLookup = corsLookup(mapping);
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("format", 1);
        List<Map<String, Object>> routes = new ArrayList<>();
        Map<String, Object> controllers = new TreeMap<>();
        // The types the converters are asked about (canWrite, canRead), by the
        // spelling the dump uses for them.
        ConverterTypes types = new ConverterTypes();
        for (Map.Entry<RequestMappingInfo, HandlerMethod> e : mapping.getHandlerMethods().entrySet()) {
            RequestMappingInfo info = e.getKey();
            HandlerMethod hm = e.getValue();
            if (isBootErrorController(hm.getBeanType())) {
                // Boot's /error controller: rt/web implements Boot's error handling itself.
                continue;
            }
            Map<String, Object> r = new LinkedHashMap<>();
            r.put("controller", hm.getBeanType().getName());
            r.put("method", hm.getMethod().toGenericString());
            r.put("paths", new ArrayList<>(new java.util.TreeSet<>(info.getPatternValues())));
            r.put("methods", strings(info.getMethodsCondition().getMethods()));
            r.put("params", strings(info.getParamsCondition().getExpressions()));
            r.put("headers", strings(info.getHeadersCondition().getExpressions()));
            r.put("consumes", strings(info.getConsumesCondition().getExpressions()));
            r.put("produces", strings(info.getProducesCondition().getExpressions()));
            r.put("responseStatus", responseStatus(hm.getMethod()));
            List<Object> params = new ArrayList<>();
            for (MethodParameter mp : hm.getMethodParameters()) {
                Map<String, Object> p = new LinkedHashMap<>();
                p.put("name", mp.getParameterName());
                p.put("type", mp.getGenericParameterType().getTypeName());
                // What Spring's messages quote: the qualified parameter type, and the
                // TypeDescriptor a failed conversion names (annotations included).
                p.put("qualifiedType", org.springframework.util.ClassUtils.getQualifiedName(mp.getParameterType()));
                p.put("typeDescriptor", new org.springframework.core.convert.TypeDescriptor(mp).toString());
                p.put("nestedTypeDescriptor", mp.getParameterType() == java.util.Optional.class
                        ? new org.springframework.core.convert.TypeDescriptor(mp.nested()).toString() : null);
                List<Object> anns = new ArrayList<>();
                for (Annotation a : mp.getParameterAnnotations()) {
                    Map<String, Object> am = new LinkedHashMap<>();
                    am.put("type", a.annotationType().getName());
                    am.put("attributes", new TreeMap<>(plainMap(AnnotationUtils.getAnnotationAttributes(mp.getParameter(), a))));
                    anns.add(am);
                }
                p.put("annotations", anns);
                params.add(p);
            }
            r.put("parameters", params);
            r.put("returns", hm.getMethod().getGenericReturnType().getTypeName());
            types.write(hm.getMethod().getGenericReturnType());
            for (MethodParameter mp : hm.getMethodParameters()) {
                if (mp.hasParameterAnnotation(org.springframework.web.bind.annotation.RequestBody.class)) {
                    types.read(mp.getGenericParameterType(), hm.getBeanType());
                }
            }
            types.handlerReturns(hm.getBeanType());
            r.put("responseBody", writesBody(hm.getBeanType(), hm.getMethod()));
            r.put("cors", cors(corsLookup.get(hm)));
            r.put("methodValidation", methodValidation(ctx, validator, hm));
            routes.add(r);
            controllers.computeIfAbsent(hm.getBeanType().getName(), k -> exceptionHandlers(hm.getBeanType()));
        }
        routes.sort((a, b) -> (a.get("controller") + " " + a.get("method")).compareTo(b.get("controller") + " " + b.get("method")));
        out.put("routes", routes);
        out.put("controllers", controllers);
        // What advice selectors (assignableTypes, annotations) match a controller by.
        Map<String, Object> controllerTypes = new TreeMap<>();
        for (String name : controllers.keySet()) {
            Class<?> type = org.springframework.util.ClassUtils.resolveClassName(name, MvcDump.class.getClassLoader());
            Map<String, Object> t = new LinkedHashMap<>();
            java.util.Set<String> assignable = new java.util.LinkedHashSet<>();
            for (Class<?> c = type; c != null; c = c.getSuperclass()) { assignable.add(c.getName()); }
            for (Class<?> c : org.springframework.util.ClassUtils.getAllInterfacesForClass(type)) { assignable.add(c.getName()); }
            t.put("assignable", new ArrayList<>(assignable));
            List<String> annotations = new ArrayList<>();
            for (MergedAnnotation<?> ma : MergedAnnotations.from(type, MergedAnnotations.SearchStrategy.TYPE_HIERARCHY)) {
                String an = ma.getType().getName();
                if (!an.startsWith("java.lang.annotation.") && !annotations.contains(an)) { annotations.add(an); }
            }
            t.put("annotations", annotations);
            controllerTypes.put(name, t);
        }
        out.put("controllerTypes", controllerTypes);
        List<Object> advice = new ArrayList<>();
        for (ControllerAdviceBean bean : ControllerAdviceBean.findAnnotatedBeans(ctx)) {
            Class<?> type = bean.getBeanType();
            if (type == null || (type.getName().startsWith("org.springframework.") && !isApplicationClass(type))) {
                Map<String, Object> a = new LinkedHashMap<>();
                a.put("class", type == null ? null : type.getName());
                a.put("order", bean.getOrder());
                a.put("framework", true);
                advice.add(a);
                continue;
            }
            Map<String, Object> a = new LinkedHashMap<>();
            a.put("class", type.getName());
            a.put("order", bean.getOrder());
            MergedAnnotation<?> ca = MergedAnnotations.from(type, MergedAnnotations.SearchStrategy.TYPE_HIERARCHY)
                    .get("org.springframework.web.bind.annotation.ControllerAdvice");
            a.put("basePackages", ca.isPresent() ? strings(java.util.Arrays.asList(ca.getStringArray("basePackages"))) : null);
            a.put("basePackageClasses", ca.isPresent() ? strings(java.util.Arrays.asList(ca.getStringArray("basePackageClasses"))) : null);
            a.put("assignableTypes", ca.isPresent() ? strings(java.util.Arrays.asList(ca.getStringArray("assignableTypes"))) : null);
            a.put("annotations", ca.isPresent() ? strings(java.util.Arrays.asList(ca.getStringArray("annotations"))) : null);
            a.put("handlers", exceptionHandlers(type));
            types.handlerReturns(type);
            advice.add(a);
        }
        out.put("advice", advice);
        // The superclasses of every exception type a handler names, nearest first: Spring
        // picks, among the handlers whose type the thrown exception is an instance of,
        // the one fewest superclass steps away.
        Map<String, Object> exceptionTypes = new TreeMap<>();
        List<Object> all = new ArrayList<>(controllers.values());
        for (Object a : advice) {
            Object hs = ((Map<?, ?>) a).get("handlers");
            if (hs != null) { all.add(hs); }
        }
        for (Object hs : all) {
            for (Object h : (List<?>) hs) {
                for (Object name : (List<?>) ((Map<?, ?>) h).get("exceptions")) {
                    Class<?> type = org.springframework.util.ClassUtils.resolveClassName((String) name, MvcDump.class.getClassLoader());
                    List<String> supers = new ArrayList<>();
                    for (Class<?> c = type.getSuperclass(); c != null && c != Object.class; c = c.getSuperclass()) { supers.add(c.getName()); }
                    exceptionTypes.put((String) name, supers);
                }
            }
        }
        out.put("exceptionTypes", exceptionTypes);
        out.put("messageConverters", messageConverters(ctx, types));
        return out;
    }

    /**
     * The types the message converters are asked about, keyed by the dump's spelling: every
     * handler and exception handler return type, every @RequestBody type (with the controller
     * class Spring passes as the context class), Boot's error body and ProblemDetail.
     */
    static final class ConverterTypes {
        final Map<String, java.lang.reflect.Type> writes = new TreeMap<>();
        final Map<String, java.lang.reflect.Type> reads = new TreeMap<>();
        final Map<String, Class<?>> readContext = new TreeMap<>();

        ConverterTypes() {
            java.lang.reflect.Type errorBody = org.springframework.core.ResolvableType.forClassWithGenerics(Map.class, String.class, Object.class).getType();
            writes.put(errorBody.getTypeName(), errorBody);
            try {
                Class<?> pd = Class.forName("org.springframework.http.ProblemDetail", false, MvcDump.class.getClassLoader());
                writes.put(pd.getName(), pd);
            } catch (ClassNotFoundException e) {
                // Spring 5: no ProblemDetail.
            }
        }

        /**
         * A return type, keyed as rt/web looks it up: ResponseEntity and HttpEntity taken off,
         * repeatedly, from the type's spelling (rt/web returnKinds, nestedType).
         */
        void write(java.lang.reflect.Type t) {
            org.springframework.core.ResolvableType rt = org.springframework.core.ResolvableType.forType(t);
            String key = t.getTypeName();
            for (String inner; (inner = nested(key, "org.springframework.http.ResponseEntity", "org.springframework.http.HttpEntity")) != null; ) {
                key = inner;
                rt = rt.as(org.springframework.http.HttpEntity.class).getGeneric(0);
            }
            writes.put(key, rt.getType());
        }

        /**
         * A @RequestBody type, keyed as rt/web looks it up: Optional, HttpEntity and
         * RequestEntity taken off, repeatedly (rt/web readKinds).
         */
        void read(java.lang.reflect.Type t, Class<?> context) {
            org.springframework.core.ResolvableType rt = org.springframework.core.ResolvableType.forType(t);
            String key = t.getTypeName();
            for (String inner; (inner = nested(key, "java.util.Optional", "org.springframework.http.HttpEntity", "org.springframework.http.RequestEntity")) != null; ) {
                key = inner;
                rt = rt.getGeneric(0);
            }
            reads.put(key, rt.getType());
            readContext.put(key, context);
        }

        /** The type argument of a spelling "C<T>" for one of the classes, else null. */
        static String nested(String t, String... classes) {
            for (String c : classes) {
                if (t.startsWith(c + "<") && t.endsWith(">")) {
                    return t.substring(c.length() + 1, t.length() - 1).trim();
                }
            }
            return null;
        }

        void handlerReturns(Class<?> type) {
            for (Method m : type.getMethods()) {
                if (AnnotatedElementUtils.findMergedAnnotation(m, ExceptionHandler.class) != null) {
                    write(m.getGenericReturnType());
                }
            }
        }
    }

    /** The CorsConfiguration Spring registered for each handler method (@CrossOrigin, merged and defaulted). */
    private static Map<?, ?> corsLookup(RequestMappingHandlerMapping mapping) {
        try {
            java.lang.reflect.Field f = org.springframework.web.servlet.handler.AbstractHandlerMethodMapping.class.getDeclaredField("mappingRegistry");
            f.setAccessible(true);
            Object registry = f.get(mapping);
            java.lang.reflect.Field lookup = registry.getClass().getDeclaredField("corsLookup");
            lookup.setAccessible(true);
            return (Map<?, ?>) lookup.get(registry);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("the handler mapping's CORS registry is not where this recorder expects it", e);
        }
    }

    private static Map<String, Object> cors(Object config) {
        if (config == null) {
            return null;
        }
        org.springframework.web.cors.CorsConfiguration c = (org.springframework.web.cors.CorsConfiguration) config;
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("allowedOrigins", c.getAllowedOrigins());
        out.put("allowedOriginPatterns", c.getAllowedOriginPatterns());
        out.put("allowedMethods", c.getAllowedMethods());
        out.put("allowedHeaders", c.getAllowedHeaders());
        out.put("exposedHeaders", c.getExposedHeaders());
        out.put("allowCredentials", c.getAllowCredentials());
        out.put("allowPrivateNetwork", c.getAllowPrivateNetwork());
        out.put("maxAge", c.getMaxAge());
        return out;
    }

    /**
     * How Spring validates the method's arguments beyond a @Valid body: "aop" when the
     * controller class (or an interface of it) is @Validated and the bean is proxied by the
     * MethodValidationPostProcessor, "builtin" for Spring MVC's own method validation,
     * "none" otherwise; with the constraints the validator sees on each parameter.
     */
    private static Map<String, Object> methodValidation(ApplicationContext ctx, Validator validator, HandlerMethod hm) {
        Map<String, Object> out = new LinkedHashMap<>();
        Object bean = hm.getBean() instanceof String name ? ctx.getBean(name) : hm.getBean();
        boolean validated = AnnotatedElementUtils.hasAnnotation(hm.getBeanType(), org.springframework.validation.annotation.Validated.class);
        String mode = "none";
        if (validated && org.springframework.aop.support.AopUtils.isAopProxy(bean)) {
            mode = "aop";
        } else if (!validated && (hm.shouldValidateArguments() || hm.shouldValidateReturnValue())) {
            mode = "builtin";
        }
        out.put("mode", mode);
        List<Object> params = new ArrayList<>();
        Method m = hm.getMethod();
        jakarta.validation.metadata.MethodDescriptor md = validator.getConstraintsForClass(hm.getBeanType())
                .getConstraintsForMethod(m.getName(), m.getParameterTypes());
        if (md != null) {
            for (jakarta.validation.metadata.ParameterDescriptor pd : md.getParameterDescriptors()) {
                Map<String, Object> p = new LinkedHashMap<>();
                p.put("index", pd.getIndex());
                p.put("name", pd.getName());
                p.put("type", m.getGenericParameterTypes()[pd.getIndex()].getTypeName());
                p.put("cascaded", pd.isCascaded());
                p.put("constraints", constraints(pd.getConstraintDescriptors()));
                params.add(p);
            }
            Map<String, Object> rv = new LinkedHashMap<>();
            rv.put("cascaded", md.getReturnValueDescriptor().isCascaded());
            rv.put("constraints", constraints(md.getReturnValueDescriptor().getConstraintDescriptors()));
            out.put("returnValue", rv);
        }
        out.put("parameters", params);
        return out;
    }

    /**
     * The message converters Spring MVC writes and reads bodies with, in order, with the media
     * types each supports (rt/web's recorder, Witness.messageConverters): negotiation depends on
     * the list, and the pack refuses a converter it does not model.
     */
    private static List<Map<String, Object>> messageConverters(ApplicationContext ctx, ConverterTypes asked) {
        List<Map<String, Object>> out = new ArrayList<>();
        org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter adapter =
                ctx.getBean(org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter.class);
        for (org.springframework.http.converter.HttpMessageConverter<?> c : adapter.getMessageConverters()) {
            Map<String, Object> m = new LinkedHashMap<>();
            m.put("class", c.getClass().getName());
            List<String> types = new ArrayList<>();
            for (org.springframework.http.MediaType t : c.getSupportedMediaTypes()) {
                types.add(t.toString());
            }
            m.put("mediaTypes", types);
            // What Spring asks the converter about each type (rt/web W46): canWrite and
            // canRead with no media type, and getSupportedMediaTypes for the type.
            Map<String, Object> canWrite = new TreeMap<>();
            for (Map.Entry<String, java.lang.reflect.Type> e : asked.writes.entrySet()) {
                Map<String, Object> f = converterFact(c, e.getValue(), null, true);
                if (f != null) { canWrite.put(e.getKey(), f); }
            }
            Map<String, Object> canRead = new TreeMap<>();
            for (Map.Entry<String, java.lang.reflect.Type> e : asked.reads.entrySet()) {
                Map<String, Object> f = converterFact(c, e.getValue(), asked.readContext.get(e.getKey()), false);
                if (f != null) { canRead.put(e.getKey(), f); }
            }
            m.put("canWrite", canWrite);
            m.put("canRead", canRead);
            out.add(m);
        }
        return out;
    }

    /**
     * Whether a converter can write (or read) a type, as Spring MVC 6.2 and 7 ask it: a
     * GenericHttpMessageConverter with the generic type and the class, a SmartHttpMessageConverter
     * with the ResolvableType, any other with the class; the type arrives with its entity or
     * Optional wrapper taken off (ConverterTypes). The media types are getSupportedMediaTypes(class). Spring asks about the
     * returned value's runtime class; this asks about the declared one. Null when the converter
     * throws: the fact is then absent and rt/web assumes the converter's own media types.
     */
    @SuppressWarnings({"rawtypes", "unchecked"})
    private static Map<String, Object> converterFact(org.springframework.http.converter.HttpMessageConverter c, java.lang.reflect.Type type, Class<?> context, boolean write) {
        try {
            org.springframework.core.ResolvableType rt = org.springframework.core.ResolvableType.forType(type);
            java.lang.reflect.Type target = rt.getType();
            Class<?> raw = rt.toClass();
            boolean supported;
            Class<?> smart = smartConverter();
            if (c instanceof org.springframework.http.converter.GenericHttpMessageConverter g) {
                supported = write ? g.canWrite(target, raw, null) : g.canRead(target, context, null);
            } else if (smart != null && smart.isInstance(c)) {
                supported = write
                        ? (Boolean) smart.getMethod("canWrite", org.springframework.core.ResolvableType.class, Class.class, org.springframework.http.MediaType.class).invoke(c, rt, raw, null)
                        : (Boolean) smart.getMethod("canRead", org.springframework.core.ResolvableType.class, org.springframework.http.MediaType.class).invoke(c, rt, null);
            } else {
                supported = write ? c.canWrite(raw, null) : c.canRead(raw, null);
            }
            List<String> types = new ArrayList<>();
            if (supported) {
                for (Object t : c.getSupportedMediaTypes(raw)) {
                    types.add(t.toString());
                }
            }
            Map<String, Object> f = new LinkedHashMap<>();
            f.put("supported", supported);
            f.put("mediaTypes", types);
            return f;
        } catch (Throwable e) {
            return null;
        }
    }

    private static Class<?> smartConverter() {
        try {
            return Class.forName("org.springframework.http.converter.SmartHttpMessageConverter", false, MvcDump.class.getClassLoader());
        } catch (ClassNotFoundException e) {
            return null;
        }
    }

    /**
     * Whether Spring writes the method's return value as a response body (rt/web's recorder,
     * Witness.writesBody): @ResponseBody on the method or its bean class, directly or as a
     * meta-annotation (@RestController).
     */
    static boolean writesBody(Class<?> beanType, Method m) {
        return AnnotatedElementUtils.hasAnnotation(beanType, org.springframework.web.bind.annotation.ResponseBody.class)
                || AnnotatedElementUtils.hasAnnotation(m, org.springframework.web.bind.annotation.ResponseBody.class);
    }

    private static List<Object> exceptionHandlers(Class<?> type) {
        List<Map<String, Object>> out = new ArrayList<>();
        for (Method m : type.getMethods()) {
            ExceptionHandler eh = AnnotatedElementUtils.findMergedAnnotation(m, ExceptionHandler.class);
            if (eh == null) {
                continue;
            }
            Map<String, Object> h = new LinkedHashMap<>();
            h.put("method", m.toGenericString());
            List<String> types = new ArrayList<>();
            for (Class<?> c : eh.value()) { types.add(c.getName()); }
            if (types.isEmpty()) {
                for (Class<?> c : m.getParameterTypes()) {
                    if (Throwable.class.isAssignableFrom(c)) { types.add(c.getName()); }
                }
            }
            h.put("exceptions", types);
            List<String> parameters = new ArrayList<>();
            for (java.lang.reflect.Type t : m.getGenericParameterTypes()) { parameters.add(t.getTypeName()); }
            h.put("parameters", parameters);
            h.put("responseStatus", responseStatus(m));
            h.put("returns", m.getGenericReturnType().getTypeName());
            h.put("responseBody", writesBody(type, m));
            out.add(h);
        }
        out.sort((a, b) -> String.valueOf(a.get("method")).compareTo(String.valueOf(b.get("method"))));
        return new ArrayList<>(out);
    }

    private static Map<String, Object> responseStatus(Method m) {
        ResponseStatus rs = AnnotatedElementUtils.findMergedAnnotation(m, ResponseStatus.class);
        if (rs == null) {
            return null;
        }
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("code", rs.code().value());
        out.put("reason", rs.reason());
        return out;
    }

    private static Map<String, Object> plainMap(Map<String, Object> in) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (Map.Entry<String, Object> e : in.entrySet()) {
            out.put(e.getKey(), plain(e.getValue()));
        }
        return out;
    }

    private static List<String> strings(Collection<?> in) {
        List<String> out = new ArrayList<>();
        for (Object o : in) { out.add(String.valueOf(o)); }
        return out;
    }

    /**
     * Whether a class was loaded from the application's own classes
     * (BOOT-INF/classes), not from a dependency jar. The recorder this
     * comes from told Spring's classes by package; an application may
     * live under org.springframework too (spring-petclinic-rest does).
     */
    static boolean isApplicationClass(Class<?> c) {
        java.security.CodeSource cs = c.getProtectionDomain() == null ? null : c.getProtectionDomain().getCodeSource();
        if (cs == null || cs.getLocation() == null) {
            return false;
        }
        String loc = cs.getLocation().toString();
        return loc.contains("BOOT-INF/classes") || loc.endsWith("/classes/");
    }

    /** Whether a controller is Spring Boot's error controller (Boot 3 or Boot 4 package). */
    static boolean isBootErrorController(Class<?> c) {
        for (Class<?> k = c; k != null; k = k.getSuperclass()) {
            for (Class<?> i : org.springframework.util.ClassUtils.getAllInterfacesForClass(k)) {
                if (i.getName().startsWith("org.springframework.boot.") && i.getSimpleName().equals("ErrorController")) {
                    return true;
                }
            }
        }
        return false;
    }

    // ---- entry point

    /** What the JSON and validation dumps must describe, read off the MVC dump. */
    public static final class Needs {
        public final java.util.Set<String> json = new java.util.TreeSet<>();
        public final java.util.Set<String> validate = new java.util.TreeSet<>();
    }

    /** The MVC dump, and in needs the body types its handlers read and write. */
    public static Map<String, Object> mvc(ApplicationContext ctx, Needs needs) {
        RequestMappingHandlerMapping mapping = ctx.getBean("requestMappingHandlerMapping", RequestMappingHandlerMapping.class);
        Validator validator = validator(ctx);
        Map<String, Object> out = mvc(ctx, mapping, validator);
        for (Object o : (List<?>) out.get("routes")) {
            Map<?, ?> r = (Map<?, ?>) o;
            body(needs, (String) r.get("returns"));
            for (Object p : (List<?>) r.get("parameters")) {
                Map<?, ?> pm = (Map<?, ?>) p;
                boolean isBody = false;
                boolean valid = false;
                for (Object a : (List<?>) pm.get("annotations")) {
                    String t = (String) ((Map<?, ?>) a).get("type");
                    isBody |= t.equals("org.springframework.web.bind.annotation.RequestBody");
                    valid |= t.equals("jakarta.validation.Valid") || t.equals("org.springframework.validation.annotation.Validated");
                }
                if (isBody) {
                    String type = unwrap((String) pm.get("type"), "java.util.Optional");
                    body(needs, type);
                    if (valid && type.indexOf('<') < 0 && !type.startsWith("java.")) {
                        needs.validate.add(type);
                    }
                }
            }
        }
        List<Object> handlerLists = new ArrayList<>(((Map<?, ?>) out.get("controllers")).values());
        for (Object a : (List<?>) out.get("advice")) {
            Object hs = ((Map<?, ?>) a).get("handlers");
            if (hs != null) {
                handlerLists.add(hs);
            }
        }
        for (Object hs : handlerLists) {
            for (Object h : (List<?>) hs) {
                body(needs, (String) ((Map<?, ?>) h).get("returns"));
            }
        }
        return out;
    }

    /** The validation dump for the classes asked for. */
    public static Map<String, Object> validation(ApplicationContext ctx, List<String> classes) throws Exception {
        return validation(validator(ctx), classes);
    }

    private static Validator validator(ApplicationContext ctx) {
        Validator v = ctx.getBeanProvider(Validator.class).getIfUnique();
        if (v == null && ctx.containsBean("defaultValidator")) {
            v = ctx.getBean("defaultValidator", Validator.class);
        }
        if (v == null) {
            v = jakarta.validation.Validation.buildDefaultValidatorFactory().getValidator();
        }
        return v;
    }

    private static String unwrap(String generic, String raw) {
        String t = generic.replace(" ", "");
        if (t.startsWith(raw + "<") && t.endsWith(">")) {
            return t.substring(raw.length() + 1, t.length() - 1);
        }
        return t;
    }

    /** A type a handler reads or writes as a JSON body: ResponseEntity unwrapped; what rt/web writes itself left out. */
    private static void body(Needs needs, String generic) {
        String t = unwrap(generic, "org.springframework.http.ResponseEntity");
        switch (t) {
            case "void", "java.lang.Void", "java.lang.String", "?", "java.lang.Object",
                    "org.springframework.http.ProblemDetail", "org.springframework.http.ResponseEntity":
                return;
            default:
                if (t.startsWith("?") || t.contains("<?")) {
                    return;
                }
                needs.json.add(t);
        }
    }
}
