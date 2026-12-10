package review3;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.Optional;
import com.fasterxml.jackson.annotation.JsonFormat;
import com.fasterxml.jackson.annotation.JsonInclude;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;

@SpringBootApplication(scanBasePackages = {"review3", "recorder.rec"})
@RestController
public class ReviewApp {
    public static void main(String[] args) { SpringApplication.run(ReviewApp.class, args); }

    @GetMapping("/entity")
    public ResponseEntity<String> entity() {
        return ResponseEntity.ok().eTag("\"rev,7\"")
            .header("Last-Modified", "Wed, 01 Jan 2020 00:00:00 GMT").body("edition");
    }

    @GetMapping("/number/{id}")
    public String number(@PathVariable int id) { return String.valueOf(id); }

    @GetMapping("/sum")
    public String sum(@RequestParam int n, @RequestHeader("X-Count") int count) {
        return String.valueOf(n + count);
    }

    @GetMapping(value="/media", produces="text/plain;version=2")
    public String media() { return "review"; }

    @GetMapping("/session")
    public String session(HttpServletRequest req) {
        return String.valueOf(req.getSession().getMaxInactiveInterval());
    }

    @GetMapping("/redirect")
    public void redirect(HttpServletResponse res) throws Exception { res.sendRedirect("edition"); }

    @PostMapping("/decimal")
    public BigDecimal decimal(@RequestBody BigDecimal x) { return x; }

    @PostMapping("/integer")
    public Integer integer(@RequestBody Integer x) { return x; }

    @PostMapping("/day")
    public LocalDate day(@RequestBody LocalDate x) { return x; }

    public record Invoice(@JsonFormat(shape=JsonFormat.Shape.STRING) BigDecimal unitPrice,
                          @JsonInclude(JsonInclude.Include.NON_ABSENT) Optional<Long> batchNumber) {}
    @PostMapping("/invoice")
    public Invoice invoice(@RequestBody Invoice x) { return x; }
}
