// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rec;

import tools.jackson.databind.JavaType;
import tools.jackson.databind.ObjectMapper;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpInputMessage;
import org.springframework.http.HttpOutputMessage;
import org.springframework.http.MediaType;
import org.springframework.http.converter.json.JacksonJsonHttpMessageConverter;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Recording endpoints, not application behaviour. They expose what the
 * application's own Jackson converter does with a given type and text,
 * so the driver can record it without going through a controller.
 */
@RestController
@RequestMapping("/__rec")
public class RecController {
    /** Writes the recording envelopes; the application's mapper is the thing under observation. */
    private static final ObjectMapper PLAIN = new ObjectMapper();

    private final ObjectMapper mapper;
    private final JacksonJsonHttpMessageConverter converter;

    private final jakarta.validation.Validator validator;
    private final org.springframework.context.ApplicationContext context;
    private final org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping handlerMapping;

    public RecController(ObjectMapper mapper,
            org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerAdapter adapter,
            jakarta.validation.Validator validator, org.springframework.context.ApplicationContext context,
            @org.springframework.beans.factory.annotation.Qualifier("requestMappingHandlerMapping")
            org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping handlerMapping) {
        this.mapper = mapper;
        // Boot 4 does not publish the converter as a bean: take the one Spring MVC uses.
        JacksonJsonHttpMessageConverter found = null;
        for (org.springframework.http.converter.HttpMessageConverter<?> c : adapter.getMessageConverters()) {
            if (c instanceof JacksonJsonHttpMessageConverter j) {
                found = j;
                break;
            }
        }
        if (found == null) {
            throw new IllegalStateException("Spring MVC has no JacksonJsonHttpMessageConverter");
        }
        this.converter = found;
        this.validator = validator;
        this.context = context;
        this.handlerMapping = handlerMapping;
    }

    /** Versions and the JVM defaults the recording depends on. */
    @org.springframework.web.bind.annotation.GetMapping(value = "/info", produces = "application/json")
    public String info() throws Exception {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("boot", org.springframework.boot.SpringBootVersion.getVersion());
        m.put("spring", org.springframework.core.SpringVersion.getVersion());
        m.put("jackson", tools.jackson.databind.cfg.PackageVersion.VERSION.toString());
        m.put("validator", org.hibernate.validator.HibernateValidator.class.getPackage().getImplementationVersion());
        m.put("java", System.getProperty("java.version"));
        m.put("timezone", java.util.TimeZone.getDefault().getID());
        m.put("locale", java.util.Locale.getDefault().toString());
        m.put("profiles", String.join(",", context.getEnvironment().getActiveProfiles()));
        return PLAIN.writeValueAsString(m);
    }

    /** The witness's validation half for the given class names. */
    @PostMapping(value = "/validation/describe", produces = "application/json")
    public String validation(@RequestBody String body) throws Exception {
        List<String> types = PLAIN.readValue(body, PLAIN.getTypeFactory().constructCollectionType(List.class, String.class));
        return PLAIN.writerWithDefaultPrettyPrinter().writeValueAsString(Witness.validation(validator, types));
    }

    /** The witness's Spring MVC half. */
    @org.springframework.web.bind.annotation.GetMapping(value = "/mvc/describe", produces = "application/json")
    public String mvc() throws Exception {
        return PLAIN.writerWithDefaultPrettyPrinter().writeValueAsString(Witness.mvc(context, handlerMapping, validator));
    }

    public static class RoundTrip {
        public String type;
        /** The input bytes, base64: inputs include invalid UTF-8. */
        public String jsonBase64;
    }

    /** Reads json as type through Spring's converter, then writes the value back through it. */
    @PostMapping(value = "/json/roundtrip", produces = "application/json")
    public String roundTrip(@RequestBody String body) throws Exception {
        return PLAIN.writeValueAsString(roundTrip(PLAIN.readValue(body, RoundTrip.class)));
    }

    private Map<String, Object> roundTrip(RoundTrip in) {
        Map<String, Object> out = new LinkedHashMap<>();
        JavaType type = Describe.rootType(mapper, in.type);
        org.springframework.core.ResolvableType resolvable = org.springframework.core.ResolvableType.forType(Describe.reflect(type));
        Object value;
        try {
            byte[] bytes = java.util.Base64.getDecoder().decode(in.jsonBase64);
            value = converter.read(resolvable, new HttpInputMessage() {
                @Override
                public InputStream getBody() { return new ByteArrayInputStream(bytes); }

                @Override
                public HttpHeaders getHeaders() {
                    HttpHeaders h = new HttpHeaders();
                    h.setContentType(MediaType.APPLICATION_JSON);
                    return h;
                }
            }, null);
        } catch (Exception e) {
            out.put("read", failure(e));
            return out;
        }
        Map<String, Object> ok = new LinkedHashMap<>();
        ok.put("ok", true);
        out.put("read", ok);
        try {
            ByteArrayOutputStream buf = new ByteArrayOutputStream();
            HttpHeaders headers = new HttpHeaders();
            converter.write(value, resolvable, MediaType.APPLICATION_JSON, new HttpOutputMessage() {
                @Override
                public OutputStream getBody() { return buf; }

                @Override
                public HttpHeaders getHeaders() { return headers; }
            }, null);
            Map<String, Object> w = new LinkedHashMap<>();
            w.put("ok", true);
            w.put("text", buf.toString(StandardCharsets.UTF_8));
            out.put("write", w);
        } catch (Exception e) {
            out.put("write", failure(e));
        }
        return out;
    }

    public static class WriteGraph {
        public String graph;
    }

    /** Writes a named object graph (one that cannot come from JSON) through Spring's converter. */
    @PostMapping(value = "/json/write", produces = "application/json")
    public String writeGraph(@RequestBody String body) throws Exception {
        WriteGraph in = PLAIN.readValue(body, WriteGraph.class);
        Map<String, Object> out = new LinkedHashMap<>();
        Object value = Graphs.build(in.graph);
        java.lang.reflect.Type type = Graphs.type(in.graph);
        try {
            ByteArrayOutputStream buf = new ByteArrayOutputStream();
            HttpHeaders headers = new HttpHeaders();
            converter.write(value, org.springframework.core.ResolvableType.forType(type), MediaType.APPLICATION_JSON, new HttpOutputMessage() {
                @Override
                public OutputStream getBody() { return buf; }

                @Override
                public HttpHeaders getHeaders() { return headers; }
            }, null);
            Map<String, Object> w = new LinkedHashMap<>();
            w.put("ok", true);
            w.put("text", buf.toString(StandardCharsets.UTF_8));
            out.put("write", w);
        } catch (Exception e) {
            out.put("write", failure(e));
        }
        return PLAIN.writeValueAsString(out);
    }

    private static Map<String, Object> failure(Exception e) {
        Map<String, Object> f = new LinkedHashMap<>();
        f.put("ok", false);
        f.put("exception", e.getClass().getName());
        f.put("message", e.getMessage());
        Throwable root = e;
        while (root.getCause() != null && root.getCause() != root) {
            root = root.getCause();
        }
        Throwable cause = e.getCause();
        f.put("cause", cause == null ? null : cause.getClass().getName());
        f.put("causeMessage", cause == null ? null : cause.getMessage());
        f.put("root", root.getClass().getName());
        f.put("rootMessage", root.getMessage());
        return f;
    }

    /** The witness's JSON half for the given canonical type names. */
    @PostMapping(value = "/json/describe", produces = "application/json")
    public String describe(@RequestBody String body) throws Exception {
        List<String> types = PLAIN.readValue(body, PLAIN.getTypeFactory().constructCollectionType(List.class, String.class));
        return PLAIN.writerWithDefaultPrettyPrinter().writeValueAsString(new Describe(mapper).dump(types));
    }
}
