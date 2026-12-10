package review.web;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@Validated
@RestController
@RequestMapping("/rv/mv")
public class MethodController {
    @GetMapping("/{id}")
    public String get(@PathVariable @Min(1) @Max(10) int id,
            @RequestParam @NotBlank String q,
            @RequestHeader("X-N") @Min(0) int n) {
        return id + ":" + q + ":" + n;
    }
}
