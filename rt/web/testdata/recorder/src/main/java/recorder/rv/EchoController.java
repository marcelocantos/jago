// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.util.Base64;
import java.util.Collections;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * What the container saw of a request, and answers whose framing is the
 * container's: the Java service behind the proxy. The proxy is held to
 * forwarding a request so that what this reports is what it reports for
 * the same bytes sent to it directly.
 */
@RestController
@Profile("echo")
public class EchoController {
    /** The request as Tomcat parsed it: its line, its headers in the order and case received, its body, its trailers. */
    @RequestMapping("/rv/echo/**")
    public String echo(HttpServletRequest request) throws IOException {
        StringBuilder sb = new StringBuilder();
        sb.append("method=").append(request.getMethod()).append('\n');
        sb.append("uri=").append(request.getRequestURI()).append('\n');
        sb.append("query=").append(request.getQueryString()).append('\n');
        sb.append("protocol=").append(request.getProtocol()).append('\n');
        sb.append("content-length=").append(request.getContentLengthLong()).append('\n');
        sb.append("server=").append(request.getServerName()).append(':').append(request.getServerPort()).append('\n');
        for (String name : Collections.list(request.getHeaderNames())) {
            for (String value : Collections.list(request.getHeaders(name))) {
                sb.append("header ").append(name).append(": [").append(value).append("]\n");
            }
        }
        byte[] body = request.getInputStream().readAllBytes();
        sb.append("body=").append(Base64.getEncoder().encodeToString(body)).append('\n');
        if (request.isTrailerFieldsReady()) {
            Map<String, String> trailers = request.getTrailerFields();
            for (Map.Entry<String, String> e : new java.util.TreeMap<>(trailers).entrySet()) {
                sb.append("trailer ").append(e.getKey()).append(": [").append(e.getValue()).append("]\n");
            }
        }
        return sb.toString();
    }

    /** Responses framed by the container: chunked, closed, empty, large, with trailers. */
    @RequestMapping("/rv/echo-resp/{kind}")
    public void respond(@org.springframework.web.bind.annotation.PathVariable String kind, HttpServletResponse response) throws IOException {
        switch (kind) {
            case "chunked":
                response.setContentType("text/plain");
                response.getWriter().write("part one;");
                response.flushBuffer();
                response.getWriter().write("part two");
                break;
            case "close":
                response.setHeader("Connection", "close");
                response.setContentType("text/plain");
                response.getWriter().write("closing");
                break;
            case "204":
                response.setStatus(204);
                break;
            case "304":
                response.setStatus(304);
                response.setHeader("ETag", "\"v1\"");
                break;
            case "big":
                response.setContentType("application/octet-stream");
                byte[] block = new byte[1024];
                java.util.Arrays.fill(block, (byte) 'x');
                for (int i = 0; i < 300; i++) {
                    response.getOutputStream().write(block);
                }
                break;
            case "trailers":
                response.setTrailerFields(() -> Map.of("X-Sum", "9"));
                response.setHeader("Trailer", "X-Sum");
                response.setContentType("text/plain");
                response.getWriter().write("with trailers");
                response.flushBuffer();
                break;
            case "reason":
                response.setStatus(299);
                response.setHeader("X-Custom", "Value  With  Spaces");
                response.addHeader("Set-Cookie", "a=1");
                response.addHeader("Set-Cookie", "b=2");
                response.setContentType("text/plain");
                response.getWriter().write("custom status");
                break;
            default:
                response.sendError(404);
        }
    }
}
