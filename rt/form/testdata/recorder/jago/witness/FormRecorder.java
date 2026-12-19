// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.witness;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.aopalliance.intercept.MethodInterceptor;
import org.aopalliance.intercept.MethodInvocation;
import org.springframework.aop.framework.ProxyFactory;
import org.springframework.beans.BeanWrapperImpl;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationContext;
import org.springframework.context.ApplicationListener;
import org.springframework.context.MessageSource;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.i18n.LocaleContextHolder;
import org.springframework.core.annotation.AnnotatedElementUtils;
import org.springframework.stereotype.Controller;
import org.springframework.validation.BindingResult;
import org.springframework.validation.FieldError;
import org.springframework.validation.ObjectError;
import org.springframework.web.bind.WebDataBinder;
import org.springframework.web.bind.annotation.InitBinder;
import org.springframework.web.bind.annotation.ModelAttribute;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.context.request.RequestAttributes;
import org.springframework.web.context.request.RequestContextHolder;
import org.springframework.web.filter.OncePerRequestFilter;
import org.springframework.web.servlet.HandlerMapping;

/**
 * Records, beside a running PetClinic, what Spring's data binder and
 * validators made of each request: the model attributes before binding,
 * the binder's settings, and every bound object and BindingResult on
 * entry to the handler and on leaving it. A request that carries an
 * X-Case header is written to $FORMREC_OUT/&lt;case&gt;.json.
 */
@Configuration(proxyBeanMethods = false)
public class FormRecorder {
    private static final String EVENTS = "jago.formrec.events";
    private static final String OWNER = "org.springframework.samples.petclinic.owner.";

    @Bean
    static BeanPostProcessor formRecorderProxies(ApplicationContext ctx) {
        return new BeanPostProcessor() {
            @Override
            public Object postProcessAfterInitialization(Object bean, String name) {
                Class<?> c = bean.getClass();
                if (!c.getName().startsWith(OWNER) || !AnnotatedElementUtils.hasAnnotation(c, Controller.class)) {
                    return bean;
                }
                ProxyFactory pf = new ProxyFactory(bean);
                pf.setProxyTargetClass(true);
                pf.addAdvice((MethodInterceptor) inv -> record(ctx, inv));
                return pf.getProxy();
            }
        };
    }

    @Bean
    OncePerRequestFilter formRecorderFilter() {
        return new OncePerRequestFilter() {
            @Override
            protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
                    throws ServletException, IOException {
                String id = request.getHeader("X-Case");
                List<Object> events = new ArrayList<>();
                request.setAttribute(EVENTS, events);
                String thrown = null;
                try {
                    chain.doFilter(request, response);
                } catch (Exception e) {
                    thrown = e.toString();
                    throw e;
                } finally {
                    if (id != null) {
                        Map<String, Object> out = new LinkedHashMap<>();
                        List<Object> headers = new ArrayList<>();
                        for (String name : java.util.Collections.list(request.getHeaderNames())) {
                            for (String v : java.util.Collections.list(request.getHeaders(name))) {
                                headers.add(List.of(name, v));
                            }
                        }
                        out.put("headers", headers);
                        out.put("uriVars", request.getAttribute(HandlerMapping.URI_TEMPLATE_VARIABLES_ATTRIBUTE));
                        out.put("events", events);
                        if (thrown != null) {
                            out.put("thrown", thrown);
                        }
                        Files.writeString(Path.of(System.getenv("FORMREC_OUT"), id + ".events.json"), json(out),
                                StandardCharsets.UTF_8);
                    }
                }
            }
        };
    }

    /** The witness's own record of the constraints and property types. */
    @Bean
    ApplicationListener<ApplicationReadyEvent> formRecorderSchema(ApplicationContext ctx) {
        return ready -> {
            try {
                List<String> classes = List.of(OWNER + "Owner", OWNER + "Pet", OWNER + "Visit");
                Map<String, Object> out = new LinkedHashMap<>();
                out.put("validation", ValidationDump.validation(ctx, classes));
                Map<String, Object> types = new LinkedHashMap<>();
                for (String name : classes) {
                    BeanWrapperImpl w = new BeanWrapperImpl(Class.forName(name));
                    Map<String, Object> props = new java.util.TreeMap<>();
                    for (java.beans.PropertyDescriptor pd : w.getPropertyDescriptors()) {
                        if (pd.getWriteMethod() == null) {
                            continue;
                        }
                        Map<String, Object> p = new LinkedHashMap<>();
                        p.put("type", pd.getPropertyType().getName());
                        p.put("descriptor", w.getPropertyTypeDescriptor(pd.getName()).toString());
                        props.put(pd.getName(), p);
                    }
                    types.put(name, props);
                }
                out.put("properties", types);
                Files.writeString(Path.of(System.getenv("FORMREC_OUT"), "schema.json"), json(out),
                        StandardCharsets.UTF_8);
            } catch (Exception e) {
                throw new IllegalStateException(e);
            }
        };
    }

    @SuppressWarnings("unchecked")
    private static Object record(ApplicationContext ctx, MethodInvocation inv) throws Throwable {
        RequestAttributes ra = RequestContextHolder.getRequestAttributes();
        List<Object> events = ra == null ? null : (List<Object>) ra.getAttribute(EVENTS, RequestAttributes.SCOPE_REQUEST);
        Method m = inv.getMethod();
        boolean handler = AnnotatedElementUtils.hasAnnotation(m, RequestMapping.class);
        ModelAttribute model = m.getAnnotation(ModelAttribute.class);
        boolean init = m.isAnnotationPresent(InitBinder.class);
        if (events == null || !(handler || model != null || init)) {
            return inv.proceed();
        }
        if (handler) {
            events.add(snapshot(ctx, "enter", m, inv.getArguments()));
        }
        Object result;
        try {
            result = inv.proceed();
        } catch (Throwable t) {
            events.add(Map.of("event", "thrown", "method", m.getName(), "exception", t.getClass().getName()));
            throw t;
        }
        if (init) {
            WebDataBinder binder = (WebDataBinder) inv.getArguments()[0];
            Map<String, Object> e = new LinkedHashMap<>();
            e.put("event", "initBinder");
            e.put("objectName", binder.getObjectName());
            e.put("allowedFields", binder.getAllowedFields() == null ? null : Arrays.asList(binder.getAllowedFields()));
            events.add(e);
        } else if (model != null) {
            Map<String, Object> e = new LinkedHashMap<>();
            e.put("event", "modelAttribute");
            e.put("name", model.value().isEmpty() ? model.name() : model.value());
            e.put("value", bean(result));
            events.add(e);
        } else {
            Map<String, Object> e = snapshot(ctx, "exit", m, inv.getArguments());
            e.put("returned", String.valueOf(result instanceof String ? result : m.getReturnType().getSimpleName()));
            events.add(e);
        }
        return result;
    }

    private static Map<String, Object> snapshot(ApplicationContext ctx, String event, Method m, Object[] args) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("event", event);
        out.put("method", m.getName());
        out.put("locale", LocaleContextHolder.getLocale().toString());
        List<Object> beans = new ArrayList<>();
        List<Object> results = new ArrayList<>();
        for (Object arg : args) {
            if (arg instanceof BindingResult br) {
                results.add(bindingResult(ctx, br));
            } else if (arg != null && arg.getClass().getName().startsWith(OWNER)) {
                beans.add(bean(arg));
            }
        }
        out.put("beans", beans);
        out.put("bindingResults", results);
        return out;
    }

    private static Map<String, Object> bindingResult(ApplicationContext ctx, BindingResult br) {
        MessageSource messages = ctx;
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("objectName", br.getObjectName());
        List<Object> errors = new ArrayList<>();
        for (ObjectError o : br.getAllErrors()) {
            Map<String, Object> e = new LinkedHashMap<>();
            if (o instanceof FieldError f) {
                e.put("field", f.getField());
                e.put("rejectedValue", value(f.getRejectedValue()));
                e.put("bindingFailure", f.isBindingFailure());
            }
            e.put("code", o.getCode());
            e.put("codes", o.getCodes() == null ? List.of() : Arrays.asList(o.getCodes()));
            e.put("defaultMessage", o.getDefaultMessage());
            try {
                e.put("message", messages.getMessage(o, LocaleContextHolder.getLocale()));
            } catch (RuntimeException ex) {
                e.put("messageThrew", ex.getClass().getName());
            }
            errors.add(e);
        }
        out.put("errors", errors);
        out.put("suppressedFields", Arrays.asList(br.getSuppressedFields()));
        return out;
    }

    private static Object value(Object v) {
        if (v == null || v instanceof String) {
            return v;
        }
        if (v.getClass().isArray()) {
            return MvcDump.plain(v);
        }
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("class", v.getClass().getName());
        out.put("text", String.valueOf(v));
        return out;
    }

    /** A model object's properties; values other than text by toString. */
    private static Object bean(Object o) {
        if (o == null || !o.getClass().getName().startsWith(OWNER)) {
            return value(o);
        }
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("class", o.getClass().getName());
        BeanWrapperImpl w = new BeanWrapperImpl(o);
        for (String p : new String[] {"id", "firstName", "lastName", "address", "city", "telephone", "name",
                "birthDate", "type", "date", "description"}) {
            if (!w.isReadableProperty(p)) {
                continue;
            }
            Object v = w.getPropertyValue(p);
            out.put(p, v == null || v instanceof String || v instanceof Integer ? v : String.valueOf(v));
        }
        if (w.isReadableProperty("pets")) {
            List<Object> pets = new ArrayList<>();
            for (Object pet : (Iterable<?>) w.getPropertyValue("pets")) {
                pets.add(bean(pet));
            }
            out.put("pets", pets);
        }
        return out;
    }

    private static String json(Object v) {
        StringBuilder sb = new StringBuilder();
        json(sb, v);
        return sb.append('\n').toString();
    }

    private static void json(StringBuilder sb, Object v) {
        if (v == null || v instanceof Boolean || v instanceof Integer || v instanceof Long || v instanceof Double) {
            sb.append(v);
        } else if (v instanceof Map<?, ?> m) {
            sb.append('{');
            String sep = "";
            for (Map.Entry<?, ?> e : m.entrySet()) {
                sb.append(sep);
                json(sb, String.valueOf(e.getKey()));
                sb.append(':');
                json(sb, e.getValue());
                sep = ",";
            }
            sb.append('}');
        } else if (v instanceof Iterable<?> list) {
            sb.append('[');
            String sep = "";
            for (Object e : list) {
                sb.append(sep);
                json(sb, e);
                sep = ",";
            }
            sb.append(']');
        } else {
            sb.append('"');
            for (char c : String.valueOf(v).toCharArray()) {
                if (c == '"' || c == '\\') {
                    sb.append('\\').append(c);
                } else if (c < 0x20 || Character.isSurrogate(c)) {
                    sb.append(String.format("\\u%04x", (int) c));
                } else {
                    sb.append(c);
                }
            }
            sb.append('"');
        }
    }
}
