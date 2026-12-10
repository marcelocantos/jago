package review.web;

import org.springframework.web.bind.annotation.CrossOrigin;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

/** Overlapping patterns, conditions, HEAD and OPTIONS. */
@RestController
@RequestMapping("/rv/route")
public class RouteController {
    @GetMapping("/lit")
    public String lit() { return "lit"; }

    @GetMapping("/lit/")
    public String litSlash() { return "lit-slash"; }

    @GetMapping("/Case")
    public String caseExact() { return "Case"; }

    @GetMapping("/item/special")
    public String itemSpecial() { return "special"; }

    @GetMapping("/item/{id}")
    public String item(@org.springframework.web.bind.annotation.PathVariable String id) { return "item:" + id; }

    @GetMapping("/item/{id}/parts/{part}")
    public String itemParts(@org.springframework.web.bind.annotation.PathVariable String id,
            @org.springframework.web.bind.annotation.PathVariable("part") String p) { return id + ":" + p; }

    @GetMapping("/re/{id:[0-9]+}")
    public String num(@org.springframework.web.bind.annotation.PathVariable String id) { return "num:" + id; }

    @GetMapping("/re/{id:[a-z]+}")
    public String word(@org.springframework.web.bind.annotation.PathVariable String id) { return "word:" + id; }

    @GetMapping("/pair/{a}-{b}")
    public String pair(@org.springframework.web.bind.annotation.PathVariable String a,
            @org.springframework.web.bind.annotation.PathVariable String b) { return a + "-" + b; }

    @GetMapping("/wild/exact")
    public String wildExact() { return "exact"; }

    @GetMapping("/wild/*/leaf")
    public String leaf() { return "leaf"; }

    @GetMapping("/wild/{v}/twig")
    public String twig(@org.springframework.web.bind.annotation.PathVariable String v) { return "twig:" + v; }

    @GetMapping("/wild/*")
    public String one() { return "one"; }

    @GetMapping("/wild/**")
    public String many() { return "many"; }

    @GetMapping("/files/{*rest}")
    public String rest(@org.springframework.web.bind.annotation.PathVariable String rest) { return "rest:" + rest; }

    // /mid/**/end is illegal for PathPatternParser (Spring refuses it at
    // startup). /** is the legal form of the same wildcard.
    @GetMapping("/deep/**")
    public String mid() { return "mid"; }

    @GetMapping("/qm/a?c")
    public String qmark() { return "qmark"; }

    @GetMapping("/qm/ab*")
    public String glob() { return "glob"; }

    @GetMapping("/ext/{name}.{ext}")
    public String ext(@org.springframework.web.bind.annotation.PathVariable String name,
            @org.springframework.web.bind.annotation.PathVariable String ext) { return name + "|" + ext; }

    @GetMapping("/file/{name}.json")
    public String fileJson(@org.springframework.web.bind.annotation.PathVariable String name) { return "json:" + name; }

    @GetMapping("/file/{name}")
    public String fileVar(@org.springframework.web.bind.annotation.PathVariable String name) { return "var:" + name; }

    @GetMapping("/empty//x")
    public String emptyLit() { return "empty-lit"; }

    @GetMapping("/seg/{a}/{b}")
    public String twoSeg(@org.springframework.web.bind.annotation.PathVariable String a,
            @org.springframework.web.bind.annotation.PathVariable String b) { return a + "/" + b; }

    @GetMapping("/n/{id:[0-9]{2}}")
    public String twoDigits(@org.springframework.web.bind.annotation.PathVariable String id) { return "two:" + id; }

    @GetMapping("/n/{id:.+}")
    public String dotPlus(@org.springframework.web.bind.annotation.PathVariable String id) { return "dot:" + id; }

    @GetMapping("/m")
    public String getOnly() { return "get"; }

    @PostMapping("/m")
    public String postOnly() { return "post"; }

    @RequestMapping(value = "/m", method = {RequestMethod.PUT, RequestMethod.PATCH})
    public String putPatch() { return "put-patch"; }

    @GetMapping("/headbody")
    public String headGet() { return "head-body"; }

    @RequestMapping(value = "/head", method = RequestMethod.HEAD)
    public void headOnly() { }

    @GetMapping("/head")
    public String headGetToo() { return "get-for-head"; }

    @RequestMapping(value = "/opt", method = RequestMethod.OPTIONS)
    public String optExplicit() { return "opt"; }

    @GetMapping(value = "/params", params = "mode=a")
    public String paramsA() { return "a"; }

    @GetMapping(value = "/params", params = "mode=b")
    public String paramsB() { return "b"; }

    @GetMapping(value = "/params", params = {"mode=b", "extra"})
    public String paramsBExtra() { return "b-extra"; }

    @GetMapping(value = "/params", params = "!mode")
    public String paramsNone() { return "none"; }

    @GetMapping(value = "/p2", params = "kind!=x")
    public String paramsNot() { return "not-x"; }

    @GetMapping(value = "/hdr", headers = "X-Api=1")
    public String hdr1() { return "h1"; }

    @GetMapping(value = "/hdr", headers = "X-Api=2")
    public String hdr2() { return "h2"; }

    @GetMapping(value = "/hdr2", headers = "X-Token")
    public String hdrPresent() { return "tok"; }

    @GetMapping(value = "/hdr3", headers = "!X-Block")
    public String hdrNot() { return "open"; }

    @PostMapping(value = "/c", consumes = "application/json")
    public String consJson() { return "json"; }

    @PostMapping(value = "/c", consumes = "text/plain")
    public String consText() { return "text"; }

    @PostMapping(value = "/c", consumes = "application/xml")
    public String consXml() { return "xml"; }

    @PostMapping(value = "/cstar", consumes = "text/*")
    public String consStar() { return "text-star"; }

    @PostMapping(value = "/cnot", consumes = "!text/plain")
    public String consNot() { return "not-text"; }

    @GetMapping(value = "/p", produces = "application/json")
    public String prodJson() { return "{\"k\":1}"; }

    @GetMapping(value = "/p", produces = "text/plain")
    public String prodText() { return "text"; }

    @GetMapping(value = "/neg", produces = {"application/json", "text/plain"})
    public String neg() { return "neg"; }

    @GetMapping(value = "/cs", produces = "text/plain;charset=ISO-8859-1")
    public String prodCharset() { return "caf\u00e9"; }

    @GetMapping({"/a1", "/a2"})
    public String alias() { return "alias"; }

    @RequestMapping(value = "/both", method = {RequestMethod.GET, RequestMethod.POST})
    public String both() { return "both"; }

    @GetMapping("/ambiguous/{a}")
    public String ambiguousA(@org.springframework.web.bind.annotation.PathVariable String a) { return "a:" + a; }

    @GetMapping("/ambiguous/{b}")
    public String ambiguousB(@org.springframework.web.bind.annotation.PathVariable String b) { return "b:" + b; }

    @CrossOrigin(origins = "https://app.example")
    @GetMapping("/cors")
    public String cors() { return "cors"; }

    @GetMapping(value = "/onlyjson", produces = "application/json")
    public String onlyJson() { return "{\"ok\":true}"; }

    @PostMapping(value = "/onlyjson", consumes = "application/json", produces = "application/json")
    public String onlyJsonPost() { return "{\"posted\":true}"; }

}
