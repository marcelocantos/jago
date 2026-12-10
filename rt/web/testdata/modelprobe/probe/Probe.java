// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package probe;

import jakarta.servlet.http.HttpServletRequest;
import java.net.URI;
import java.util.List;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.HttpStatusCode;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.BindingResult;
import org.springframework.validation.FieldError;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.servlet.support.ServletUriComponentsBuilder;
import org.springframework.web.util.UriComponents;
import org.springframework.web.util.UriComponentsBuilder;

/**
 * Uses every member packs/models/spring-web.yaml and validation.yaml give
 * a Go template: TestModelProbe translates this class and builds the
 * result, so a template that does not compile against rt/web fails there.
 * The HttpStatus constants are in Statuses.java, which the test writes.
 */
public class Probe {
    static String status(HttpStatusCode code, HttpStatus status) {
        StringBuilder sb = new StringBuilder();
        sb.append(code.value()).append(code.is1xxInformational()).append(code.is2xxSuccessful())
                .append(code.is3xxRedirection()).append(code.is4xxClientError()).append(code.is5xxServerError())
                .append(code.isError()).append(HttpStatusCode.valueOf(299).value());
        sb.append(status.value()).append(status.getReasonPhrase()).append(status.name()).append(status.toString())
                .append(HttpStatus.valueOf(404).value());
        return sb.toString();
    }

    static HttpHeaders headers(URI uri) {
        HttpHeaders h = new HttpHeaders();
        h.add("X-A", "1");
        h.set("X-B", "2");
        h.setLocation(uri);
        String first = h.getFirst("X-A");
        h.set("X-C", first);
        return h;
    }

    static List<ResponseEntity<?>> entities(Object body, HttpHeaders headers, HttpStatusCode status, URI uri) {
        ResponseEntity<Object> a = new ResponseEntity<>(status);
        ResponseEntity<Object> b = new ResponseEntity<>(body, status);
        ResponseEntity<Object> c = new ResponseEntity<>(headers, status);
        ResponseEntity<Object> d = new ResponseEntity<>(body, headers, status);
        ResponseEntity<Object> e = ResponseEntity.status(status).body(body);
        ResponseEntity<Object> f = ResponseEntity.status(207).header("X-A", "1", "2").location(uri).eTag("v1").build();
        ResponseEntity<Object> g = ResponseEntity.ok().body(body);
        ResponseEntity<Object> h = ResponseEntity.ok(body);
        ResponseEntity<Object> i = ResponseEntity.created(uri).build();
        ResponseEntity<Object> j = ResponseEntity.accepted().build();
        ResponseEntity<?> k = ResponseEntity.noContent().header("X-B", "3").location(uri).eTag("v2").build();
        ResponseEntity<Object> l = ResponseEntity.badRequest().build();
        ResponseEntity<?> m = ResponseEntity.notFound().build();
        ResponseEntity<Object> n = ResponseEntity.unprocessableEntity().build();
        ResponseEntity<Object> o = ResponseEntity.internalServerError().build();
        HttpStatusCode got = a.getStatusCode();
        Object gotBody = b.getBody();
        HttpHeaders gotHeaders = d.getHeaders();
        return List.of(a, b, c, d, e, f, g, h, i, j, k, l, m, n, o, new ResponseEntity<>(gotBody, gotHeaders, got));
    }

    static ProblemDetail problem(HttpStatusCode status, URI uri) {
        ProblemDetail p = ProblemDetail.forStatus(status);
        ProblemDetail q = ProblemDetail.forStatus(409);
        ProblemDetail r = ProblemDetail.forStatusAndDetail(status, "detail");
        p.setType(uri);
        p.setTitle(q.getTitle());
        p.setDetail(r.getDetail());
        p.setStatus(q.getStatus());
        p.setInstance(uri);
        p.setProperty("key", "value");
        return p;
    }

    static String location(String collection, Integer id) {
        ServletUriComponentsBuilder s = ServletUriComponentsBuilder.fromCurrentContextPath();
        s.replacePath("/api");
        UriComponents built = s.build();
        UriComponents expanded = ServletUriComponentsBuilder.fromCurrentRequestUri().buildAndExpand(collection, id);
        UriComponentsBuilder b = ServletUriComponentsBuilder.fromCurrentContextPath().path("/api/{collection}/{id}");
        b.path("/more").replacePath("/api/{collection}/{id}");
        UriComponents u = b.buildAndExpand(collection, id);
        UriComponents v = b.build();
        URI uri = u.toUri();
        return u.getPath() + v.toUriString() + uri + built.getPath() + expanded.getPath();
    }

    static String errors(MethodArgumentNotValidException e) {
        BindingResult result = e.getBindingResult();
        StringBuilder sb = new StringBuilder();
        if (result.hasErrors()) {
            sb.append(result.getErrorCount()).append(result.getObjectName());
            for (FieldError fe : result.getFieldErrors()) {
                sb.append(fe.getField()).append(fe.getRejectedValue()).append(fe.getDefaultMessage())
                        .append(fe.getObjectName()).append(fe.getCode());
            }
        }
        return sb.toString();
    }

    static String request(HttpServletRequest request) {
        StringBuffer url = request.getRequestURL();
        return request.getMethod() + request.getRequestURI() + url + request.getContextPath() + request.getServletPath()
                + request.getQueryString() + request.getHeader("Accept") + request.getParameter("q") + request.getScheme()
                + request.getServerName() + request.getServerPort() + request.getRemoteAddr();
    }
}
