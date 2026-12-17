// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.t29;

import jakarta.transaction.Transactional;
import jakarta.transaction.Transactional.TxType;
import jakarta.xml.bind.annotation.XmlElement;
import jakarta.xml.bind.annotation.XmlElementWrapper;
import java.io.IOException;
import java.lang.reflect.Method;
import java.net.InetAddress;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;
import org.apache.catalina.Context;
import org.apache.catalina.connector.Connector;
import org.apache.catalina.startup.Tomcat;
import org.apache.coyote.AbstractProtocol;
import org.apache.tomcat.util.net.AbstractEndpoint;
import org.springframework.data.domain.PageImpl;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Sort;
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

    @Transactional
    public void plain() {}

    @Transactional(rollbackOn = Exception.class)
    public void rollbackOnException() {}

    @Transactional(rollbackOn = IOException.class)
    public void rollbackOnIO() {}

    @Transactional(dontRollbackOn = RuntimeException.class)
    public void dontRollbackRuntime() {}

    @Transactional(dontRollbackOn = IllegalStateException.class)
    public void dontRollbackIllegalState() {}

    @Transactional(rollbackOn = Exception.class, dontRollbackOn = IllegalStateException.class)
    public void rollbackExceptionExceptIllegalState() {}

    @Transactional(rollbackOn = Exception.class, dontRollbackOn = Exception.class)
    public void rollbackAndDontOnException() {}

    @Transactional(value = TxType.REQUIRED)
    public void required() {}

    @Transactional(value = TxType.REQUIRES_NEW)
    public void requiresNew() {}

    @Transactional(value = TxType.MANDATORY)
    public void mandatory() {}

    @Transactional(value = TxType.SUPPORTS)
    public void supports() {}

    @Transactional(value = TxType.NOT_SUPPORTED)
    public void notSupported() {}

    @Transactional(value = TxType.NEVER)
    public void never() {}

    public static class VetLike {
        private final List<String> specialties = List.of("surgery", "dentistry");

        @XmlElement(name = "specialtyList")
        public List<String> getSpecialties() {
            return specialties;
        }

        @XmlElementWrapper(name = "specialtyWrap")
        @XmlElement(name = "specialty")
        public List<String> getWrapped() {
            return specialties;
        }
    }

    public static void main(String[] args) throws Exception {
        StringBuilder o = new StringBuilder();
        o.append("{\n");
        jta(o);
        o.append(",\n");
        pages(o);
        o.append(",\n");
        jackson(o);
        o.append(",\n");
        redirect(o);
        o.append("\n}\n");
        System.out.print(o);
    }

    static void jta(StringBuilder o) throws Exception {
        JtaTransactionAnnotationParser parser = new JtaTransactionAnnotationParser();
        Throwable[] thrown = {
            new RuntimeException("r"),
            new IllegalStateException("i"),
            new Exception("e"),
            new IOException("io"),
            new java.io.FileNotFoundException("fnf"),
            new Error("err"),
            new OutOfMemoryError("oom")
        };
        o.append("  \"jta\": [\n");
        Method[] methods = Record.class.getDeclaredMethods();
        List<Method> annotated = new ArrayList<>();
        for (Method m : methods) {
            if (m.getAnnotation(Transactional.class) != null) {
                annotated.add(m);
            }
        }
        annotated.sort((a, b) -> a.getName().compareTo(b.getName()));
        for (int i = 0; i < annotated.size(); i++) {
            Method m = annotated.get(i);
            TransactionAttribute attr = parser.parseTransactionAnnotation(m);
            RuleBasedTransactionAttribute rule = (RuleBasedTransactionAttribute) attr;
            if (i > 0) {
                o.append(",\n");
            }
            o.append("    {\"method\": ").append(q(m.getName()));
            o.append(", \"propagation\": ").append(rule.getPropagationBehavior());
            o.append(", \"text\": ").append(q(rule.toString()));
            o.append(", \"rollback\": {");
            for (int t = 0; t < thrown.length; t++) {
                if (t > 0) {
                    o.append(", ");
                }
                o.append(q(thrown[t].getClass().getName())).append(": ").append(rule.rollbackOn(thrown[t]));
            }
            o.append("}}");
        }
        o.append("\n  ]");
    }

    static void pages(StringBuilder o) {
        o.append("  \"pages\": [\n");
        Sort byId = Sort.by("id");
        Sort byNameDesc = Sort.by(Sort.Direction.DESC, "name");
        recordPage(o, 0, 20, byId, List.of("a"), 0, true);
        recordPage(o, 0, 20, byId, List.of("a"), 1, false);
        recordPage(o, 0, 20, byId, List.of(), 20, false);
        recordPage(o, 0, 20, byId, List.of(), 21, false);
        recordPage(o, 1, 20, byId, List.of("a", "b"), 41, false);
        recordPage(o, 2, 5, byNameDesc, List.of(), 0, false);
        recordPage(o, 0, 1, byId, List.of("only"), 2, false);
        o.append("\n  ]");
        o.append(",\n  \"pageRejected\": [\n");
        reject(o, -1, 20, true);
        reject(o, 0, 0, false);
        reject(o, 0, -1, false);
        o.append("\n  ]");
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
        o.append(", \"ascending\": ").append(order.isAscending());
        o.append(", \"direction\": ").append(q(order.getDirection().name()));
        o.append(", \"offset\": ").append(req.getOffset());
        o.append(", \"pageSize\": ").append(req.getPageSize());
        o.append(", \"pageNumber\": ").append(req.getPageNumber());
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

    static void jackson(StringBuilder o) throws Exception {
        JsonMapper mapper = JsonMapper.builder().build();
        String json = mapper.writeValueAsString(new VetLike());
        o.append("  \"jackson\": {\"modules\": [");
        int n = 0;
        for (Object module : mapper.registeredModules()) {
            if (n++ > 0) {
                o.append(", ");
            }
            o.append(q(module.getClass().getName()));
        }
        o.append("], \"json\": ").append(q(json)).append("}");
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
            o.append("  \"redirect\": {\"contextPath\": ").append(q(contextPath));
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
