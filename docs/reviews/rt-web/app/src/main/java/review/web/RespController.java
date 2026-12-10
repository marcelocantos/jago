package review.web;

import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Color;
import review.json.Nums;
import review.json.Ordered;

@RestController
@RequestMapping("/rv/resp")
public class RespController {
    @GetMapping("/string") public String str() { return "hello"; }
    @GetMapping("/string-unicode") public String uni() { return "caf\u00e9 \uD83D\uDE00"; }
    @GetMapping("/string-null") public String strNull() { return null; }
    @GetMapping("/string-empty") public String strEmpty() { return ""; }
    @GetMapping("/void") public void empty() { }

    @ResponseStatus(HttpStatus.NO_CONTENT)
    @GetMapping("/void-204") public void void204() { }

    @ResponseStatus(value = HttpStatus.CREATED, reason = "made")
    @GetMapping("/void-reason") public String voidReason() { return "ignored"; }

    @GetMapping("/int") public int number() { return 7; }
    @GetMapping("/integer-null") public Integer integerNull() { return null; }
    @GetMapping("/bool") public boolean flag() { return true; }
    @GetMapping("/double") public double dbl() { return 0.1; }
    @GetMapping("/enum") public Color color() { return Color.GREEN; }
    @GetMapping("/optional-empty") public Optional<String> none() { return Optional.empty(); }
    @GetMapping("/optional-present") public Optional<String> some() { return Optional.of("x"); }
    @GetMapping("/bytes") public byte[] bytes() { return new byte[] {0, 1, 127, -1, 32}; }
    @GetMapping("/list") public List<String> list() { return List.of("a", "b"); }
    @GetMapping("/list-empty") public List<String> listEmpty() { return List.of(); }
    @GetMapping("/map")
    public Map<String, String> map() {
        Map<String, String> m = new LinkedHashMap<>();
        m.put("b", "2");
        m.put("a", "1");
        return m;
    }

    @GetMapping("/nums")
    public Nums nums() {
        Nums n = new Nums();
        n.setF(0.1f);
        n.setD(-0.0d);
        n.setDec(new java.math.BigDecimal("10.00"));
        n.setBig(new java.math.BigInteger("9223372036854775808"));
        n.setCh('\u0001');
        n.setRaw(new byte[] {0, -1, 32});
        return n;
    }

    @GetMapping("/ordered")
    public Ordered ordered() {
        Ordered o = new Ordered();
        o.getExtra().put("k", "v");
        return o;
    }

    @GetMapping("/problem")
    public ProblemDetail problem() {
        ProblemDetail p = ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, "busy");
        p.setTitle("Conflict");
        p.setType(URI.create("https://example.test/conflict"));
        p.setInstance(URI.create("/rv/resp/problem"));
        p.setProperty("retry", 3);
        return p;
    }

    @GetMapping("/entity/ok")
    public ResponseEntity<String> ok() { return ResponseEntity.ok("yes"); }

    @PostMapping("/entity/created")
    public ResponseEntity<String> created() {
        return ResponseEntity.created(URI.create("http://recorder.test/rv/resp/1"))
                .header("X-Custom", "a", "b")
                .body("made");
    }

    @GetMapping("/entity/nocontent")
    public ResponseEntity<Void> noContent() { return ResponseEntity.noContent().header("X-Empty", "1").build(); }

    @GetMapping("/entity/notfound")
    public ResponseEntity<String> notFound() { return ResponseEntity.status(404).body(null); }

    @GetMapping("/entity/status")
    public ResponseEntity<String> status() {
        return ResponseEntity.status(299).header("X-Odd", "z").body("odd");
    }

    @GetMapping("/entity/auth")
    public ResponseEntity<Void> auth() {
        return ResponseEntity.status(401)
                .header("WWW-Authenticate", "Bearer realm=\"rv\"")
                .header("Cache-Control", "no-store")
                .build();
    }

    @GetMapping("/entity/redirect")
    public ResponseEntity<Void> redirect() {
        return ResponseEntity.status(HttpStatus.FOUND).location(URI.create("/rv/resp/string")).build();
    }

    @GetMapping("/entity/etag")
    public ResponseEntity<String> etag() { return ResponseEntity.ok().eTag("v1").body("body"); }

    @GetMapping("/entity/families")
    public ResponseEntity<String> families() { return ResponseEntity.status(503).body("down"); }

    @GetMapping(value = "/produces-charset", produces = "text/plain;charset=ISO-8859-1")
    public String charset() { return "caf\u00e9"; }
}
