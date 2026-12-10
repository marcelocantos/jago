// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseBody;

/**
 * A @Controller (not @RestController) whose methods return values without
 * @ResponseBody: Spring resolves a String as a view name and any other
 * object as a model attribute, so what reaches the client is the view
 * resolver's doing (forward, redirect, the static resource handler's
 * 404), never the String as a body. rt/web does not implement view
 * resolution and refuses these methods by name. The exception handler
 * below returns a view name too, so every operation of this controller
 * is refused (an exception from any of them could reach it).
 */
@Controller
@Profile("views")
@RequestMapping("/rv/view")
public class ViewController {
    @GetMapping("/string")
    public String string() { return "hello"; }

    @GetMapping("/redirect")
    public String redirect() { return "redirect:/rv/view/target"; }

    @GetMapping("/forward")
    public String forward() { return "forward:/rv/view/target"; }

    @GetMapping("/model")
    public Map<String, String> model() {
        Map<String, String> m = new LinkedHashMap<>();
        m.put("k", "v");
        return m;
    }

    @GetMapping("/void")
    public void plainVoid() { }

    @GetMapping("/state")
    public String state() { throw new IllegalStateException("view-boom"); }

    @GetMapping("/target")
    @ResponseBody
    public String target() { return "target"; }

    @ExceptionHandler(IllegalStateException.class)
    public String onState(IllegalStateException e) { return "state:" + e.getMessage(); }
}
