// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package example;

import io.opentelemetry.sdk.common.CompletableResultCode;
import io.opentelemetry.sdk.trace.data.SpanData;
import io.opentelemetry.sdk.trace.export.SpanExporter;
import java.io.*;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.server.ResponseStatusException;

/**
 * The JVM side of the server-span oracle (rt/telemetry). It runs the
 * public OpenTelemetry Spring Boot starter in a Spring Boot servlet
 * application, sends each raw request in the directory given as the first
 * argument (one file per request, sorted by name, "\n" read as CRLF) to
 * itself, and prints the spans the starter exported, one per line:
 * "REQ name status" and "SPAN json". The remaining arguments are Spring
 * properties.
 */
@SpringBootApplication
public class Witness {
    @Bean io.opentelemetry.sdk.autoconfigure.spi.AutoConfigurationCustomizerProvider recorder() {
    SpanExporter exporter = new SpanExporter() {
      public CompletableResultCode export(Collection<SpanData> batch) {
        for (SpanData s : batch) print(s);
        return CompletableResultCode.ofSuccess();
      }
      public CompletableResultCode flush() { return CompletableResultCode.ofSuccess(); }
      public CompletableResultCode shutdown() { return CompletableResultCode.ofSuccess(); }
    };
    return c -> c.addTracerProviderCustomizer((b, cfg) -> b.addSpanProcessor(io.opentelemetry.sdk.trace.export.SimpleSpanProcessor.create(exporter)));
  }

  /** Filters at the two orders the oracle checks the starter's filter against. */
  @Bean org.springframework.boot.web.servlet.FilterRegistrationBean<jakarta.servlet.Filter> early() {
    var bean = new org.springframework.boot.web.servlet.FilterRegistrationBean<jakarta.servlet.Filter>((req, res, chain) -> {
      if (((jakarta.servlet.http.HttpServletRequest) req).getRequestURI().equals("/early")) {
        ((jakarta.servlet.http.HttpServletResponse) res).setStatus(418);
        return;
      }
      chain.doFilter(req, res);
    });
    bean.setOrder(org.springframework.core.Ordered.HIGHEST_PRECEDENCE);
    return bean;
  }

  @Bean org.springframework.boot.web.servlet.FilterRegistrationBean<jakarta.servlet.Filter> guard() {
    var bean = new org.springframework.boot.web.servlet.FilterRegistrationBean<jakarta.servlet.Filter>((req, res, chain) -> {
      if (((jakarta.servlet.http.HttpServletRequest) req).getRequestURI().equals("/guarded")) {
        ((jakarta.servlet.http.HttpServletResponse) res).setStatus(401);
        return;
      }
      chain.doFilter(req, res);
    });
    bean.setOrder(-100);
    return bean;
  }

  /** The application's routes; rt/telemetry's replay registers the same ones. */
  @RestController public static class Api {
    @GetMapping("/hello") public String hello() { return "hello"; }
    @GetMapping("/items/{id}") public String item(@PathVariable("id") String id) { return id; }
    @GetMapping("/search") public String search(@RequestParam("q") String q) { return q; }
    @GetMapping("/boom") public String boom() { throw new IllegalStateException("boom"); }
    @GetMapping("/teapot") public String teapot() { throw new ResponseStatusException(org.springframework.http.HttpStatus.I_AM_A_TEAPOT, "no"); }
    @GetMapping("/unavailable") public ResponseEntity<String> unavailable() { return ResponseEntity.status(503).body("down"); }
    @RequestMapping("/any") public String any() { return "any"; }
    @PostMapping("/echo") public String echo(@RequestBody String body) { return body; }
  }

  static String q(String s) {
    StringBuilder b = new StringBuilder("\"");
    for (char c : s.toCharArray()) {
      if (c == '"' || c == '\\') b.append('\\').append(c);
      else if (c < 0x20) b.append(String.format("\\u%04x", (int) c));
      else b.append(c);
    }
    return b.append('"').toString();
  }

  static String attrs(io.opentelemetry.api.common.Attributes a) {
    TreeMap<String, String> m = new TreeMap<>();
    a.forEach((k, v) -> m.put(k.getKey(), k.getType() + ":" + v));
    StringBuilder b = new StringBuilder("{");
    for (var e : m.entrySet()) { if (b.length() > 1) b.append(','); b.append(q(e.getKey())).append(':').append(q(e.getValue())); }
    return b.append('}').toString();
  }

  public static void main(String[] args) throws Exception {
    List<String> boot = new ArrayList<>(List.of("--server.port=0", "--server.address=127.0.0.1",
        "--otel.metrics.exporter=none", "--otel.logs.exporter=none",
        "--spring.application.name=oracle-service"));
    boot.addAll(Arrays.asList(args).subList(1, args.length));
    var ctx = SpringApplication.run(Witness.class, boot.toArray(new String[0]));
    int port = Integer.parseInt(ctx.getEnvironment().getProperty("local.server.port"));
    List<Path> requests;
    try (var s = Files.list(Path.of(args[0]))) { requests = s.sorted().toList(); }
    for (Path file : requests) {
      String raw = Files.readString(file, StandardCharsets.ISO_8859_1).replace("\n", "\r\n");
      try (Socket socket = new Socket("127.0.0.1", port)) {
        socket.setSoTimeout(10000);
        socket.getOutputStream().write(raw.getBytes(StandardCharsets.ISO_8859_1));
        socket.getOutputStream().flush();
        var in = new BufferedReader(new InputStreamReader(socket.getInputStream(), StandardCharsets.ISO_8859_1));
        String status = in.readLine();
        while (in.readLine() != null) { }
        Thread.sleep(60);
        System.out.println("REQ " + file.getFileName() + " " + status);
      }
    }
    ctx.close();
  }

  static String traceState(SpanData s) {
    StringBuilder b = new StringBuilder();
    s.getSpanContext().getTraceState().forEach((k, v) -> { if (b.length() > 0) b.append(','); b.append(k).append('=').append(v); });
    return b.toString();
  }

  static synchronized void print(SpanData s) {
    StringBuilder b = new StringBuilder("SPAN {");
    b.append("\"name\":").append(q(s.getName())).append(",\"kind\":").append(q(s.getKind().toString()));
    b.append(",\"trace\":").append(q(s.getTraceId())).append(",\"parent\":").append(q(s.getParentSpanId()));
    b.append(",\"parentRemote\":").append(s.getParentSpanContext().isRemote());
    b.append(",\"sampled\":").append(s.getSpanContext().isSampled());
    b.append(",\"tracestate\":").append(q(traceState(s)));
    b.append(",\"status\":").append(q(s.getStatus().getStatusCode().toString())).append(",\"statusDescription\":").append(q(s.getStatus().getDescription()));
    b.append(",\"attributes\":").append(attrs(s.getAttributes()));
    b.append(",\"resource\":").append(attrs(s.getResource().getAttributes()));
    b.append(",\"scope\":").append(q(s.getInstrumentationScopeInfo().getName())).append(",\"scopeVersion\":").append(q(String.valueOf(s.getInstrumentationScopeInfo().getVersion())));
    b.append(",\"duration\":").append(s.getEndEpochNanos() - s.getStartEpochNanos());
    b.append(",\"events\":[");
    boolean first = true;
    for (var e : s.getEvents()) { if (!first) b.append(','); first = false; b.append("{\"name\":").append(q(e.getName())).append(",\"attributes\":").append(attrs(e.getAttributes())).append('}'); }
    b.append("]}");
    System.out.println(b);
    System.out.flush();
  }
}
