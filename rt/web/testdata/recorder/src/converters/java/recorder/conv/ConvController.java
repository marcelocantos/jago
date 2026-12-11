// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.conv;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Arrays;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;
import recorder.web.Address;
import recorder.web.Color;
import recorder.web.Person;

/**
 * Handlers whose answers and bodies a YAML or a JAXB converter installed
 * beside Jackson may take over: the same results with no produces
 * condition, with produces naming JSON, naming YAML, naming both.
 */
@RestController
@Profile("converters")
@RequestMapping("/rv/conv")
public class ConvController {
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

    @GetMapping("/text")
    public String text() { return "hello"; }

    @GetMapping("/person")
    public Person person() { return sample(); }

    @GetMapping(path = "/person-json", produces = "application/json")
    public Person personJson() { return sample(); }

    @GetMapping(path = "/person-yaml", produces = "application/yaml")
    public Person personYaml() { return sample(); }

    @GetMapping(path = "/person-either", produces = {"application/json", "application/yaml"})
    public Person personEither() { return sample(); }

    @GetMapping("/bytes")
    public byte[] bytes() { return new byte[] {1, 2, 3}; }

    @GetMapping("/void")
    public void nothing() { }

    @PostMapping("/person-in")
    public String personIn(@RequestBody Person p) { return "in:" + p.getName(); }

    @PostMapping(path = "/person-in-json", consumes = "application/json")
    public String personInJson(@RequestBody Person p) { return "json:" + p.getName(); }

    @PostMapping("/text-in")
    public String textIn(@RequestBody String body) { return "text:" + body; }

    /** No body is read: the Content-Type of the request is not looked at. */
    @PostMapping("/no-body")
    public String noBody() { return "ok"; }

    // Mappings that declare produces and consumes, for the plan of the converters
    // (README, "Message converters"): JSON only, JSON and YAML, YAML only, none.

    @GetMapping(path = "/text-json", produces = "application/json")
    public String textJson() { return "hello"; }

    @GetMapping("/boom")
    public String boom() { throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "boom"); }

    @GetMapping(path = "/boom-json", produces = "application/json")
    public String boomJson() { throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "boom"); }

    @PostMapping(path = "/person-in-either", consumes = {"application/json", "application/yaml"})
    public String personInEither(@RequestBody Person p) { return "either:" + p.getName(); }

    @PostMapping(path = "/person-in-yaml", consumes = "application/yaml")
    public String personInYaml(@RequestBody Person p) { return "yaml:" + p.getName(); }

    @PostMapping(path = "/person-echo", consumes = "application/json", produces = "application/json")
    public Person personEcho(@RequestBody Person p) { return p; }

    @PostMapping(path = "/person-echo-either", consumes = {"application/json", "application/yaml"}, produces = {"application/json", "application/yaml"})
    public Person personEchoEither(@RequestBody Person p) { return p; }
}
