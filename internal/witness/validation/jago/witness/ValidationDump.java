// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.witness;

import jakarta.validation.Validator;
import jakarta.validation.metadata.BeanDescriptor;
import jakarta.validation.metadata.ConstraintDescriptor;
import jakarta.validation.metadata.ContainerElementTypeDescriptor;
import jakarta.validation.metadata.PropertyDescriptor;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import org.springframework.context.ApplicationContext;

/**
 * The validation half of the witness: what Hibernate Validator resolved
 * for a class, and the constraints on a handler method. Compiled only
 * when Spring MVC and Jakarta Validation are on the application's class
 * path; MvcDump and Witness reach it by name.
 */
public final class ValidationDump {
    private ValidationDump() { }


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
                attrs.put(e.getKey(), MvcDump.plain(e.getValue()));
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

    /**
     * The constraints the validator sees on a handler method: its
     * parameters into params, its return value into out.
     */
    public static void methodConstraints(Object validator, Class<?> beanType, Method m, Map<String, Object> out, List<Object> params) {
        jakarta.validation.metadata.MethodDescriptor md = ((Validator) validator).getConstraintsForClass(beanType)
                .getConstraintsForMethod(m.getName(), m.getParameterTypes());
        if (md == null) {
            return;
        }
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

    /** The validation dump for the classes asked for. */
    public static Map<String, Object> validation(ApplicationContext ctx, List<String> classes) throws Exception {
        return validation(validator(ctx), classes);
    }

    public static Validator validator(ApplicationContext ctx) {
        Validator v = ctx.getBeanProvider(Validator.class).getIfUnique();
        if (v == null && ctx.containsBean("defaultValidator")) {
            v = ctx.getBean("defaultValidator", Validator.class);
        }
        if (v == null) {
            v = jakarta.validation.Validation.buildDefaultValidatorFactory().getValidator();
        }
        return v;
    }

}
