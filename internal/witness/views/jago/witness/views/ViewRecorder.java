// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness.views;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.servlet.http.HttpSession;
import java.io.IOException;
import java.io.StringWriter;
import java.io.Writer;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Collection;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import org.springframework.beans.BeanUtils;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ApplicationListener;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.core.convert.ConversionService;
import org.springframework.core.io.Resource;
import org.springframework.core.io.support.PathMatchingResourcePatternResolver;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.validation.BindingResult;
import org.springframework.validation.FieldError;
import org.springframework.validation.ObjectError;
import org.springframework.web.servlet.HandlerInterceptor;
import org.springframework.web.servlet.ModelAndView;
import org.springframework.web.servlet.View;
import org.springframework.web.servlet.handler.MappedInterceptor;
import org.springframework.web.servlet.support.RequestContextUtils;
import org.thymeleaf.ITemplateEngine;
import org.thymeleaf.engine.AbstractTemplateHandler;
import org.thymeleaf.model.ICDATASection;
import org.thymeleaf.model.ICloseElementTag;
import org.thymeleaf.model.IComment;
import org.thymeleaf.model.IDocType;
import org.thymeleaf.model.IOpenElementTag;
import org.thymeleaf.model.IProcessingInstruction;
import org.thymeleaf.model.IStandaloneElementTag;
import org.thymeleaf.model.ITemplateEvent;
import org.thymeleaf.model.IText;
import org.thymeleaf.model.IXMLDeclaration;
import org.thymeleaf.templatemode.TemplateMode;
import org.thymeleaf.templateparser.markup.HTMLTemplateParser;
import org.thymeleaf.templateresource.StringTemplateResource;

/**
 * Runs inside the real application and writes down what each view was
 * rendered from: for a request that carries the header X-Jago-Case, the
 * view name, the model as a typed tree, the binding errors, the locale
 * and whether the session was new. At start it also writes Thymeleaf's
 * own parsed event stream of every template. It changes nothing the
 * application sends.
 *
 * <p>Enabled by the system property jago.views.out, the directory
 * written to; jago.views.packages names the application's package.
 */
public final class ViewRecorder implements ApplicationContextInitializer<ConfigurableApplicationContext>,
        ApplicationListener<ApplicationReadyEvent> {

    @Override
    public void initialize(ConfigurableApplicationContext context) {
        if (System.getProperty("jago.views.out") == null) {
            return;
        }
        context.addBeanFactoryPostProcessor(factory -> factory.registerSingleton("jagoViewRecorder",
                new MappedInterceptor(null, new Recorder(context))));
    }

    @Override
    public void onApplicationEvent(ApplicationReadyEvent event) {
        String out = System.getProperty("jago.views.out");
        if (out == null) {
            return;
        }
        try {
            events(event.getApplicationContext(), Path.of(out, "events.json"));
            System.out.println("jago views: ready");
        } catch (IOException e) {
            throw new IllegalStateException("jago views: cannot write the parsed templates", e);
        }
    }

    private static void events(ConfigurableApplicationContext ctx, Path out) throws IOException {
        var configuration = ctx.getBean(ITemplateEngine.class).getConfiguration();
        Map<String, Object> templates = new TreeMap<>();
        var resolver = new PathMatchingResourcePatternResolver(ctx.getClassLoader());
        for (Resource r : resolver.getResources("classpath*:templates/**/*.html")) {
            String url = r.getURL().toString();
            String name = url.substring(url.lastIndexOf("/templates/") + "/templates/".length(), url.length() - ".html".length());
            String source = r.getContentAsString(StandardCharsets.UTF_8);
            List<Object> events = new ArrayList<>();
            new HTMLTemplateParser(2, 4096).parseStandalone(configuration, null, name, null,
                    new StringTemplateResource(source), TemplateMode.HTML, false, new AbstractTemplateHandler() {
                        private void add(String kind, ITemplateEvent e) {
                            StringWriter w = new StringWriter();
                            try {
                                e.write(w);
                            } catch (IOException x) {
                                throw new IllegalStateException(x);
                            }
                            events.add(List.of(kind, w.toString()));
                        }

                        @Override public void handleText(IText e) { add("text", e); }
                        @Override public void handleComment(IComment e) { add("other", e); }
                        @Override public void handleDocType(IDocType e) { add("other", e); }
                        @Override public void handleXMLDeclaration(IXMLDeclaration e) { add("other", e); }
                        @Override public void handleProcessingInstruction(IProcessingInstruction e) { add("other", e); }
                        @Override public void handleCDATASection(ICDATASection e) { add("cdata", e); }
                        @Override public void handleStandaloneElement(IStandaloneElementTag e) {
                            add(e.isSynthetic() ? "synthetic" : "standalone", e);
                        }
                        @Override public void handleOpenElement(IOpenElementTag e) {
                            add(e.isSynthetic() ? "synthetic" : "open", e);
                        }
                        @Override public void handleCloseElement(ICloseElementTag e) {
                            add(e.isSynthetic() ? "synthetic" : e.isUnmatched() ? "unmatched" : "close", e);
                        }
                    });
            templates.put(name, events);
        }
        Files.writeString(out, json(templates), StandardCharsets.UTF_8);
    }

    /** The interceptor every handler mapping picks up. */
    private static final class Recorder implements HandlerInterceptor {
        private final ConfigurableApplicationContext ctx;

        Recorder(ConfigurableApplicationContext ctx) {
            this.ctx = ctx;
        }

        @Override
        public void postHandle(HttpServletRequest request, HttpServletResponse response, Object handler,
                ModelAndView mav) throws Exception {
            String name = request.getHeader("X-Jago-Case");
            if (name == null || mav == null || mav.getViewName() == null || mav.getViewName().startsWith("redirect:")
                    || mav.getViewName().startsWith("forward:")) {
                return;
            }
            if (!name.matches("[A-Za-z0-9_-]+(/[A-Za-z0-9_.-]+)*")) {
                throw new IllegalArgumentException("jago views: case name " + name);
            }
            // What the view is handed: the path variables, then the model.
            Map<String, Object> merged = new LinkedHashMap<>();
            if (request.getAttribute(View.PATH_VARIABLES) instanceof Map<?, ?> vars) {
                vars.forEach((k, v) -> merged.put((String) k, v));
            }
            merged.putAll(mav.getModel());
            Map<String, Object> model = new LinkedHashMap<>();
            Map<String, Object> bindings = new LinkedHashMap<>();
            String prefix = BindingResult.MODEL_KEY_PREFIX;
            for (var e : merged.entrySet()) {
                if (e.getKey().startsWith(prefix)) {
                    BindingResult result = (BindingResult) e.getValue();
                    if (result.hasErrors()) {
                        bindings.put(e.getKey().substring(prefix.length()), errors(result));
                    }
                } else {
                    model.put(e.getKey(), value(e.getValue(), new IdentityHashMap<>()));
                }
            }
            HttpSession session = request.getSession(false);
            Map<String, Object> record = new LinkedHashMap<>();
            record.put("view", mav.getViewName());
            record.put("locale", RequestContextUtils.getLocale(request).toString());
            record.put("new_session", session != null && session.isNew());
            record.put("model", model);
            record.put("errors", bindings);
            Path out = Path.of(System.getProperty("jago.views.out"), name + ".json");
            Files.createDirectories(out.getParent());
            Files.writeString(out, json(record) + "\n", StandardCharsets.UTF_8);
        }

        private List<Object> errors(BindingResult result) {
            List<Object> out = new ArrayList<>();
            for (ObjectError error : result.getAllErrors()) {
                Map<String, Object> m = new LinkedHashMap<>();
                if (error instanceof FieldError field) {
                    m.put("field", field.getField());
                    m.put("rejected", value(field.getRejectedValue(), new IdentityHashMap<>()));
                    m.put("binding_failure", field.isBindingFailure());
                }
                m.put("codes", error.getCodes() == null ? List.of() : List.of(error.getCodes()));
                m.put("arguments", error.getArguments() == null ? 0 : error.getArguments().length);
                m.put("default", error.getDefaultMessage());
                out.add(m);
            }
            return out;
        }

        /**
         * A value of the model: text, numbers and booleans as
         * themselves, a date and a list tagged, an object of the
         * application's as its bean properties with its toString().
         */
        private Object value(Object v, Map<Object, Object> path) {
            if (v == null || v instanceof String || v instanceof Boolean || v instanceof Integer || v instanceof Long
                    || v instanceof Short || v instanceof Byte) {
                return v;
            }
            if (v instanceof LocalDate date) {
                return Map.of("date", date.toString());
            }
            String packages = System.getProperty("jago.views.packages");
            boolean application = v.getClass().getName().startsWith(packages + ".");
            if (!application) {
                if (v instanceof Collection<?> c) {
                    List<Object> list = new ArrayList<>();
                    for (Object o : c) {
                        list.add(value(o, path));
                    }
                    return Map.of("list", list);
                }
                return Map.of("opaque", v.getClass().getName());
            }
            if (path.put(v, v) != null) {
                return Map.of("opaque", "cycle");
            }
            Map<String, Object> props = new TreeMap<>();
            Map<String, Object> patterns = new TreeMap<>();
            for (var p : BeanUtils.getPropertyDescriptors(v.getClass())) {
                Method read = p.getReadMethod();
                if (read == null || p.getName().equals("class")) {
                    continue;
                }
                try {
                    read.setAccessible(true);
                    props.put(p.getName(), value(read.invoke(v), path));
                } catch (ReflectiveOperationException e) {
                    throw new IllegalStateException("jago views: reading " + p.getName(), e);
                }
                DateTimeFormat format = format(v.getClass(), p.getName(), read);
                if (format != null) {
                    // A style or ISO format depends on the locale: left
                    // empty, which the renderer refuses.
                    patterns.put(p.getName(), format.pattern());
                }
            }
            Map<String, Object> bean = new LinkedHashMap<>();
            bean.put("bean", v.getClass().getName());
            bean.put("str", String.valueOf(v));
            bean.put("props", props);
            if (!patterns.isEmpty()) {
                bean.put("patterns", patterns);
            }
            ConversionService conversion = ctx.getBean("mvcConversionService", ConversionService.class);
            if (conversion.canConvert(v.getClass(), String.class)) {
                bean.put("printed", conversion.convert(v, String.class));
            }
            path.remove(v);
            return bean;
        }

        private static DateTimeFormat format(Class<?> type, String property, Method read) {
            DateTimeFormat format = read.getAnnotation(DateTimeFormat.class);
            for (Class<?> c = type; format == null && c != null; c = c.getSuperclass()) {
                for (Field f : c.getDeclaredFields()) {
                    if (f.getName().equals(property)) {
                        format = f.getAnnotation(DateTimeFormat.class);
                    }
                }
            }
            return format;
        }
    }

    private static String json(Object v) {
        StringBuilder sb = new StringBuilder(1 << 16);
        json(sb, v);
        return sb.toString();
    }

    private static void json(StringBuilder sb, Object v) {
        if (v instanceof Map<?, ?> m) {
            sb.append('{');
            String comma = "";
            for (var e : m.entrySet()) {
                sb.append(comma);
                json(sb, String.valueOf(e.getKey()));
                sb.append(':');
                json(sb, e.getValue());
                comma = ",";
            }
            sb.append('}');
        } else if (v instanceof Collection<?> c) {
            sb.append('[');
            String comma = "";
            for (Object o : c) {
                sb.append(comma);
                json(sb, o);
                comma = ",";
            }
            sb.append(']');
        } else if (v instanceof String s) {
            sb.append('"');
            for (int i = 0; i < s.length(); i++) {
                char c = s.charAt(i);
                if (c == '"' || c == '\\') {
                    sb.append('\\').append(c);
                } else if (c < 0x20) {
                    sb.append(String.format("\\u%04x", (int) c));
                } else {
                    sb.append(c);
                }
            }
            sb.append('"');
        } else {
            sb.append(v);
        }
    }
}
