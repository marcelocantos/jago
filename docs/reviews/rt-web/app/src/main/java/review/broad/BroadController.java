package review.broad;

import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Form;

@RestController
@RequestMapping("/rv/broad")
public class BroadController {
    @GetMapping("/state")
    public void state() { throw new IllegalStateException("broad-state"); }

    @GetMapping("/runtime")
    public void runtime() { throw new IllegalArgumentException("broad-arg"); }

    @PostMapping("/form")
    public Form form(@Valid @RequestBody Form f) { return f; }
}
