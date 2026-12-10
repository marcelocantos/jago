// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Mappings that consume or produce XML beside siblings that do not: a
 * pack that refuses the XML mapping must not change the answer of a
 * request Spring routes elsewhere. The recorder has no XML message
 * converter on its class path; the mappings are chosen by Spring's
 * request conditions alone.
 */
@RestController
@Profile("xmlroute")
@RequestMapping("/rv/route")
public class XmlRouteController {
    @PostMapping(path = "/c", consumes = "application/json")
    public String consJson(@RequestBody String body) { return "json"; }

    @PostMapping(path = "/c", consumes = "application/xml")
    public String consXml(@RequestBody String body) { return "xml"; }

    @PostMapping(path = "/c", consumes = "text/plain")
    public String consText(@RequestBody String body) { return "text"; }

    @PostMapping(path = "/c2", consumes = {"application/json", "text/xml"})
    public String consTwo(@RequestBody String body) { return "two"; }

    @PostMapping(path = "/c3", consumes = "application/vnd.acme+xml")
    public String consPlus(@RequestBody String body) { return "plus-xml"; }

    @PostMapping(path = "/c3", consumes = "application/json")
    public String consPlusSibling(@RequestBody String body) { return "plus-json"; }

    @GetMapping(path = "/p", produces = "application/json")
    public String prodJson() { return "{\"p\":1}"; }

    @GetMapping(path = "/p", produces = "application/xml")
    public String prodXml() { return "<p/>"; }

    @GetMapping(path = "/p", produces = "text/plain")
    public String prodText() { return "p"; }

    @GetMapping(path = "/mixed", produces = {"application/json", "application/xml"})
    public String mixed() { return "mixed"; }

    @GetMapping(path = "/only-xml", produces = "text/xml")
    public String onlyXml() { return "<x/>"; }

    @GetMapping(path = "/bean")
    public Map<String, Object> bean() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("a", 1);
        return m;
    }

    @GetMapping(path = "/plain")
    public String plain() { return "plain"; }
}
