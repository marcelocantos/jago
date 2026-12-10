package review.web;

import jakarta.validation.Valid;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Form;
import review.dto.Pair;

@RestController
@RequestMapping("/rv/val")
public class ValidController {
    @PostMapping("/form")
    public Form form(@Valid @RequestBody Form f) { return f; }

    @PostMapping("/checked")
    public Form checked(@Validated @RequestBody Form f) { return f; }

    @PostMapping("/raw")
    public Form raw(@RequestBody Form f) { return f; }

    @PostMapping("/pair")
    public Pair pair(@Valid @RequestBody Pair p) { return p; }
}
