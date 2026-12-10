package seed.web;
import org.springframework.web.bind.annotation.*;
@RestController public class Status {
    @GetMapping("/status") public String status() { return "ready"; }
}
