// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseBody;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/** Advice for the rv profiles: the one that cannot be honoured, and the ones that can. */
public class Advice {
    /**
     * Global @ControllerAdvice without @ResponseBody: the String is a view
     * name, so an IllegalStateException from any controller is answered by
     * the view resolver (a 404 from the static resource handler), not with
     * the String. rt/web cannot honour the method and registration fails,
     * naming it.
     */
    @ControllerAdvice
    @Profile("viewadvice")
    public static class View {
        @ExceptionHandler(IllegalStateException.class)
        public String onState(IllegalStateException e) { return "high:" + e.getMessage(); }
    }

    /** Bodies: @ResponseBody on the method of a @ControllerAdvice. */
    @ControllerAdvice
    @Profile("bodyadvice")
    public static class Annotated {
        @ExceptionHandler(IllegalStateException.class)
        @ResponseBody
        public String onState(IllegalStateException e) { return "annotated:" + e.getMessage(); }
    }

    /** Bodies: a String from a @RestControllerAdvice, and a ResponseEntity. */
    @RestControllerAdvice
    @Profile("bodyadvice")
    public static class Rest {
        @ExceptionHandler(ArithmeticException.class)
        public String onArith(ArithmeticException e) { return "rest:" + e.getMessage(); }

        @ExceptionHandler(IllegalArgumentException.class)
        public ResponseEntity<Map<String, Object>> onIllegal(IllegalArgumentException e) {
            Map<String, Object> m = new LinkedHashMap<>();
            m.put("handledBy", "Rest.onIllegal");
            m.put("message", e.getMessage());
            return ResponseEntity.status(HttpStatus.CONFLICT).body(m);
        }
    }

    /** The operations the advice above answers for. */
    @RestController
    @Profile({"viewadvice", "bodyadvice"})
    @RequestMapping("/rv/va")
    public static class Controller {
        @GetMapping("/ok")
        public String ok() { return "ok"; }

        @GetMapping("/state")
        public String state() { throw new IllegalStateException("boom"); }

        @GetMapping("/arith")
        public String arith() { throw new ArithmeticException("div"); }

        @GetMapping("/illegal")
        public String illegal() { throw new IllegalArgumentException("arg"); }
    }
}
