// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import java.time.Instant;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.util.Date;
import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.ErrorResponseException;
import recorder.web.Person;

/**
 * What content type a body is written as, and how Jackson writes a
 * temporal value, recorded for rt/web and rt/json. Each result exists
 * twice: the mapping declares no produces, and it declares JSON.
 * problemnegc is the same application with a YAML converter and JAXB
 * installed (the converters profile's classpath).
 */
@RestController
@Profile({"problemneg", "problemnegc"})
public class ProblemNegController {
    private static Person person() {
        Person p = new Person();
        p.setId(7L);
        p.setName("Ada");
        p.setAge(36);
        return p;
    }

    private static ProblemDetail problem() {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, "version clash");
        pd.setTitle("clash");
        return pd;
    }

    private static ResponseEntity<ProblemDetail> entity() {
        return ResponseEntity.status(HttpStatus.GONE).body(ProblemDetail.forStatus(HttpStatus.GONE));
    }

    @GetMapping("/pn/dto")
    public Person dto() { return person(); }

    @GetMapping(path = "/pn/dto-json", produces = "application/json")
    public Person dtoJson() { return person(); }

    @GetMapping("/pn/problem")
    public ProblemDetail problemReturn() { return problem(); }

    @GetMapping(path = "/pn/problem-json", produces = "application/json")
    public ProblemDetail problemJson() { return problem(); }

    @GetMapping("/pn/entity")
    public ResponseEntity<ProblemDetail> entityReturn() { return entity(); }

    @GetMapping(path = "/pn/entity-json", produces = "application/json")
    public ResponseEntity<ProblemDetail> entityJson() { return entity(); }

    @GetMapping("/pn/ere")
    public String ere() {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.PAYMENT_REQUIRED, "pay first");
        pd.setTitle("Payment needed");
        throw new ErrorResponseException(HttpStatus.PAYMENT_REQUIRED, pd, null);
    }

    @GetMapping(path = "/pn/ere-json", produces = "application/json")
    public String ereJson() { return ere(); }

    @GetMapping("/pn/advice")
    public String advice() { throw new IllegalArgumentException("bad argument"); }

    @GetMapping(path = "/pn/advice-json", produces = "application/json")
    public String adviceJson() { throw new IllegalArgumentException("bad argument"); }

    /** The exception handler method itself declares produces JSON. */
    @GetMapping("/pn/advice-produced")
    public String adviceProduced() { throw new IllegalStateException("bad state"); }

    @GetMapping("/pn/missing")
    public String missing(@RequestParam String need) { return need; }

    @GetMapping(path = "/pn/missing-json", produces = "application/json")
    public String missingJson(@RequestParam String need) { return need; }

    @GetMapping("/pn/boom")
    public String boom() { throw new RuntimeException("boom"); }

    @GetMapping(path = "/pn/boom-json", produces = "application/json")
    public String boomJson() { throw new RuntimeException("boom"); }

    /** Fixed temporal values, so the written text is not the clock. */
    @GetMapping("/pn/times")
    public Map<String, Object> times() { return timesMap(); }

    @GetMapping("/pn/props")
    public ProblemDetail props() {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, "when");
        pd.setTitle("when");
        for (Map.Entry<String, Object> e : timesMap().entrySet()) {
            pd.setProperty(e.getKey(), e.getValue());
        }
        return pd;
    }

    @GetMapping(path = "/pn/props-json", produces = "application/json")
    public ProblemDetail propsJson() { return props(); }

    static Map<String, Object> timesMap() {
        ZoneId paris = ZoneId.of("Europe/Paris");
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("instant0", Instant.parse("2020-01-02T03:04:05Z"));
        m.put("instant3", Instant.parse("2020-01-02T03:04:05.123Z"));
        m.put("instant6", Instant.parse("2020-01-02T03:04:05.123456Z"));
        m.put("instant9", Instant.parse("2020-01-02T03:04:05.123456789Z"));
        m.put("offset0", OffsetDateTime.parse("2020-01-02T03:04:05Z"));
        m.put("offset3", OffsetDateTime.parse("2020-01-02T03:04:05.123+01:00"));
        m.put("offset6", OffsetDateTime.parse("2020-01-02T03:04:05.123456+01:00"));
        m.put("offset9", OffsetDateTime.parse("2020-01-02T03:04:05.123456789+01:00"));
        m.put("zoned0", ZonedDateTime.of(2020, 1, 2, 3, 4, 5, 0, paris));
        m.put("zoned3", ZonedDateTime.of(2020, 1, 2, 3, 4, 5, 123_000_000, paris));
        m.put("zoned6", ZonedDateTime.of(2020, 1, 2, 3, 4, 5, 123_456_000, paris));
        m.put("zoned9", ZonedDateTime.of(2020, 1, 2, 3, 4, 5, 123_456_789, paris));
        m.put("ldt0", LocalDateTime.parse("2020-01-02T03:04:05"));
        m.put("ldt3", LocalDateTime.parse("2020-01-02T03:04:05.123"));
        m.put("ldt6", LocalDateTime.parse("2020-01-02T03:04:05.123456"));
        m.put("ldt9", LocalDateTime.parse("2020-01-02T03:04:05.123456789"));
        m.put("lt0", LocalTime.of(3, 4));
        m.put("ltSec", LocalTime.of(3, 4, 5));
        m.put("lt3", LocalTime.of(3, 4, 5, 123_000_000));
        m.put("lt6", LocalTime.of(3, 4, 5, 123_456_000));
        m.put("lt9", LocalTime.of(3, 4, 5, 123_456_789));
        m.put("date", Date.from(Instant.parse("2020-01-02T03:04:05.123Z")));
        return m;
    }
}
