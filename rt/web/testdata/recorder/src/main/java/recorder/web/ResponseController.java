// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import java.math.BigDecimal;
import java.net.URI;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.TimeUnit;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.util.UriComponentsBuilder;

/** Return values, ResponseEntity, status and content negotiation. */
@RestController
@RequestMapping("/resp")
public class ResponseController {
    static Person sample() {
        Person p = new Person();
        p.setId(7L);
        p.setName("Ada");
        p.setAge(36);
        p.setActive(true);
        p.setBalance(new BigDecimal("12.50"));
        p.setBorn(LocalDate.of(1815, 12, 10));
        p.setFavourite(Color.GREEN);
        p.setAddress(new Address("1 Main St", "London", "N1"));
        p.setTags(new ArrayList<>(Arrays.asList("a", "b")));
        return p;
    }

    @GetMapping("/string")
    public String string() { return "hello"; }

    @GetMapping("/string-unicode")
    public String stringUnicode() { return "héllo 世界 😀"; }

    @GetMapping("/string-null")
    public String stringNull() { return null; }

    @GetMapping("/string-empty")
    public String stringEmpty() { return ""; }

    @GetMapping("/void")
    public void voidReturn() { }

    @DeleteMapping("/void-status")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void voidStatus() { }

    @PostMapping("/created")
    @ResponseStatus(HttpStatus.CREATED)
    public Person created(@RequestBody Person p) {
        p.setId(100L);
        return p;
    }

    @GetMapping("/status-reason")
    @ResponseStatus(code = HttpStatus.I_AM_A_TEAPOT, reason = "short and stout")
    public String statusReason() { return "ignored"; }

    @GetMapping("/status-accepted")
    @ResponseStatus(HttpStatus.ACCEPTED)
    public Map<String, Object> statusAccepted() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("queued", true);
        return m;
    }

    @GetMapping("/person")
    public Person person() { return sample(); }

    @GetMapping("/person-null")
    public Person personNull() { return null; }

    @GetMapping("/list")
    public List<Person> list() { return Arrays.asList(sample(), new Person()); }

    @GetMapping("/list-empty")
    public List<Person> listEmpty() { return new ArrayList<>(); }

    @GetMapping("/map")
    public Map<String, Object> map() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("s", "text");
        m.put("i", 1);
        m.put("l", 5000000000L);
        m.put("d", 1.5);
        m.put("b", false);
        m.put("n", null);
        m.put("dec", new BigDecimal("1.10"));
        m.put("list", Arrays.asList(1, "two", null));
        m.put("nested", new LinkedHashMap<>(Map.of("k", "v")));
        m.put("person", sample());
        m.put("color", Color.BLUE);
        return m;
    }

    @GetMapping("/int")
    public int intValue() { return 42; }

    @GetMapping("/integer-null")
    public Integer integerNull() { return null; }

    @GetMapping("/bool")
    public boolean bool() { return true; }

    @GetMapping("/double")
    public double doubleValue() { return 0.1; }

    @GetMapping("/decimal")
    public BigDecimal decimal() { return new BigDecimal("1E+3"); }

    @GetMapping("/enum")
    public Color enumValue() { return Color.RED; }

    @GetMapping("/optional-empty")
    public Optional<Person> optionalEmpty() { return Optional.empty(); }

    @GetMapping("/optional-present")
    public Optional<Person> optionalPresent() { return Optional.of(sample()); }

    @GetMapping("/bytes")
    public byte[] bytes() { return new byte[] {0, 1, 2, (byte) 0xff, 'A'}; }

    @GetMapping(value = "/produces-text", produces = MediaType.TEXT_PLAIN_VALUE)
    public String producesText() { return "plain"; }

    @GetMapping(value = "/produces-json-string", produces = MediaType.APPLICATION_JSON_VALUE)
    public String producesJsonString() { return "{\"raw\":true}"; }

    @GetMapping(value = "/produces-charset", produces = "text/plain;charset=ISO-8859-1")
    public String producesCharset() { return "café"; }

    @GetMapping(value = "/produces-two", produces = {"application/json", "application/vnd.acme+json"})
    public Person producesTwo() { return sample(); }

    // ---- ResponseEntity
    @GetMapping("/entity/ok")
    public ResponseEntity<Person> entityOk() { return ResponseEntity.ok(sample()); }

    @PostMapping("/entity/created")
    public ResponseEntity<Person> entityCreated(@RequestBody Person p) {
        p.setId(8L);
        return ResponseEntity.created(URI.create("/resp/person/8")).body(p);
    }

    @PostMapping("/entity/created-builder")
    public ResponseEntity<Void> entityCreatedBuilder(UriComponentsBuilder b) {
        URI location = b.path("/resp/person/{id}").buildAndExpand(9).toUri();
        return ResponseEntity.created(location).build();
    }

    @GetMapping("/entity/no-content")
    public ResponseEntity<Void> entityNoContent() { return ResponseEntity.noContent().build(); }

    @GetMapping("/entity/not-found")
    public ResponseEntity<Person> entityNotFound() { return ResponseEntity.notFound().build(); }

    @GetMapping("/entity/status")
    public ResponseEntity<Map<String, Object>> entityStatus(@RequestParam int code) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("code", code);
        return ResponseEntity.status(code).body(m);
    }

    @GetMapping("/entity/status-empty")
    public ResponseEntity<Void> entityStatusEmpty(@RequestParam int code) { return ResponseEntity.status(code).build(); }

    @GetMapping("/entity/headers")
    public ResponseEntity<Person> entityHeaders() {
        return ResponseEntity.ok()
                .header("X-Custom", "one", "two")
                .header("X-Other", "z")
                .cacheControl(CacheControl.maxAge(60, TimeUnit.SECONDS).cachePublic())
                .eTag("abc")
                .body(sample());
    }

    @GetMapping("/entity/no-cache")
    public ResponseEntity<String> entityNoCache() {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body("fresh");
    }

    @GetMapping("/entity/content-type")
    public ResponseEntity<String> entityContentType() {
        return ResponseEntity.ok().contentType(MediaType.TEXT_HTML).body("<p>hi</p>");
    }

    @GetMapping("/entity/string")
    public ResponseEntity<String> entityString() { return ResponseEntity.ok("text body"); }

    @GetMapping("/entity/bad-request")
    public ResponseEntity<String> entityBadRequest() { return ResponseEntity.badRequest().body("bad"); }

    @GetMapping("/entity/accepted")
    public ResponseEntity<Void> entityAccepted() { return ResponseEntity.accepted().build(); }

    @GetMapping("/entity/of-empty")
    public ResponseEntity<Person> entityOfEmpty() { return ResponseEntity.of(Optional.empty()); }

    @GetMapping("/entity/of-present")
    public ResponseEntity<Person> entityOfPresent() { return ResponseEntity.of(Optional.of(sample())); }

    @GetMapping("/entity/constructor")
    public ResponseEntity<Person> entityConstructor() { return new ResponseEntity<>(sample(), HttpStatus.PARTIAL_CONTENT); }

    @GetMapping("/entity/constructor-headers")
    public ResponseEntity<String> entityConstructorHeaders() {
        HttpHeaders h = new HttpHeaders();
        h.add("X-Made", "by-constructor");
        h.setLocation(URI.create("https://example.com/next"));
        return new ResponseEntity<>("moved", h, HttpStatus.FOUND);
    }

    @GetMapping("/entity/null")
    public ResponseEntity<Person> entityNull() { return null; }

    @GetMapping("/entity/wildcard")
    public ResponseEntity<?> entityWildcard(@RequestParam(defaultValue = "false") boolean fail) {
        if (fail) {
            Map<String, Object> m = new LinkedHashMap<>();
            m.put("error", "failed");
            return ResponseEntity.status(HttpStatus.UNPROCESSABLE_ENTITY).body(m);
        }
        return ResponseEntity.ok(sample());
    }

    @GetMapping("/entity/unknown-status")
    public ResponseEntity<String> entityUnknownStatus() { return ResponseEntity.status(299).body("odd"); }
}
