package review2;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import java.io.IOException;
import java.io.InputStream;
import java.io.Reader;
import java.net.URI;
import java.security.Principal;
import java.time.LocalDate;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.TimeZone;
import java.util.concurrent.Callable;
import java.util.concurrent.CompletableFuture;
import org.springframework.core.io.ByteArrayResource;
import org.springframework.core.io.Resource;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.CookieValue;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.InitBinder;
import org.springframework.web.bind.annotation.MatrixVariable;
import org.springframework.web.bind.annotation.ModelAttribute;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RequestPart;
import org.springframework.web.bind.annotation.ResponseBody;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.bind.annotation.SessionAttribute;
import org.springframework.web.context.request.WebRequest;
import org.springframework.web.context.request.async.DeferredResult;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;
import org.springframework.web.multipart.MultipartFile;
import org.springframework.web.servlet.ModelAndView;
import org.springframework.web.servlet.View;
import org.springframework.web.servlet.mvc.method.annotation.ResponseBodyEmitter;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;
import org.springframework.web.servlet.mvc.method.annotation.StreamingResponseBody;
import org.springframework.web.util.UriComponentsBuilder;

/**
 * Registration surface for the round-2 review. Each method is one shape
 * Spring MVC accepts. The pack must match the answer or refuse the
 * method by name at registration.
 */
final class Surface {
    private Surface() {}

    @Controller
    @RequestMapping("/r2/view")
    static class Views {
        @GetMapping("/mav")
        public ModelAndView mav() { return new ModelAndView("home"); }

        @GetMapping("/view")
        public View view() {
            return new View() {
                @Override
                public void render(java.util.Map<String, ?> model, HttpServletRequest request, HttpServletResponse response) throws Exception {
                    response.getWriter().write("view-wrote");
                }

                @Override
                public String getContentType() { return "text/plain"; }
            };
        }

        @GetMapping("/void")
        public void bare() {}

        @GetMapping("/void-res")
        public void withResponse(HttpServletResponse response) throws IOException {
            response.setStatus(201);
            response.getWriter().write("wrote");
        }

        @GetMapping("/string")
        public String name() { return "home"; }

        @GetMapping("/redirect")
        public String redirect() { return "redirect:/r2/view/landed"; }

        @GetMapping("/landed")
        @ResponseBody
        public String landed() { return "landed"; }
    }

    @RestController
    @RequestMapping("/r2/ret")
    static class Returns {
        @GetMapping("/re-void")
        public ResponseEntity<Void> reVoid() { return ResponseEntity.noContent().build(); }

        @GetMapping("/re-str")
        public ResponseEntity<String> reStr() { return ResponseEntity.status(201).body("created"); }

        @GetMapping("/http-entity")
        public HttpEntity<String> entity() { return new HttpEntity<>("entity"); }

        @GetMapping("/callable")
        public Callable<String> callable() { return () -> "later"; }

        @GetMapping("/deferred")
        public DeferredResult<String> deferred() {
            DeferredResult<String> d = new DeferredResult<>();
            d.setResult("later");
            return d;
        }

        @GetMapping("/future")
        public CompletableFuture<String> future() { return CompletableFuture.completedFuture("later"); }

        @GetMapping("/emitter")
        public ResponseBodyEmitter emitter() {
            ResponseBodyEmitter e = new ResponseBodyEmitter();
            try { e.send("a"); e.send("b"); e.complete(); } catch (IOException ignored) {}
            return e;
        }

        @GetMapping("/sse")
        public SseEmitter sse() {
            SseEmitter e = new SseEmitter();
            try { e.send("tick"); e.complete(); } catch (IOException ignored) {}
            return e;
        }

        @GetMapping("/stream")
        public StreamingResponseBody stream() { return out -> out.write("stream".getBytes()); }

        @GetMapping("/resource")
        public Resource resource() { return new ByteArrayResource("file".getBytes()); }

        @GetMapping("/bytes")
        public byte[] bytes() { return new byte[] {1, 2, 3}; }

        @GetMapping("/opt-present")
        public Optional<String> present() { return Optional.of("yes"); }

        @GetMapping("/opt-empty")
        public Optional<String> empty() { return Optional.empty(); }

        @GetMapping("/map")
        public Map<String, String> map() { return Map.of("b", "2", "a", "1"); }
    }

    @RestController
    @RequestMapping("/r2/arg")
    static class Args {
        @ModelAttribute("item")
        public Item item() { return new Item("model"); }

        @InitBinder
        public void initBinder() {}

        @GetMapping("/model")
        public String model(@ModelAttribute("item") Item item) { return item.name; }

        @GetMapping("/principal")
        public String principal(Principal p) { return p == null ? "none" : p.getName(); }

        @GetMapping("/locale")
        public String locale(Locale locale) { return locale.toLanguageTag(); }

        @GetMapping("/zone")
        public String zone(TimeZone zone) { return zone.getID(); }

        @PostMapping("/stream")
        public String stream(InputStream in) throws IOException { return new String(in.readAllBytes()); }

        @PostMapping("/reader")
        public String reader(Reader r) throws IOException {
            char[] buf = new char[64];
            int n = r.read(buf);
            return n < 0 ? "" : new String(buf, 0, n);
        }

        @PostMapping(value = "/part", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
        public String part(@RequestPart(value = "note", required = false) String note) { return String.valueOf(note); }

        @PostMapping(value = "/file", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
        public String file(@RequestParam(value = "file", required = false) MultipartFile file) {
            return file == null ? "none" : file.getOriginalFilename();
        }

        @GetMapping("/matrix/{v}")
        public String matrix(@PathVariable String v, @MatrixVariable(required = false) String q) {
            return v + ":" + q;
        }

        @GetMapping("/cookie")
        public String cookie(@CookieValue(value = "sid", required = false, defaultValue = "anon") String sid) { return sid; }

        @GetMapping("/session")
        public String session(@SessionAttribute(value = "user", required = false) String user) { return String.valueOf(user); }

        @GetMapping("/rattr")
        public String rattr(@RequestAttribute(value = "mark", required = false) String mark) { return String.valueOf(mark); }

        @PostMapping("/errors")
        public String errors(@Valid @RequestBody Item item, org.springframework.validation.BindingResult errors) {
            return errors.hasErrors() ? "bad" : item.name;
        }

        @GetMapping("/uri")
        public String uri(UriComponentsBuilder b) { return b.path("/r2/arg/uri").build().toString(); }

        @GetMapping("/method")
        public String method(HttpMethod method) { return method.name(); }

        @GetMapping("/web")
        public String web(WebRequest req) { return req.getParameter("q") == null ? "none" : req.getParameter("q"); }

        @GetMapping("/servlet")
        public String servlet(HttpServletRequest req) { return req.getRemoteAddr() + "|" + req.getScheme(); }

        static class Item {
            public String name;
            public Item() {}
            public Item(String name) { this.name = name; }
        }
    }

    @RestController
    @RequestMapping("/r2/neg")
    static class Neg {
        @GetMapping(value = "/both", produces = {MediaType.APPLICATION_JSON_VALUE, MediaType.TEXT_PLAIN_VALUE})
        public String both() { return "both"; }

        @GetMapping(value = "/json", produces = MediaType.APPLICATION_JSON_VALUE)
        public Map<String, String> json() { return Map.of("k", "v"); }

        @GetMapping(value = "/text", produces = MediaType.TEXT_PLAIN_VALUE)
        public String text() { return "text"; }

        @PostMapping(value = "/eat-json", consumes = MediaType.APPLICATION_JSON_VALUE)
        public String eatJson(@RequestBody String body) { return body; }

        @PostMapping(value = "/eat-text", consumes = MediaType.TEXT_PLAIN_VALUE)
        public String eatText(@RequestBody String body) { return body; }

        @GetMapping("/str")
        public String str() { return "plain"; }

        @RequestMapping(value = "/allow", method = {org.springframework.web.bind.annotation.RequestMethod.GET, org.springframework.web.bind.annotation.RequestMethod.PUT})
        public String allow() { return "allow"; }

        @GetMapping("/slash")
        public String slash() { return "slash"; }

        @GetMapping("/dot/{name}")
        public String dot(@PathVariable String name) { return name; }

        @GetMapping("/re/{id:[0-9]+}")
        public String re(@PathVariable String id) { return id; }

        @GetMapping("/enc/{name}")
        public String enc(@PathVariable String name) { return name; }

        @GetMapping("/q")
        public String q(@RequestParam(required = false) String a,
                        @RequestParam(defaultValue = "d") String b,
                        @RequestParam Optional<String> c,
                        @RequestHeader(value = "X-A", required = false) String ha,
                        @RequestHeader(value = "X-B", defaultValue = "hb") String hb,
                        @RequestHeader("X-C") Optional<String> hc) {
            return "a=" + a + ";b=" + b + ";c=" + c.map(s -> s).orElse("")
                + ";ha=" + ha + ";hb=" + hb + ";hc=" + hc.orElse("");
        }

        @GetMapping("/int")
        public String ints(@RequestParam int n) { return Integer.toString(n); }

        @GetMapping("/long")
        public String longs(@RequestParam long n) { return Long.toString(n); }

        @GetMapping("/bool")
        public String bools(@RequestParam boolean n) { return Boolean.toString(n); }

        @GetMapping("/double")
        public String doubles(@RequestParam double n) { return Double.toString(n); }

        @GetMapping("/list")
        public String list(@RequestParam List<String> v) { return String.join(",", v); }

        @GetMapping("/date")
        public String date(@RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate d) { return d.toString(); }

        @GetMapping("/date-raw")
        public String dateRaw(@RequestParam LocalDate d) { return d.toString(); }

        @GetMapping("/enum")
        public String en(@RequestParam Color c) { return c.name(); }

        @PostMapping("/valid")
        public String valid(@Valid @RequestBody Person p) { return p.name; }

        enum Color { Red, blue }
    }

    public static class Person {
        @NotBlank
        public String name;
        @jakarta.validation.constraints.Min(1)
        public int age;
        @jakarta.validation.constraints.Size(min = 2, max = 4)
        public String code;
        @jakarta.validation.constraints.Email
        public String email;
        @Valid
        public List<Person> kids;
    }

    @ResponseStatus(value = HttpStatus.CONFLICT, reason = "taken")
    static class Taken extends RuntimeException {
        Taken() { super("taken"); }
    }

    @RestController
    @RequestMapping("/r2/err")
    static class Errs {
        @GetMapping("/status-ex")
        public String statusEx() { throw new Taken(); }

        @GetMapping("/status-method")
        @ResponseStatus(HttpStatus.CREATED)
        public String statusMethod() { return "made"; }

        @GetMapping("/rse")
        public String rse() {
            throw new org.springframework.web.server.ResponseStatusException(HttpStatus.UNPROCESSABLE_ENTITY, "nope");
        }

        @GetMapping("/mismatch")
        public String mismatch(@RequestParam int n) { return Integer.toString(n); }

        @org.springframework.web.bind.annotation.ExceptionHandler(MethodArgumentTypeMismatchException.class)
        public ResponseEntity<String> onMismatch(MethodArgumentTypeMismatchException ex) {
            return ResponseEntity.badRequest().body("mismatch:" + ex.getName());
        }
    }
}
