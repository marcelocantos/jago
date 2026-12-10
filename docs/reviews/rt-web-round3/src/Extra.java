package review3;

import java.util.List;
import java.util.Map;
import jakarta.servlet.DispatcherType;
import jakarta.servlet.Filter;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.StringHttpMessageConverter;
import org.springframework.web.bind.annotation.*;

@Configuration
@Profile("extra")
public class Extra {
    @Bean @Profile("!ratchet")
    FilterRegistrationBean<Filter> reviewDispatch() {
        FilterRegistrationBean<Filter> r = new FilterRegistrationBean<>((q,s,chain) -> {
            ((HttpServletResponse)s).addHeader("X-R3-Dispatch",q.getDispatcherType().name());
            chain.doFilter(q,s);
        });
        r.setOrder(12);
        r.addUrlPatterns("/dispatch","/error");
        return r;
    }

    @RestController @Profile("extra")
    public static class Routes {
        @GetMapping("/dispatch")
        public void dispatch(HttpServletResponse r) throws Exception { r.sendError(418, "edition"); }

        @GetMapping("/advice") public String advice() { throw new IllegalStateException("edition"); }

        @PostMapping("/list") public List<String> list(@RequestBody List<String> v) { return v; }
        @PostMapping("/map") public Map<String,Object> map(@RequestBody Map<String,Object> v) { return v; }
    }

    @RestControllerAdvice @Order(9) @Profile("extra")
    public static class First {
        @ExceptionHandler(IllegalStateException.class)
        public ResponseEntity<String> state() { return ResponseEntity.status(409).body("review-9"); }
    }
    @RestControllerAdvice @Order(20) @Profile("extra")
    public static class Last {
        @ExceptionHandler(IllegalStateException.class)
        public ResponseEntity<String> state() { return ResponseEntity.status(410).body("review-20"); }
    }

    public static class ReviewConverter extends StringHttpMessageConverter {}
    @Configuration @Profile("converter")
    public static class Converters { @Bean ReviewConverter reviewConverter() { return new ReviewConverter(); } }
}
