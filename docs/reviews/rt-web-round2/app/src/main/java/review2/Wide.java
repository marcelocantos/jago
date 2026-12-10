package review2;

import java.net.URI;

import com.fasterxml.jackson.annotation.JsonFormat;
import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;

import jakarta.servlet.http.HttpServletRequest;

import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.support.ServletUriComponentsBuilder;

// Wide touches modelled Spring MVC and HTTP members so a translation
// of this class is a sample of the model, and the endpoints below are
// the ones compared with a live Boot process. The status array is the
// constants that exist on both Boot 3.5 (Spring 6) and Boot 4.0 (Spring 7).
@RestController
@RequestMapping("/r2/wide")
public class Wide {
    public static class Note {
        @JsonProperty("nm")
        @JsonInclude(JsonInclude.Include.NON_NULL)
        public String name;

        @JsonFormat(shape = JsonFormat.Shape.STRING)
        public int code;
    }

    private static final HttpStatus[] CENSUS = {
        HttpStatus.CONTINUE, HttpStatus.SWITCHING_PROTOCOLS, HttpStatus.PROCESSING, HttpStatus.EARLY_HINTS,
        HttpStatus.OK, HttpStatus.CREATED, HttpStatus.ACCEPTED, HttpStatus.NON_AUTHORITATIVE_INFORMATION,
        HttpStatus.NO_CONTENT, HttpStatus.RESET_CONTENT, HttpStatus.PARTIAL_CONTENT, HttpStatus.MULTI_STATUS,
        HttpStatus.ALREADY_REPORTED, HttpStatus.IM_USED,
        HttpStatus.MULTIPLE_CHOICES, HttpStatus.MOVED_PERMANENTLY, HttpStatus.FOUND, HttpStatus.SEE_OTHER,
        HttpStatus.NOT_MODIFIED, HttpStatus.TEMPORARY_REDIRECT, HttpStatus.PERMANENT_REDIRECT,
        HttpStatus.BAD_REQUEST, HttpStatus.UNAUTHORIZED, HttpStatus.PAYMENT_REQUIRED, HttpStatus.FORBIDDEN,
        HttpStatus.NOT_FOUND, HttpStatus.METHOD_NOT_ALLOWED, HttpStatus.NOT_ACCEPTABLE,
        HttpStatus.PROXY_AUTHENTICATION_REQUIRED, HttpStatus.REQUEST_TIMEOUT, HttpStatus.CONFLICT, HttpStatus.GONE,
        HttpStatus.LENGTH_REQUIRED, HttpStatus.PRECONDITION_FAILED, HttpStatus.PAYLOAD_TOO_LARGE,
        HttpStatus.URI_TOO_LONG, HttpStatus.UNSUPPORTED_MEDIA_TYPE, HttpStatus.REQUESTED_RANGE_NOT_SATISFIABLE,
        HttpStatus.EXPECTATION_FAILED, HttpStatus.I_AM_A_TEAPOT,
        HttpStatus.LOCKED, HttpStatus.FAILED_DEPENDENCY, HttpStatus.TOO_EARLY, HttpStatus.UPGRADE_REQUIRED,
        HttpStatus.PRECONDITION_REQUIRED, HttpStatus.TOO_MANY_REQUESTS, HttpStatus.REQUEST_HEADER_FIELDS_TOO_LARGE,
        HttpStatus.UNAVAILABLE_FOR_LEGAL_REASONS,
        HttpStatus.INTERNAL_SERVER_ERROR, HttpStatus.NOT_IMPLEMENTED, HttpStatus.BAD_GATEWAY,
        HttpStatus.SERVICE_UNAVAILABLE, HttpStatus.GATEWAY_TIMEOUT, HttpStatus.HTTP_VERSION_NOT_SUPPORTED,
        HttpStatus.VARIANT_ALSO_NEGOTIATES, HttpStatus.INSUFFICIENT_STORAGE, HttpStatus.LOOP_DETECTED,
        HttpStatus.NOT_EXTENDED, HttpStatus.NETWORK_AUTHENTICATION_REQUIRED
    };

    @GetMapping("/census")
    public String census() {
        int n = 0;
        for (HttpStatus s : CENSUS) {
            n += s.value() % 2;
            if (s.isError()) {
                n += 1;
            }
            if (s.is2xxSuccessful()) {
                n += 2;
            }
            if (s.is4xxClientError()) {
                n += 4;
            }
            if (s.is5xxServerError()) {
                n += 8;
            }
            if (s.is1xxInformational()) {
                n += 16;
            }
            if (s.is3xxRedirection()) {
                n += 32;
            }
        }
        return Integer.toString(CENSUS.length) + ":" + n;
    }

    @GetMapping("/reason")
    public String reason() {
        return HttpStatus.NOT_FOUND.getReasonPhrase();
    }

    @GetMapping("/name")
    public String name() {
        return HttpStatus.I_AM_A_TEAPOT.name();
    }

    @GetMapping("/valueof")
    public String valueOf() {
        return HttpStatus.valueOf(418).toString();
    }

    @GetMapping("/ok")
    public ResponseEntity<String> ok() {
        return ResponseEntity.ok("ok");
    }

    @GetMapping("/created")
    public ResponseEntity<String> created() {
        return ResponseEntity.created(URI.create("https://example.test/a")).body("c");
    }

    @GetMapping("/nocontent")
    public ResponseEntity<Void> noContent() {
        return ResponseEntity.noContent().build();
    }

    @GetMapping("/bad")
    public ResponseEntity<String> bad() {
        return ResponseEntity.badRequest().body("bad");
    }

    @GetMapping("/missing")
    public ResponseEntity<Void> missing() {
        return ResponseEntity.notFound().build();
    }

    @GetMapping("/accepted")
    public ResponseEntity<String> accepted() {
        return ResponseEntity.status(HttpStatus.ACCEPTED).body("a");
    }

    @GetMapping("/unprocessable")
    public ResponseEntity<String> unprocessable() {
        return ResponseEntity.unprocessableEntity().body("u");
    }

    @GetMapping("/ctor")
    public ResponseEntity<String> ctor() {
        HttpHeaders headers = new HttpHeaders();
        headers.add("X-Wide", "one");
        headers.set("X-Wide", "two");
        ResponseEntity<String> entity = new ResponseEntity<>("z", headers, HttpStatus.CREATED);
        return entity;
    }

    @GetMapping("/problem")
    public ProblemDetail problem() {
        ProblemDetail detail = ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, "nope");
        detail.setTitle("bad");
        detail.setStatus(400);
        return detail;
    }

    @GetMapping("/headers")
    public String headers() {
        HttpHeaders headers = new HttpHeaders();
        headers.add("X-Wide", "a");
        headers.add("X-Wide", "b");
        headers.setLocation(URI.create("https://example.test/h"));
        return headers.getFirst("X-Wide") + "|" + headers.getFirst("Location");
    }

    @GetMapping("/uri")
    public String uri() {
        return ServletUriComponentsBuilder.fromCurrentRequestUri().path("/more").build().toUriString();
    }

    @GetMapping("/req")
    public String req(HttpServletRequest request, @RequestParam(name = "q", required = false) String q,
            @RequestHeader(name = "X-In", required = false) String xin) {
        return request.getMethod() + "|" + request.getRequestURI() + "|" + request.getQueryString() + "|"
                + request.getHeader("X-In") + "|" + request.getParameter("q") + "|" + request.getScheme() + "|"
                + request.getServerName() + "|" + request.getServerPort() + "|" + request.getRemoteAddr() + "|"
                + request.getContextPath() + "|" + request.getServletPath() + "|" + q + "|" + xin;
    }

    @GetMapping("/cycle")
    public JsonBeans.Node cycle() {
        JsonBeans.Node n = new JsonBeans.Node();
        n.name = "n";
        n.self = n;
        return n;
    }

    @GetMapping("/note")
    public Note note() {
        Note note = new Note();
        note.name = "n";
        note.code = 7;
        return note;
    }
}
