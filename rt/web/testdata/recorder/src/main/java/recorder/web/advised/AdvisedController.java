// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web.advised;

import jakarta.validation.Valid;
import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;
import recorder.web.ItemNotFoundException;
import recorder.web.Person;
import recorder.web.ValidatedOrder;

/** Exceptions that reach @ExceptionHandler methods: local first, then two ordered advice beans. */
@RestController
@RequestMapping("/adv")
public class AdvisedController {
    @GetMapping("/domain")
    public String domain() { throw new DomainException("D1", "domain failure"); }

    @GetMapping("/sub-domain")
    public String subDomain() { throw new SubDomainException("sub failure"); }

    @GetMapping("/illegal-arg")
    public String illegalArg() { throw new IllegalArgumentException("bad argument"); }

    @GetMapping("/illegal-state")
    public String illegalState() { throw new IllegalStateException("bad state"); }

    @GetMapping("/runtime")
    public String runtime() { throw new RuntimeException("plain runtime"); }

    @GetMapping("/checked")
    public String checked() throws Exception { throw new Exception("plain checked"); }

    @GetMapping("/wrapped-domain")
    public String wrappedDomain() { throw new RuntimeException("wrapper", new DomainException("D2", "inner domain")); }

    @GetMapping("/wrapped-state")
    public String wrappedState() { throw new UnsupportedOperationException("outer", new IllegalStateException("inner state")); }

    @GetMapping("/annotated")
    public String annotated() { throw new ItemNotFoundException("annotated but advised"); }

    @GetMapping("/teapot")
    public String teapot() throws Exception { throw new TeapotException("tea"); }

    @GetMapping("/rse")
    public String rse() { throw new ResponseStatusException(HttpStatus.NOT_ACCEPTABLE, "rse in advised"); }

    @GetMapping("/number-format")
    public String numberFormat() { return String.valueOf(Integer.parseInt("x1")); }

    @GetMapping("/handler-throws")
    public String handlerThrows() { throw new ArrayIndexOutOfBoundsException("trigger"); }

    @GetMapping("/item/{id}")
    public String item(@PathVariable int id, @RequestParam int qty) { return id + "x" + qty; }

    @PostMapping("/person")
    public Person person(@RequestBody Person p) { return p; }

    @PostMapping("/order")
    public ValidatedOrder order(@Valid @RequestBody ValidatedOrder o) { return o; }

    @GetMapping("/void-status")
    public String voidStatus() { throw new SecurityException("denied"); }

    @GetMapping("/string-handler")
    public String stringHandler() { throw new ClassCastException("cast"); }

    @ExceptionHandler(IllegalStateException.class)
    public ResponseEntity<Map<String, Object>> onIllegalState(IllegalStateException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "AdvisedController");
        m.put("message", ex.getMessage());
        return ResponseEntity.status(HttpStatus.CONFLICT).body(m);
    }

    @ExceptionHandler(SecurityException.class)
    @ResponseStatus(HttpStatus.FORBIDDEN)
    public void onSecurity() { }

    @ExceptionHandler(ClassCastException.class)
    @ResponseStatus(HttpStatus.BAD_GATEWAY)
    public String onCast(ClassCastException ex) { return "cast:" + ex.getMessage(); }
}
