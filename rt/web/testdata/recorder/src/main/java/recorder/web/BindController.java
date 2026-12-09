// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import java.math.BigDecimal;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.CookieValue;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** Argument binding and type conversion. */
@RestController
@RequestMapping("/bind")
public class BindController {
    // ---- path variables
    @GetMapping("/path/string/{v}")
    public String pathString(@PathVariable String v) { return "[" + v + "]"; }

    @GetMapping("/path/int/{v}")
    public String pathInt(@PathVariable int v) { return String.valueOf(v); }

    @GetMapping("/path/long/{v}")
    public String pathLong(@PathVariable long v) { return String.valueOf(v); }

    @GetMapping("/path/integer/{v}")
    public String pathInteger(@PathVariable Integer v) { return String.valueOf(v); }

    @GetMapping("/path/short/{v}")
    public String pathShort(@PathVariable short v) { return String.valueOf(v); }

    @GetMapping("/path/bool/{v}")
    public String pathBool(@PathVariable boolean v) { return String.valueOf(v); }

    @GetMapping("/path/double/{v}")
    public String pathDouble(@PathVariable double v) { return String.valueOf(v); }

    @GetMapping("/path/decimal/{v}")
    public String pathDecimal(@PathVariable BigDecimal v) { return v.toString() + "/" + v.scale(); }

    @GetMapping("/path/uuid/{v}")
    public String pathUuid(@PathVariable UUID v) { return v.toString(); }

    @GetMapping("/path/enum/{v}")
    public String pathEnum(@PathVariable Color v) { return v.name(); }

    @GetMapping("/path/date/{v}")
    public String pathDate(@PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate v) { return v.toString(); }

    @GetMapping("/path/named/{item-id}")
    public String pathNamed(@PathVariable("item-id") long id) { return String.valueOf(id); }

    @GetMapping({"/path/optional", "/path/optional/{v}"})
    public String pathOptional(@PathVariable(required = false) Integer v) { return String.valueOf(v); }

    @GetMapping("/path/missing")
    public String pathMissing(@PathVariable String nope) { return nope; }

    // ---- request parameters
    @GetMapping("/param/required")
    public String paramRequired(@RequestParam String name) { return "[" + name + "]"; }

    @GetMapping("/param/optional")
    public String paramOptional(@RequestParam(required = false) String name) { return String.valueOf(name); }

    @GetMapping("/param/default")
    public String paramDefault(@RequestParam(defaultValue = "10") int size) { return String.valueOf(size); }

    @GetMapping("/param/default-string")
    public String paramDefaultString(@RequestParam(defaultValue = "anon") String name) { return "[" + name + "]"; }

    @GetMapping("/param/named")
    public String paramNamed(@RequestParam("q") String query, @RequestParam(name = "p", required = false) Integer page) {
        return query + "/" + page;
    }

    @GetMapping("/param/int")
    public String paramInt(@RequestParam int n) { return String.valueOf(n); }

    @GetMapping("/param/integer")
    public String paramInteger(@RequestParam(required = false) Integer n) { return String.valueOf(n); }

    @GetMapping("/param/integer-required")
    public String paramIntegerRequired(@RequestParam Integer n) { return String.valueOf(n); }

    @GetMapping("/param/primitive-optional")
    public String paramPrimitiveOptional(@RequestParam(required = false) int n) { return String.valueOf(n); }

    @GetMapping("/param/long")
    public String paramLong(@RequestParam long n) { return String.valueOf(n); }

    @GetMapping("/param/double")
    public String paramDouble(@RequestParam double n) { return String.valueOf(n); }

    @GetMapping("/param/bool")
    public String paramBool(@RequestParam boolean flag) { return String.valueOf(flag); }

    @GetMapping("/param/boolean-box")
    public String paramBooleanBox(@RequestParam(required = false) Boolean flag) { return String.valueOf(flag); }

    @GetMapping("/param/decimal")
    public String paramDecimal(@RequestParam BigDecimal amount) { return amount.toString() + "/" + amount.scale(); }

    @GetMapping("/param/uuid")
    public String paramUuid(@RequestParam UUID id) { return id.toString(); }

    @GetMapping("/param/enum")
    public String paramEnum(@RequestParam Color color) { return color.name(); }

    @GetMapping("/param/enum-optional")
    public String paramEnumOptional(@RequestParam(required = false) Color color) { return String.valueOf(color); }

    @GetMapping("/param/date")
    public String paramDate(@RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate day) { return day.toString(); }

    @GetMapping("/param/datetime")
    public String paramDateTime(@RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) LocalDateTime at) { return at.toString(); }

    @GetMapping("/param/date-pattern")
    public String paramDatePattern(@RequestParam @DateTimeFormat(pattern = "dd/MM/yyyy") LocalDate day) { return day.toString(); }

    @GetMapping("/param/date-plain")
    public String paramDatePlain(@RequestParam LocalDate day) { return day.toString(); }

    @GetMapping("/param/instant")
    public String paramInstant(@RequestParam Instant at) { return at.toString(); }

    @GetMapping("/param/list")
    public String paramList(@RequestParam List<String> tag) { return tag.size() + ":" + String.join("|", tag); }

    @GetMapping("/param/list-optional")
    public String paramListOptional(@RequestParam(required = false) List<String> tag) { return String.valueOf(tag); }

    @GetMapping("/param/intlist")
    public String paramIntList(@RequestParam List<Integer> id) {
        int sum = 0;
        for (Integer i : id) { sum += i; }
        return id.size() + ":" + sum;
    }

    @GetMapping("/param/array")
    public String paramArray(@RequestParam String[] tag) { return tag.length + ":" + String.join("|", tag); }

    @GetMapping("/param/intarray")
    public String paramIntArray(@RequestParam int[] id) {
        int sum = 0;
        for (int i : id) { sum += i; }
        return id.length + ":" + sum;
    }

    @GetMapping("/param/optional-type")
    public String paramOptionalType(@RequestParam Optional<Integer> n) { return n.map(i -> "some:" + i).orElse("none"); }

    @GetMapping("/param/map")
    public String paramMap(@RequestParam Map<String, String> all) {
        StringBuilder sb = new StringBuilder();
        for (Map.Entry<String, String> e : all.entrySet()) {
            sb.append(e.getKey()).append('=').append(e.getValue()).append(';');
        }
        return sb.toString();
    }

    @GetMapping("/param/multi")
    public String paramMulti(@RequestParam String q, @RequestParam(defaultValue = "0") int page,
            @RequestParam(required = false) Integer size, @RequestParam(defaultValue = "false") boolean desc) {
        return q + "/" + page + "/" + size + "/" + desc;
    }

    @PostMapping("/param/form")
    public String paramForm(@RequestParam String name, @RequestParam(defaultValue = "1") int qty) { return name + "x" + qty; }

    // ---- headers and cookies
    @GetMapping("/header/required")
    public String headerRequired(@RequestHeader("X-Token") String token) { return "[" + token + "]"; }

    @GetMapping("/header/optional")
    public String headerOptional(@RequestHeader(value = "X-Token", required = false) String token) { return String.valueOf(token); }

    @GetMapping("/header/default")
    public String headerDefault(@RequestHeader(value = "X-Level", defaultValue = "3") int level) { return String.valueOf(level); }

    @GetMapping("/header/int")
    public String headerInt(@RequestHeader("X-Count") int count) { return String.valueOf(count); }

    @GetMapping("/header/list")
    public String headerList(@RequestHeader("X-Tags") List<String> tags) { return tags.size() + ":" + String.join("|", tags); }

    @GetMapping("/header/implicit-name")
    public String headerImplicit(@RequestHeader String accept) { return accept; }

    @GetMapping("/cookie")
    public String cookie(@CookieValue(value = "sid", required = false) String sid, @CookieValue(value = "n", defaultValue = "7") int n) {
        return sid + "/" + n;
    }

    @GetMapping("/cookie/required")
    public String cookieRequired(@CookieValue("sid") String sid) { return sid; }

    // ---- bodies
    @PostMapping("/body/person")
    public Person bodyPerson(@RequestBody Person p) { return p; }

    @PutMapping("/body/person/{id}")
    public Person bodyPersonPut(@PathVariable long id, @RequestBody Person p) {
        p.setId(id);
        return p;
    }

    @PostMapping("/body/list")
    public List<Person> bodyList(@RequestBody List<Person> ps) { return ps; }

    @PostMapping("/body/map")
    public Map<String, Object> bodyMap(@RequestBody Map<String, Object> m) { return m; }

    @PostMapping("/body/string")
    public String bodyString(@RequestBody String s) { return s.length() + ":" + s; }

    @PostMapping("/body/optional")
    public String bodyOptional(@RequestBody(required = false) Person p) { return p == null ? "none" : String.valueOf(p.getName()); }

    @PostMapping("/body/optional-type")
    public String bodyOptionalType(@RequestBody Optional<Person> p) { return p.map(x -> "some:" + x.getName()).orElse("none"); }

    @PostMapping("/body/int")
    public String bodyInt(@RequestBody Integer n) { return String.valueOf(n); }

    @PostMapping("/body/strings")
    public String bodyStrings(@RequestBody List<String> items) { return String.valueOf(items); }
}
