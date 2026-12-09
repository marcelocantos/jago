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
        for (String name : classes) {
            Class<?> c = Class.forName(name);
            BeanDescriptor bd = validator.getConstraintsForClass(c);
            Map<String, Object> t = new LinkedHashMap<>();
            t.put("constrained", bd.isBeanConstrained());
            t.put("classConstraints", constraints(bd.getConstraintDescriptors()));
            Map<String, Object> props = new TreeMap<>();
            for (PropertyDescriptor pd : bd.getConstrainedProperties()) {
                Map<String, Object> p = new LinkedHashMap<>();
                p.put("type", genericType(c, pd.getPropertyName(), pd.getElementClass()));
                p.put("cascaded", pd.isCascaded());
                p.put("constraints", constraints(pd.getConstraintDescriptors()));
                p.put("elements", elements(pd.getConstrainedContainerElementTypes()));
                props.put(pd.getPropertyName(), p);
            }
            t.put("properties", props);
            types.put(name, t);
        }
        out.put("types", types);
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

    static Map<String, Object> mvc(ApplicationContext ctx, RequestMappingHandlerMapping mapping) {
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
            routes.add(r);
            controllers.computeIfAbsent(hm.getBeanType().getName(), k -> exceptionHandlers(hm.getBeanType()));
        }
        routes.sort((a, b) -> (a.get("controller") + " " + a.get("method")).compareTo(b.get("controller") + " " + b.get("method")));
        out.put("routes", routes);
        out.put("controllers", controllers);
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
            h.put("responseStatus", responseStatus(m));
            h.put("returns", m.getGenericReturnType().getTypeName());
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
}
