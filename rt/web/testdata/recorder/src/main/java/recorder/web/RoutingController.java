// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

/** Path patterns, request conditions and best-match ordering. */
@RestController
@RequestMapping("/routing")
public class RoutingController {
    @GetMapping
    public String root() { return "root"; }

    @GetMapping("/literal")
    public String literal() { return "literal"; }

    @GetMapping("/slash/")
    public String trailing() { return "declared-with-slash"; }

    @GetMapping("/items/{id}")
    public String item(@PathVariable String id) { return "item:" + id; }

    @GetMapping("/items/special")
    public String special() { return "special"; }

    @GetMapping("/items/{id}/parts/{part}")
    public String part(@PathVariable String id, @PathVariable("part") String p) { return "part:" + id + ":" + p; }

    @GetMapping("/regex/{id:[0-9]+}")
    public String regexNum(@PathVariable String id) { return "num:" + id; }

    @GetMapping("/regex/{name:[a-z]+}")
    public String regexName(@PathVariable String name) { return "name:" + name; }

    @GetMapping("/version/{major:\\d+}.{minor:\\d+}")
    public String version(@PathVariable String major, @PathVariable String minor) { return "v:" + major + ":" + minor; }

    @GetMapping("/wild/*")
    public String oneStar() { return "one-star"; }

    @GetMapping("/wild/**")
    public String twoStar() { return "two-star"; }

    @GetMapping("/wild/exact")
    public String wildExact() { return "exact"; }

    @GetMapping("/wild/*/leaf")
    public String starLeaf() { return "star-leaf"; }

    @GetMapping("/wild/{v}/twig")
    public String varTwig(@PathVariable String v) { return "var-twig:" + v; }

    @GetMapping("/files/{*rest}")
    public String rest(@PathVariable String rest) { return "rest:" + rest; }

    @GetMapping("/ext/{name}.{ext}")
    public String ext(@PathVariable String name, @PathVariable String ext) { return name + "|" + ext; }

    @GetMapping("/glob/ab*")
    public String globStar() { return "glob-star"; }

    @GetMapping("/glob/a?c")
    public String globQuestion() { return "glob-question"; }

    @GetMapping("/glob/{v}")
    public String globVar(@PathVariable String v) { return "glob-var:" + v; }

    @GetMapping("/method")
    public String methodGet() { return "get"; }

    @PostMapping("/method")
    public String methodPost() { return "post"; }

    @RequestMapping(value = "/method", method = {RequestMethod.PUT, RequestMethod.PATCH})
    public String methodPutPatch() { return "put-or-patch"; }

    @RequestMapping("/any")
    public String any() { return "any"; }

    @RequestMapping(value = "/headonly", method = RequestMethod.HEAD)
    public void headOnly() { }

    @GetMapping("/headonly")
    public String headOnlyGet() { return "get-for-headonly"; }

    @GetMapping(value = "/params", params = "mode=a")
    public String paramsA() { return "a"; }

    @GetMapping(value = "/params", params = "mode=b")
    public String paramsB() { return "b"; }

    @GetMapping(value = "/params", params = {"mode=b", "extra"})
    public String paramsBExtra() { return "b-extra"; }

    @GetMapping(value = "/params", params = "!mode")
    public String paramsNone() { return "no-mode"; }

    @GetMapping(value = "/params2", params = "kind!=x")
    public String paramsNotX() { return "not-x"; }

    @GetMapping(value = "/headers", headers = "X-Api=1")
    public String headers1() { return "v1"; }

    @GetMapping(value = "/headers", headers = "X-Api=2")
    public String headers2() { return "v2"; }

    @GetMapping(value = "/headers", headers = {"X-Api", "X-Extra"})
    public String headersBoth() { return "api-and-extra"; }

    @GetMapping(value = "/headers2", headers = "!X-Block")
    public String headersNot() { return "not-blocked"; }

    @PostMapping(value = "/consumes", consumes = "application/json")
    public String consumesJson(@RequestBody String body) { return "json:" + body.length(); }

    @PostMapping(value = "/consumes", consumes = "text/plain")
    public String consumesText(@RequestBody String body) { return "text:" + body.length(); }

    @PostMapping(value = "/consumes-any-text", consumes = "text/*")
    public String consumesAnyText(@RequestBody String body) { return "anytext:" + body.length(); }

    @PostMapping(value = "/consumes-not", consumes = "!text/plain")
    public String consumesNot(@RequestBody(required = false) String body) { return "not-text"; }

    @GetMapping(value = "/produces", produces = "application/json")
    public Map<String, Object> producesJson() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("kind", "json");
        return m;
    }

    @GetMapping(value = "/produces", produces = "text/plain")
    public String producesText() { return "text"; }

    @GetMapping(value = "/produces-csv", produces = "text/csv")
    public String producesCsv() { return "a,b\n1,2\n"; }

    @GetMapping({"/alias1", "/alias2"})
    public String alias() { return "alias"; }

    @GetMapping("/ambiguous/{a}")
    public String ambiguousA(@PathVariable String a) { return "a"; }

    @GetMapping("/ambiguous/{b}")
    public String ambiguousB(@PathVariable String b) { return "b"; }
}
