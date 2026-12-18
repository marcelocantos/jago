// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.witness;

import java.io.IOException;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationListener;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.core.env.ConfigurableEnvironment;
import org.springframework.core.env.EnumerablePropertySource;
import org.springframework.core.env.PropertySource;

/**
 * Runs inside the real application at build time and writes down what
 * Spring decided: the bean definitions it registered, the outcome of
 * every condition, the handler mappings, the security filter chains
 * and the environment. Spring is the witness; this class only reports.
 *
 * <p>Registered through META-INF/spring.factories. Enabled by the
 * system property {@code jago.witness.out}; with
 * {@code jago.witness.exit=true} the application stops once the report
 * is written.
 *
 * <p>Everything beyond the core container is reached by reflection, so
 * one build of this class serves Boot 2, 3 and 4.
 */
public final class Witness implements ApplicationListener<ApplicationReadyEvent> {
    public static final class ObserveInit implements ApplicationContextInitializer<ConfigurableApplicationContext> {
        @Override
        public void initialize(ConfigurableApplicationContext context) {
            if (System.getProperty("jago.witness.out") == null) return;
            context.addBeanFactoryPostProcessor(factory -> factory.addBeanPostProcessor(new Lifecycle.InitTrace()));
        }
    }

    @Override
    public void onApplicationEvent(ApplicationReadyEvent event) {
        String out = System.getProperty("jago.witness.out");
        if (out == null) {
            return;
        }
        ConfigurableApplicationContext ctx = event.getApplicationContext();
        if (ctx.getParent() != null) {
            return;
        }
        StringBuilder sb = new StringBuilder(1 << 20);
        sb.append("{\n");
        beans(sb, ctx);
        sb.append(",\n");
        Lifecycle.write(sb, ctx.getBeanFactory());
        sb.append(",\n");
        Schedules.write(sb, ctx.getBeanFactory());
        sb.append(",\n");
        conditions(sb, ctx);
        sb.append(",\n");
        mappings(sb, ctx);
        sb.append(",\n");
        security(sb, ctx);
        sb.append(",\n");
        beanProperties(sb, ctx);
        sb.append(",\n");
        environment(sb, ctx.getEnvironment());
        dumps(sb, ctx);
        sb.append("\n}\n");
        try {
            Files.writeString(Path.of(out), sb.toString(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            throw new IllegalStateException("jago witness: cannot write " + out, e);
        }
        if (Boolean.getBoolean("jago.witness.exit")) {
            Thread stopper = new Thread(() -> {
                int code = 0;
                try {
                    ctx.close();
                } catch (RuntimeException e) {
                    code = 3;
                }
                Runtime.getRuntime().halt(code);
            }, "jago-witness-exit");
            stopper.start();
        }
    }

    private static void beans(StringBuilder sb, ConfigurableApplicationContext ctx) {
        ConfigurableListableBeanFactory bf = ctx.getBeanFactory();
        Map<String, String> rows = new TreeMap<>();
        for (String name : bf.getBeanDefinitionNames()) {
            BeanDefinition bd = bf.getBeanDefinition(name);
            StringBuilder b = new StringBuilder("{");
            Class<?> type = null;
            try {
                type = bf.getType(name, false);
            } catch (RuntimeException | LinkageError e) {
                // Left null.
            }
            field(b, "type", type == null ? null : userClass(type).getName());
            b.append(',');
            field(b, "definition_class", bd.getBeanClassName());
            b.append(',');
            field(b, "factory_bean", bd.getFactoryBeanName());
            b.append(',');
            field(b, "factory_method", bd.getFactoryMethodName());
            if (type != null && bd.getFactoryMethodName() != null && suppliesProduct(bd, userClass(type))) {
                b.append(",\"product_class_argument\":true");
            }
            b.append(',');
            field(b, "scope", bd.getScope() == null || bd.getScope().isEmpty() ? "singleton" : bd.getScope());
            b.append(",\"role\":").append(bd.getRole());
            b.append(",\"primary\":").append(bd.isPrimary());
            b.append(",\"lazy\":").append(bd.isLazyInit());
            b.append(',');
            field(b, "resource", bd.getResourceDescription());
            b.append('}');
            rows.put(name, b.toString());
        }
        sb.append("\"beans\":{");
        join(sb, rows);
        sb.append('}');
    }

    // A registrar can pass the product class to a framework factory.
    // Record only a match with the observed type, never argument contents.
    // Do not instantiate another bean or perform conversions to find out.
    private static boolean suppliesProduct(BeanDefinition bd, Class<?> product) {
        var args = bd.getConstructorArgumentValues();
        var values = new ArrayList<>(args.getIndexedArgumentValues().values());
        values.addAll(args.getGenericArgumentValues());
        for (var holder : values) {
            Object v = holder.getValue();
            if (v == product || holder.getConvertedValue() == product ||
                    ("java.lang.Class".equals(holder.getType()) && product.getName().equals(v))) {
                return true;
            }
        }
        return false;
    }

    private static Class<?> userClass(Class<?> c) {
        while (c != null && c.getName().contains("$$")) {
            c = c.getSuperclass();
        }
        return c == null ? Object.class : c;
    }

    private static void conditions(StringBuilder sb, ConfigurableApplicationContext ctx) {
        Map<String, String> rows = new TreeMap<>();
        List<String> exclusions = new ArrayList<>();
        try {
            Class<?> reportClass = Class.forName("org.springframework.boot.autoconfigure.condition.ConditionEvaluationReport", false, Witness.class.getClassLoader());
            Object report = reportClass.getMethod("get", ConfigurableListableBeanFactory.class).invoke(null, ctx.getBeanFactory());
            Map<?, ?> bySource = (Map<?, ?>) reportClass.getMethod("getConditionAndOutcomesBySource").invoke(report);
            for (Map.Entry<?, ?> e : bySource.entrySet()) {
                Object outcomes = e.getValue();
                boolean full = (Boolean) outcomes.getClass().getMethod("isFullMatch").invoke(outcomes);
                StringBuilder b = new StringBuilder("{\"match\":").append(full).append(",\"outcomes\":[");
                boolean first = true;
                for (Object co : (Iterable<?>) outcomes) {
                    Object cond = co.getClass().getMethod("getCondition").invoke(co);
                    Object outcome = co.getClass().getMethod("getOutcome").invoke(co);
                    boolean match = (Boolean) outcome.getClass().getMethod("isMatch").invoke(outcome);
                    Object message = outcome.getClass().getMethod("getMessage").invoke(outcome);
                    if (!first) {
                        b.append(',');
                    }
                    first = false;
                    b.append('{');
                    field(b, "condition", cond.getClass().getName());
                    b.append(",\"match\":").append(match).append(',');
                    field(b, "message", String.valueOf(message));
                    b.append('}');
                }
                b.append("]}");
                rows.put(String.valueOf(e.getKey()), b.toString());
            }
            for (Object x : (Collection<?>) reportClass.getMethod("getExclusions").invoke(report)) {
                exclusions.add(String.valueOf(x));
            }
        } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
            rows.put("!error", quoted(String.valueOf(e)));
        }
        sb.append("\"conditions\":{");
        join(sb, rows);
        sb.append("},\"exclusions\":");
        strings(sb, exclusions);
    }

    private static void mappings(StringBuilder sb, ConfigurableApplicationContext ctx) {
        List<String> rows = new ArrayList<>();
        try {
            Class<?> hm = Class.forName("org.springframework.web.servlet.mvc.method.RequestMappingInfoHandlerMapping", false, Witness.class.getClassLoader());
            for (Object mapping : ctx.getBeansOfType(hm).values()) {
                Map<?, ?> methods = (Map<?, ?>) mapping.getClass().getMethod("getHandlerMethods").invoke(mapping);
                for (Map.Entry<?, ?> e : methods.entrySet()) {
                    Object info = e.getKey();
                    Object handler = e.getValue();
                    Method m = (Method) handler.getClass().getMethod("getMethod").invoke(handler);
                    Class<?> beanType = (Class<?>) handler.getClass().getMethod("getBeanType").invoke(handler);
                    StringBuilder b = new StringBuilder("{");
                    field(b, "info", String.valueOf(info));
                    b.append(',');
                    field(b, "class", userClass(beanType).getName());
                    b.append(',');
                    field(b, "method", m.getName());
                    b.append(',');
                    List<String> params = new ArrayList<>();
                    for (Class<?> p : m.getParameterTypes()) {
                        params.add(p.getName());
                    }
                    b.append("\"params\":");
                    strings(b, params);
                    b.append('}');
                    rows.add(b.toString());
                }
            }
        } catch (ClassNotFoundException e) {
            // Not a servlet MVC application.
        } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
            rows.add("{\"error\":" + quoted(String.valueOf(e)) + "}");
        }
        rows.sort(null);
        sb.append("\"mappings\":[");
        for (int i = 0; i < rows.size(); i++) {
            sb.append(i == 0 ? "\n" : ",\n").append(rows.get(i));
        }
        sb.append(']');
    }

    private static void security(StringBuilder sb, ConfigurableApplicationContext ctx) {
        List<String> rows = new ArrayList<>();
        try {
            Class<?> fcp = Class.forName("org.springframework.security.web.FilterChainProxy", false, Witness.class.getClassLoader());
            for (Object proxy : ctx.getBeansOfType(fcp).values()) {
                for (Object chain : (List<?>) fcp.getMethod("getFilterChains").invoke(proxy)) {
                    StringBuilder b = new StringBuilder("{");
                    Object matcher = null;
                    try {
                        matcher = chain.getClass().getMethod("getRequestMatcher").invoke(chain);
                    } catch (NoSuchMethodException e) {
                        // Not a DefaultSecurityFilterChain.
                    }
                    field(b, "matcher", String.valueOf(matcher));
                    List<String> filters = new ArrayList<>();
                    for (Object f : (List<?>) chain.getClass().getMethod("getFilters").invoke(chain)) {
                        filters.add(f.getClass().getName());
                    }
                    b.append(",\"filters\":");
                    strings(b, filters);
                    b.append('}');
                    rows.add(b.toString());
                }
            }
        } catch (ClassNotFoundException e) {
            // No Spring Security.
        } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
            rows.add("{\"error\":" + quoted(String.valueOf(e)) + "}");
        }
        sb.append("\"security_chains\":[");
        for (int i = 0; i < rows.size(); i++) {
            sb.append(i == 0 ? "\n" : ",\n").append(rows.get(i));
        }
        sb.append(']');
    }

    /**
     * Spring's own view of each application class as a bean (BeanUtils.getPropertyDescriptors,
     * through CachedIntrospectionResults, as BeanWrapper sees it): rt/jdbc's
     * BeanPropertySqlParameterSource and row mappers need it (jdbc.RegisterBean), and translated
     * classes have no reflection. The classes are those under Boot's auto-configuration
     * packages (the application's), concrete and not annotations. A class that does not load is
     * left out; an error reading the packages is recorded in bean_properties_error.
     */
    private static void beanProperties(StringBuilder sb, ConfigurableApplicationContext ctx) {
        Map<String, String> rows = new TreeMap<>();
        String error = null;
        try {
            ClassLoader loader = ctx.getClassLoader() != null ? ctx.getClassLoader() : Witness.class.getClassLoader();
            List<String> packages = org.springframework.boot.autoconfigure.AutoConfigurationPackages.has(ctx.getBeanFactory())
                    ? org.springframework.boot.autoconfigure.AutoConfigurationPackages.get(ctx.getBeanFactory()) : List.of();
            org.springframework.core.io.support.PathMatchingResourcePatternResolver resolver =
                    new org.springframework.core.io.support.PathMatchingResourcePatternResolver(loader);
            org.springframework.core.type.classreading.MetadataReaderFactory readers =
                    new org.springframework.core.type.classreading.SimpleMetadataReaderFactory(resolver);
            for (String pkg : packages) {
                for (org.springframework.core.io.Resource r : resolver.getResources("classpath*:" + pkg.replace('.', '/') + "/**/*.class")) {
                    org.springframework.core.type.ClassMetadata meta = readers.getMetadataReader(r).getClassMetadata();
                    if (meta.isInterface() || meta.isAbstract() || meta.isAnnotation() || (meta.hasEnclosingClass() && !meta.isIndependent())) {
                        continue;
                    }
                    Class<?> c;
                    try {
                        c = Class.forName(meta.getClassName(), false, loader);
                    } catch (ClassNotFoundException | LinkageError e) {
                        continue;
                    }
                    StringBuilder b = new StringBuilder("{\"no_arg_constructor\":");
                    boolean noArg;
                    try {
                        c.getDeclaredConstructor();
                        noArg = true;
                    } catch (NoSuchMethodException e) {
                        noArg = false;
                    }
                    b.append(noArg).append(",\"properties\":[");
                    boolean first = true;
                    for (java.beans.PropertyDescriptor pd : org.springframework.beans.BeanUtils.getPropertyDescriptors(c)) {
                        if (!first) {
                            b.append(',');
                        }
                        first = false;
                        b.append('{');
                        field(b, "name", pd.getName());
                        b.append(',');
                        field(b, "type", pd.getPropertyType() == null ? null : pd.getPropertyType().getName());
                        b.append(",\"read\":");
                        accessor(b, pd.getReadMethod());
                        b.append(",\"write\":");
                        accessor(b, pd.getWriteMethod());
                        b.append('}');
                    }
                    b.append("]}");
                    rows.put(c.getName(), b.toString());
                }
            }
        } catch (IOException | RuntimeException | LinkageError e) {
            error = String.valueOf(e);
        }
        sb.append("\"bean_properties\":{");
        join(sb, rows);
        sb.append("},");
        field(sb, "bean_properties_error", error);
    }

    private static void accessor(StringBuilder sb, Method m) {
        if (m == null) {
            sb.append("null");
            return;
        }
        sb.append('{');
        field(sb, "class", m.getDeclaringClass().getName());
        sb.append(',');
        field(sb, "name", m.getName());
        sb.append(",\"params\":");
        List<String> params = new ArrayList<>();
        for (Class<?> p : m.getParameterTypes()) {
            params.add(p.getName());
        }
        strings(sb, params);
        sb.append('}');
    }

    private static void environment(StringBuilder sb, ConfigurableEnvironment env) {
        sb.append("\"active_profiles\":");
        strings(sb, List.of(env.getActiveProfiles()));
        sb.append(",\"default_profiles\":");
        strings(sb, List.of(env.getDefaultProfiles()));
        List<String> sources = new ArrayList<>();
        Map<String, String> props = new TreeMap<>();
        for (PropertySource<?> ps : env.getPropertySources()) {
            sources.add(ps.getName());
            if (ps instanceof EnumerablePropertySource<?> eps && !ps.getName().equals("systemProperties") && !ps.getName().equals("systemEnvironment")) {
                for (String name : eps.getPropertyNames()) {
                    if (props.containsKey(name)) {
                        continue;
                    }
                    String v;
                    try {
                        v = env.getProperty(name);
                    } catch (RuntimeException e) {
                        v = "!unresolvable";
                    }
                    props.put(name, quoted(v == null ? "" : v));
                }
            }
        }
        sb.append(",\"property_sources\":");
        strings(sb, sources);
        sb.append(",\"properties\":{");
        join(sb, props);
        sb.append('}');
    }

    private static void join(StringBuilder sb, Map<String, String> rows) {
        boolean first = true;
        for (Map.Entry<String, String> e : rows.entrySet()) {
            sb.append(first ? "\n" : ",\n");
            first = false;
            sb.append(quoted(e.getKey())).append(':').append(e.getValue());
        }
    }

    private static void strings(StringBuilder sb, List<String> items) {
        sb.append('[');
        for (int i = 0; i < items.size(); i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(quoted(items.get(i)));
        }
        sb.append(']');
    }

    private static void field(StringBuilder sb, String name, String value) {
        sb.append(quoted(name)).append(':').append(value == null ? "null" : quoted(value));
    }

    /**
     * The MVC, JSON and validation dumps the web and JSON packs need
     * (rt/web and rt/json README, "For the witness"). Their classes are
     * compiled only when the application has Spring MVC, Jakarta
     * Validation and the Jackson line they are written for, so they are
     * reached by name. jago.witness.describe adds JSON types to the ones
     * the handlers read and write (comma-separated canonical names).
     */
    @SuppressWarnings("unchecked")
    private static void dumps(StringBuilder sb, ConfigurableApplicationContext ctx) {
        Map<String, Object> errors = new TreeMap<>();
        Object mvc = null;
        Object json = null;
        Object validation = null;
        Map<String, String> jsonErrors = new TreeMap<>();
        Class<?> mvcDump = null;
        try {
            mvcDump = Class.forName("jago.witness.MvcDump");
        } catch (ClassNotFoundException e) {
            errors.put("mvc", "not compiled: Spring MVC is not on the class path");
        }
        if (mvcDump != null && ctx.containsBean("requestMappingHandlerMapping")) {
            try {
                Class<?> needsClass = Class.forName("jago.witness.MvcDump$Needs");
                Object needs = needsClass.getConstructor().newInstance();
                mvc = mvcDump.getMethod("mvc", org.springframework.context.ApplicationContext.class, needsClass).invoke(null, ctx, needs);
                java.util.Set<String> roots = new java.util.TreeSet<>((java.util.Set<String>) needsClass.getField("json").get(needs));
                String extra = System.getProperty("jago.witness.describe", "");
                for (String t : extra.split(",")) {
                    if (!t.isBlank()) {
                        roots.add(t.trim());
                    }
                }
                List<String> validate = new ArrayList<>((java.util.Set<String>) needsClass.getField("validate").get(needs));
                try {
                    validation = Class.forName("jago.witness.ValidationDump")
                            .getMethod("validation", org.springframework.context.ApplicationContext.class, List.class).invoke(null, ctx, validate);
                } catch (ClassNotFoundException e) {
                    // No Jakarta Validation: Spring validates nothing, so there is nothing to dump.
                    errors.put("validation", "not compiled: Jakarta Validation is not on the class path");
                }
                try {
                    Class<?> jsonDump = Class.forName("jago.witness.JsonDump");
                    json = jsonDump.getMethod("dump", org.springframework.context.ApplicationContext.class, List.class, Map.class)
                            .invoke(null, ctx, new ArrayList<>(roots), jsonErrors);
                } catch (ClassNotFoundException e) {
                    errors.put("json", "not compiled: no Jackson line this witness knows is on the class path");
                }
            } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
                Throwable t = e instanceof java.lang.reflect.InvocationTargetException ite ? ite.getCause() : e;
                java.io.StringWriter w = new java.io.StringWriter();
                t.printStackTrace(new java.io.PrintWriter(w));
                errors.put("dumps", w.toString());
            }
        }
        sb.append(",\n\"mvc\":");
        Json.write(sb, mvc);
        sb.append(",\n\"json\":");
        Json.write(sb, json);
        sb.append(",\n\"validation\":");
        Json.write(sb, validation);
        sb.append(",\n\"json_errors\":");
        Json.write(sb, jsonErrors);
        sb.append(",\n\"dump_errors\":");
        Json.write(sb, errors);
    }

    static String quoted(String s) {
        StringBuilder sb = new StringBuilder(s.length() + 2);
        sb.append('"');
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            switch (c) {
                case '"' -> sb.append("\\\"");
                case '\\' -> sb.append("\\\\");
                case '\n' -> sb.append("\\n");
                case '\r' -> sb.append("\\r");
                case '\t' -> sb.append("\\t");
                default -> {
                    if (c < 0x20 || (c >= 0xD800 && c <= 0xDFFF)) {
                        sb.append(String.format("\\u%04x", (int) c));
                    } else {
                        sb.append(c);
                    }
                }
            }
        }
        return sb.append('"').toString();
    }
}
