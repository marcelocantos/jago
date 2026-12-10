package review.web;

import java.util.Optional;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Form;
import review.json.Node;

@RestController
@RequestMapping("/rv/body")
public class BodyController {
    @PostMapping("/form")
    public Form form(@RequestBody Form f) { return f; }

    @PostMapping("/str")
    public String str(@RequestBody String s) { return s; }

    @PostMapping("/opt")
    public Optional<Form> opt(@RequestBody Optional<Form> f) { return f; }

    @PostMapping("/loose")
    public Form loose(@RequestBody(required = false) Form f) { return f; }

    @PostMapping("/int")
    public Integer bodyInt(@RequestBody Integer n) { return n; }

    @PostMapping("/cycle")
    public Node cycle(@RequestBody Node n) { return n; }
}
