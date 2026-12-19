// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.t29;

import java.io.IOException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.net.InetAddress;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.apache.catalina.Context;
import org.apache.catalina.connector.Connector;
import org.apache.catalina.startup.Tomcat;
import org.apache.coyote.AbstractProtocol;
import org.apache.tomcat.util.net.AbstractEndpoint;
import org.springframework.boot.WebApplicationType;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.boot.jackson.autoconfigure.JacksonAutoConfiguration;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.data.domain.PageImpl;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Pageable;
import org.springframework.data.domain.Sort;
import org.springframework.transaction.annotation.AnnotationTransactionAttributeSource;
import org.springframework.transaction.annotation.JtaTransactionAnnotationParser;
import org.springframework.transaction.interceptor.RuleBasedTransactionAttribute;
import org.springframework.transaction.interceptor.TransactionAttribute;
import tools.jackson.databind.json.JsonMapper;

/**
 * Records the Spring and Tomcat facts the PetClinic REST gaps follow.
 * The Tomcat connector is bound to 127.0.0.1 and is not started unless
 * that address is already set. Nothing here listens on another address.
 */
public class Record {

    public static void main(String[] args) throws Exception {
        StringBuilder o = new StringBuilder();
        o.append("{\n");
        placement(o);
        o.append(",\n");
        proxied(o);
        o.append(",\n");
        pages(o);
        o.append(",\n");
        jackson(o);
        o.append(",\n");
        redirect(o);
        o.append("\n}\n");
        // Boot logs to stdout, so the recording goes to the file named.
        Files.writeString(java.nio.file.Path.of(args[0]), o.toString());
    }

    /** What each attribute is asked to roll back on. */
    static final Throwable[] THROWN = {
        new RuntimeException("r"),
        new IllegalStateException("i"),
        new Exception("e"),
        new IOException("io"),
        new java.io.FileNotFoundException("fnf"),
        new Error("err"),
        new OutOfMemoryError("oom")
    };

    /**
     * The attribute Spring's AnnotationTransactionAttributeSource gives
     * every non-static method of each Placement class, as Spring Boot
     * configures it (publicMethodsOnly=false). A method with no
     * attribute is null.
     */
    static void placement(StringBuilder o) throws Exception {
        AnnotationTransactionAttributeSource source = new AnnotationTransactionAttributeSource(false);
        o.append("  \"placement\": [\n");
        boolean first = true;
        List<Class<?>> classes = new ArrayList<>(Arrays.asList(Placement.class.getDeclaredClasses()));
        classes.sort((a, b) -> a.getName().compareTo(b.getName()));
        for (Class<?> target : classes) {
            if (target.isInterface()) {
                continue;
            }
            // Every method the target declares or inherits from a class
            // (not Object), most specific first.
            Map<String, Method> methods = new LinkedHashMap<>();
            for (Class<?> c = target; c != null && c != Object.class; c = c.getSuperclass()) {
                for (Method m : c.getDeclaredMethods()) {
                    if (m.isSynthetic() || m.isBridge() || Modifier.isStatic(m.getModifiers())) {
                        continue;
                    }
                    methods.putIfAbsent(m.getName() + Arrays.toString(m.getParameterTypes()), m);
                }
            }
            List<Method> sorted = new ArrayList<>(methods.values());
            sorted.sort((a, b) -> a.getName().compareTo(b.getName()));
            for (Method m : sorted) {
                TransactionAttribute attr = source.getTransactionAttribute(m, target);
                if (!first) {
                    o.append(",\n");
                }
                first = false;
                o.append("    {\"class\": ").append(q(target.getSimpleName()));
                o.append(", \"method\": ").append(q(m.getName()));
                o.append(", \"declaredIn\": ").append(q(m.getDeclaringClass().getSimpleName()));
                if (attr == null) {
                    o.append(", \"attribute\": null}");
                } else {
                    o.append(", \"attribute\": ").append(q(attr.toString()));
                    o.append(", \"propagation\": ").append(attr.getPropagationBehavior());
                    o.append(", \"readOnly\": ").append(attr.isReadOnly());
                    o.append(", \"rollback\": {");
                    for (int t = 0; t < THROWN.length; t++) {
                        if (t > 0) {
                            o.append(", ");
                        }
                        o.append(q(THROWN[t].getClass().getName())).append(": ").append(attr.rollbackOn(THROWN[t]));
                    }
                    o.append("}}");
                }
            }
        }
        o.append("\n  ]");
    }

    /** A transaction manager that only counts what a proxy asks of it. */
    static class CountingManager implements org.springframework.transaction.PlatformTransactionManager {
        int begun;

        @Override
        public org.springframework.transaction.TransactionStatus getTransaction(org.springframework.transaction.TransactionDefinition def) {
            begun++;
            return new org.springframework.transaction.support.SimpleTransactionStatus();
        }

        @Override
        public void commit(org.springframework.transaction.TransactionStatus status) {}

        @Override
        public void rollback(org.springframework.transaction.TransactionStatus status) {}
    }

    /**
     * Whether a CGLIB proxy, as Spring Boot's auto-proxying builds it
     * (proxyTargetClass), starts a transaction when a method of each
     * visibility is called on it. The attribute source above answers for
     * private methods too; a proxy cannot intercept them.
     */
    static void proxied(StringBuilder o) throws Exception {
        AnnotationTransactionAttributeSource source = new AnnotationTransactionAttributeSource(false);
        o.append("  \"proxied\": [\n");
        boolean first = true;
        for (Class<?> cls : new Class<?>[] {Placement.Visibility.class, Placement.SpringVisibility.class, Placement.JtaClass.class}) {
            List<Method> methods = new ArrayList<>(Arrays.asList(cls.getDeclaredMethods()));
            methods.sort((a, b) -> a.getName().compareTo(b.getName()));
            for (Method m : methods) {
                CountingManager tm = new CountingManager();
                org.springframework.aop.framework.ProxyFactory factory = new org.springframework.aop.framework.ProxyFactory(cls.getDeclaredConstructor().newInstance());
                factory.setProxyTargetClass(true);
                org.springframework.transaction.interceptor.BeanFactoryTransactionAttributeSourceAdvisor advisor =
                    new org.springframework.transaction.interceptor.BeanFactoryTransactionAttributeSourceAdvisor();
                advisor.setTransactionAttributeSource(source);
                advisor.setAdvice(new org.springframework.transaction.interceptor.TransactionInterceptor(tm, source));
                factory.addAdvisor(advisor);
                Object proxy = factory.getProxy(Record.class.getClassLoader());
                m.setAccessible(true);
                m.invoke(proxy);
                if (!first) {
                    o.append(",\n");
                }
                first = false;
                o.append("    {\"class\": ").append(q(cls.getSimpleName())).append(", \"method\": ").append(q(m.getName()));
                o.append(", \"intercepted\": ").append(tm.begun > 0).append("}");
            }
        }
        o.append("\n  ]");
    }

    static void pages(StringBuilder o) {
        o.append("  \"pages\": [\n");
        boolean first = true;
        // Every page index, size, content length and total that tells
        // Spring Data's PageImpl total rule from a plain max().
        int[] indexes = {0, 1, 3};
        int[] sizes = {1, 2, 5, 20};
        int[] lengths = {0, 1, 2, 3, 5};
        long[] totals = {0, 1, 2, 3, 5, 10, 25, 100};
        for (int page : indexes) {
            for (int size : sizes) {
                for (int length : lengths) {
                    for (long total : totals) {
                        List<String> content = new ArrayList<>();
                        for (int i = 0; i < length; i++) {
                            content.add("x" + i);
                        }
                        recordPage(o, page, size, Sort.by("id"), content, total, first);
                        first = false;
                    }
                }
            }
        }
        recordPage(o, 2, 5, Sort.by(Sort.Direction.DESC, "name"), List.of(), 0, false);
        o.append("\n  ]");
        // A Pageable whose page size is zero: getTotalPages is 1, not the
        // ceiling of total over size.
        o.append(",\n  \"pageSizeZero\": [\n");
        Pageable zero = new Pageable() {
            public int getPageNumber() { return 0; }
            public int getPageSize() { return 0; }
            public long getOffset() { return 0; }
            public Sort getSort() { return Sort.unsorted(); }
            public Pageable next() { return this; }
            public Pageable previousOrFirst() { return this; }
            public Pageable first() { return this; }
            public Pageable withPage(int pageNumber) { return this; }
            public boolean hasPrevious() { return false; }
        };
        boolean firstZero = true;
        for (int length : new int[] {0, 2}) {
            for (long total : new long[] {0, 5}) {
                List<String> content = new ArrayList<>();
                for (int i = 0; i < length; i++) {
                    content.add("x" + i);
                }
                PageImpl<String> page = new PageImpl<>(content, zero, total);
                if (!firstZero) {
                    o.append(",\n");
                }
                firstZero = false;
                o.append("    {\"content\": ").append(length).append(", \"total\": ").append(total);
                o.append(", \"size\": ").append(page.getSize());
                o.append(", \"totalElements\": ").append(page.getTotalElements());
                o.append(", \"totalPages\": ").append(page.getTotalPages()).append("}");
            }
        }
        o.append("\n  ]");
        o.append(",\n  \"pageRejected\": [\n");
        reject(o, -1, 20, true);
        reject(o, 0, 0, false);
        reject(o, 0, -1, false);
        o.append("\n  ]");
        o.append(",\n  \"sortBy\": [\n");
        sortBy(o, true, "id");
        sortBy(o, false, "id", "name");
        sortBy(o, false, "");
        sortBy(o, false, " ");
        sortBy(o, false, "id", "");
        sortBy(o, false, "id", null);
        sortBy(o, false);
        sortBy(o, false, (String[]) null);
        o.append("\n  ]");
        o.append(",\n  \"pageBuild\": [\n");
        pageBuild(o, true, "null sort", () -> PageRequest.of(0, 20, (Sort) null));
        pageBuild(o, false, "null content", () -> new PageImpl<String>(null, PageRequest.of(0, 20, Sort.by("id")), 0));
        pageBuild(o, false, "null pageable", () -> new PageImpl<String>(List.of("a"), null, 1));
        pageBuild(o, false, "negative total", () -> new PageImpl<String>(List.of("a"), PageRequest.of(0, 20, Sort.by("id")), -1));
        o.append("\n  ]");
        // getContent is an unmodifiable copy: adding to it fails, and
        // changing the list the page was built from does not change it.
        List<String> source = new ArrayList<>(List.of("a", "b"));
        PageImpl<String> built = new PageImpl<>(source, PageRequest.of(0, 20, Sort.by("id")), 2);
        source.add("c");
        String addKind = "accepted";
        try {
            built.getContent().add("z");
        } catch (RuntimeException ex) {
            addKind = ex.getClass().getName();
        }
        o.append(",\n  \"pageContent\": {\"afterSourceGrew\": ").append(built.getContent().size());
        o.append(", \"add\": ").append(q(addKind)).append("}");
    }

    interface Builder {
        Object build();
    }

    static void pageBuild(StringBuilder o, boolean first, String what, Builder b) {
        if (!first) {
            o.append(",\n");
        }
        String kind = "accepted";
        String message = "";
        try {
            Object built = b.build();
            if (built instanceof PageImpl<?> page) {
                message = "total " + page.getTotalElements();
            }
        } catch (RuntimeException ex) {
            kind = ex.getClass().getName();
            message = ex.getMessage() == null ? "" : ex.getMessage();
        }
        o.append("    {\"what\": ").append(q(what)).append(", \"outcome\": ").append(q(kind));
        o.append(", \"message\": ").append(q(message)).append("}");
    }

    static void sortBy(StringBuilder o, boolean first, String... props) {
        if (!first) {
            o.append(",\n");
        }
        String kind = "accepted";
        String message = "";
        StringBuilder orders = new StringBuilder();
        try {
            Sort sort = Sort.by(props);
            for (Sort.Order order : sort) {
                if (orders.length() > 0) {
                    orders.append(",");
                }
                orders.append(order.getProperty()).append(":").append(order.getDirection().name());
            }
        } catch (RuntimeException ex) {
            kind = ex.getClass().getName();
            message = ex.getMessage() == null ? "" : ex.getMessage();
        }
        o.append("    {\"props\": ");
        if (props == null) {
            o.append("null");
        } else {
            o.append("[");
            for (int i = 0; i < props.length; i++) {
                if (i > 0) {
                    o.append(", ");
                }
                o.append(props[i] == null ? "null" : q(props[i]));
            }
            o.append("]");
        }
        o.append(", \"outcome\": ").append(q(kind)).append(", \"message\": ").append(q(message));
        o.append(", \"orders\": ").append(q(orders.toString())).append("}");
    }

    static void recordPage(StringBuilder o, int page, int size, Sort sort, List<String> content, long total, boolean first) {
        if (!first) {
            o.append(",\n");
        }
        PageRequest req = PageRequest.of(page, size, sort);
        PageImpl<String> impl = new PageImpl<>(content, req, total);
        Sort.Order order = sort.iterator().next();
        o.append("    {\"page\": ").append(page);
        o.append(", \"size\": ").append(size);
        o.append(", \"property\": ").append(q(order.getProperty()));
        o.append(", \"direction\": ").append(q(order.getDirection().name()));
        o.append(", \"offset\": ").append(req.getOffset());
        o.append(", \"total\": ").append(total);
        o.append(", \"content\": ").append(content.size());
        o.append(", \"number\": ").append(impl.getNumber());
        o.append(", \"gotSize\": ").append(impl.getSize());
        o.append(", \"totalElements\": ").append(impl.getTotalElements());
        o.append(", \"totalPages\": ").append(impl.getTotalPages());
        o.append("}");
    }

    static void reject(StringBuilder o, int page, int size, boolean first) {
        if (!first) {
            o.append(",\n");
        }
        String kind = "";
        String message = "";
        try {
            PageRequest.of(page, size, Sort.by("id"));
            kind = "accepted";
        } catch (RuntimeException ex) {
            kind = ex.getClass().getName();
            message = ex.getMessage() == null ? "" : ex.getMessage();
        }
        o.append("    {\"page\": ").append(page).append(", \"size\": ").append(size);
        o.append(", \"exception\": ").append(q(kind)).append(", \"message\": ").append(q(message)).append("}");
    }

    /**
     * What the application's own mapper does with JAXB annotations.
     * The mapper is the one Spring Boot's JacksonAutoConfiguration
     * builds from the application's class path and configuration, and
     * the type is the application's own Vet, which carries a bare
     * @XmlElement on getSpecialties.
     */
    static void jackson(StringBuilder o) throws Exception {
        Class<?> vetClass = Class.forName("org.springframework.samples.petclinic.model.Vet");
        Class<?> specialtyClass = Class.forName("org.springframework.samples.petclinic.model.Specialty");
        try (ConfigurableApplicationContext ctx = new SpringApplicationBuilder(JacksonAutoConfiguration.class)
                .web(WebApplicationType.NONE)
                .bannerMode(org.springframework.boot.Banner.Mode.OFF)
                .logStartupInfo(false)
                .run()) {
            JsonMapper mapper = ctx.getBean(JsonMapper.class);
            Object vet = vetClass.getDeclaredConstructor().newInstance();
            vetClass.getMethod("setId", Integer.class).invoke(vet, 7);
            vetClass.getMethod("setFirstName", String.class).invoke(vet, "James");
            vetClass.getMethod("setLastName", String.class).invoke(vet, "Carter");
            for (String[] row : new String[][] {{"2", "surgery"}, {"1", "radiology"}}) {
                Object specialty = specialtyClass.getDeclaredConstructor().newInstance();
                specialtyClass.getMethod("setId", Integer.class).invoke(specialty, Integer.valueOf(row[0]));
                specialtyClass.getMethod("setName", String.class).invoke(specialty, row[1]);
                vetClass.getMethod("addSpecialty", specialtyClass).invoke(vet, specialty);
            }
            String json = mapper.writeValueAsString(vet);
            Object back = mapper.readValue(json, vetClass);
            o.append("  \"jackson\": {\"modules\": [");
            int n = 0;
            for (Object module : mapper.registeredModules()) {
                if (n++ > 0) {
                    o.append(", ");
                }
                o.append(q(module.getClass().getName()));
            }
            o.append("], \"vetJson\": ").append(q(json));
            o.append(", \"vetRoundTrip\": ").append(q(mapper.writeValueAsString(back)));
            // A JAXB module on the class path would register itself
            // through the mapper's module discovery. Record whether the
            // application's class path has one at all.
            boolean jaxbModule = false;
            for (String name : new String[] {
                    "tools.jackson.module.jakarta.xmlbind.JakartaXmlBindAnnotationModule",
                    "tools.jackson.module.jaxb.JaxbAnnotationModule",
                    "com.fasterxml.jackson.module.jakarta.xmlbind.JakartaXmlBindAnnotationModule",
                    "com.fasterxml.jackson.module.jaxb.JaxbAnnotationModule"}) {
                try {
                    Class.forName(name);
                    jaxbModule = true;
                } catch (ClassNotFoundException expected) {
                    // not on the class path
                }
            }
            o.append(", \"jaxbModuleOnClassPath\": ").append(jaxbModule).append("}");
        }
    }

    static void redirect(StringBuilder o) throws Exception {
        InetAddress loop = InetAddress.getByName("127.0.0.1");
        Tomcat tomcat = new Tomcat();
        tomcat.setHostname("127.0.0.1");
        tomcat.setBaseDir(Files.createTempDirectory("jago-t29-tomcat").toString());
        Connector connector = new Connector();
        connector.setPort(0);
        connector.setProperty("address", "127.0.0.1");
        if (!(connector.getProtocolHandler() instanceof AbstractProtocol<?> protocol)) {
            throw new IllegalStateException("connector protocol is not AbstractProtocol");
        }
        Method getEndpoint = AbstractProtocol.class.getDeclaredMethod("getEndpoint");
        getEndpoint.setAccessible(true);
        AbstractEndpoint<?, ?> endpoint = (AbstractEndpoint<?, ?>) getEndpoint.invoke(protocol);
        endpoint.setAddress(loop);
        if (endpoint.getAddress() == null || !endpoint.getAddress().isLoopbackAddress()
                || !"127.0.0.1".equals(endpoint.getAddress().getHostAddress())) {
            throw new IllegalStateException("refusing to start Tomcat bound to " + endpoint.getAddress());
        }
        tomcat.setConnector(connector);
        // The application's server.servlet.context-path is "/petclinic/",
        // trailing slash included. Record the context path Tomcat stores.
        Context context = tomcat.addContext("/petclinic/", Files.createTempDirectory("jago-t29-doc").toString());
        Tomcat.addServlet(context, "redir", new jakarta.servlet.http.HttpServlet() {
            @Override
            protected void doGet(jakarta.servlet.http.HttpServletRequest req, jakarta.servlet.http.HttpServletResponse resp)
                    throws IOException {
                resp.sendRedirect(req.getServletContext().getContextPath() + "/swagger-ui/index.html");
            }
        });
        context.addServletMappingDecoded("/", "redir");
        // Re-check immediately before the bind.
        if (!"127.0.0.1".equals(endpoint.getAddress().getHostAddress())) {
            throw new IllegalStateException("refusing to start Tomcat bound to " + endpoint.getAddress());
        }
        tomcat.start();
        try {
            if (!"127.0.0.1".equals(endpoint.getAddress().getHostAddress())) {
                throw new IllegalStateException("Tomcat bound to " + endpoint.getAddress());
            }
            int port = connector.getLocalPort();
            String contextPath = context.getServletContext().getContextPath();
            HttpClient client = HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NEVER).build();
            HttpRequest request = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + "/petclinic/")).GET().build();
            HttpResponse<String> response = client.send(request, HttpResponse.BodyHandlers.ofString());
            // The expression the application itself injects, read off its
            // controller, and the value it is configured with.
            String expression = Class.forName("org.springframework.samples.petclinic.rest.controller.v1.RootRestControllerV1")
                    .getDeclaredField("servletContextPath")
                    .getAnnotation(org.springframework.beans.factory.annotation.Value.class).value();
            o.append("  \"redirect\": {\"expression\": ").append(q(expression));
            o.append(", \"configured\": ").append(q("/petclinic/"));
            o.append(", \"contextPath\": ").append(q(contextPath));
            o.append(", \"status\": ").append(response.statusCode());
            o.append(", \"location\": ").append(q(response.headers().firstValue("location").orElse("")));
            o.append(", \"bound\": \"127.0.0.1\"}");
        } finally {
            tomcat.stop();
            tomcat.destroy();
        }
    }

    static String q(String s) {
        return "\"" + s.replace("\\", "\\\\").replace("\"", "\\\"") + "\"";
    }
}
