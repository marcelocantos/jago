// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rec;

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
 * rt/web/README.md, "For the witness".
 */
final class Witness {
    private Witness() { }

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
        for (Map.Entry<RequestMappingInfo, HandlerMethod> e : mapping.getHandlerMethods().entrySet()) {
            RequestMappingInfo info = e.getKey();
            HandlerMethod hm = e.getValue();
            if (hm.getBeanType().getName().startsWith("recorder.rec.") || hm.getBeanType().getName().startsWith("org.springframework.")) {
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
            Class<?> type = org.springframework.util.ClassUtils.resolveClassName(name, Witness.class.getClassLoader());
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
            if (type == null || type.getName().startsWith("org.springframework.")) {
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
                    Class<?> type = org.springframework.util.ClassUtils.resolveClassName((String) name, Witness.class.getClassLoader());
                    List<String> supers = new ArrayList<>();
                    for (Class<?> c = type.getSuperclass(); c != null && c != Object.class; c = c.getSuperclass()) { supers.add(c.getName()); }
                    exceptionTypes.put((String) name, supers);
                }
            }
        }
        out.put("exceptionTypes", exceptionTypes);
        out.put("messageConverters", messageConverters(ctx));
        return out;
    }

    /**
     * The message converters Spring MVC writes and reads bodies with, in order, with the media
     * types each supports: negotiation depends on the list, so the pack must see it.
     */
    private static List<Map<String, Object>> messageConverters(ApplicationContext ctx) {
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
            out.add(m);
        }
        return out;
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

    /**
     * Whether Spring writes the method's return value as a response body: the rule of
     * RequestResponseBodyMethodProcessor.supportsReturnType, @ResponseBody on the method or
     * on its containing (bean) class, directly or as a meta-annotation (@RestController).
     * Without it a String is a view name, and any other object a model attribute.
     */
    static boolean writesBody(Class<?> beanType, Method m) {
        return AnnotatedElementUtils.hasAnnotation(beanType, org.springframework.web.bind.annotation.ResponseBody.class)
                || AnnotatedElementUtils.hasAnnotation(m, org.springframework.web.bind.annotation.ResponseBody.class);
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
}
