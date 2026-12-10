package review2;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.filter.OncePerRequestFilter;
import org.springframework.web.servlet.HandlerInterceptor;
import org.springframework.web.servlet.config.annotation.CorsRegistry;
import org.springframework.web.servlet.config.annotation.InterceptorRegistry;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;
import org.springframework.web.servlet.mvc.method.annotation.ResponseBodyAdvice;

/**
 * Extension points. A translated application that names these types
 * must be refused by name. If the runtime serves the controller
 * without the extension's effect, that is a silent miss.
 */
final class Ext {
    private Ext() {}

    @Component
    static class Gate implements HandlerInterceptor {
        @Override
        public boolean preHandle(HttpServletRequest request, HttpServletResponse response, Object handler) {
            response.setHeader("X-Gate", "yes");
            return true;
        }
    }

    @Component
    static class Setup implements WebMvcConfigurer {
        @Override
        public void addInterceptors(InterceptorRegistry registry) {
            registry.addInterceptor(new Gate());
        }

        @Override
        public void addCorsMappings(CorsRegistry registry) {
            registry.addMapping("/r2/cors/**").allowedOrigins("https://app.example");
        }
    }

    @Component
    static class Mark extends OncePerRequestFilter {
        @Override
        protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
                throws ServletException, IOException {
            response.setHeader("X-Mark", "yes");
            chain.doFilter(request, response);
        }
    }

    @Component
    static class BodyAdvice implements ResponseBodyAdvice<Object> {
        @Override
        public boolean supports(org.springframework.core.MethodParameter returnType,
                Class<? extends org.springframework.http.converter.HttpMessageConverter<?>> converterType) {
            return true;
        }

        @Override
        public Object beforeBodyWrite(Object body, org.springframework.core.MethodParameter returnType,
                org.springframework.http.MediaType selectedContentType,
                Class<? extends org.springframework.http.converter.HttpMessageConverter<?>> selectedConverterType,
                org.springframework.http.server.ServerHttpRequest request,
                org.springframework.http.server.ServerHttpResponse response) {
            response.getHeaders().add("X-Body-Advice", "yes");
            return body;
        }
    }

    @RestController
    @RequestMapping("/r2/ext")
    static class Api {
        @GetMapping("/ping")
        @org.springframework.web.bind.annotation.CrossOrigin(origins = "https://one.example")
        public String ping() { return "ping"; }

        @GetMapping("/patterns")
        @org.springframework.web.bind.annotation.CrossOrigin(originPatterns = "https://*.example")
        public String patterns() { return "patterns"; }

        @GetMapping("/boom")
        public String boom() { throw new Low("low"); }

        @GetMapping("/high")
        public String high() { throw new High("high"); }
    }

    static class Low extends RuntimeException { Low(String m) { super(m); } }
    static class High extends RuntimeException { High(String m) { super(m); } }

    @ControllerAdvice
    @Order(20)
    static class LowAdvice {
        @ExceptionHandler(Low.class)
        @ResponseStatus(HttpStatus.BAD_REQUEST)
        public String onLow(Low ex) { return "low:" + ex.getMessage(); }
    }

    @ControllerAdvice(basePackages = "review2")
    @Order(1)
    static class HighAdvice {
        @ExceptionHandler(High.class)
        public org.springframework.http.ResponseEntity<String> onHigh(High ex) {
            return org.springframework.http.ResponseEntity.status(418).body("high:" + ex.getMessage());
        }
    }

    @ControllerAdvice(assignableTypes = Ext.Api.class)
    static class AssignAdvice {
        @ExceptionHandler(Low.class)
        public org.springframework.http.ResponseEntity<String> onLow(Low ex) {
            return org.springframework.http.ResponseEntity.status(409).body("assign:" + ex.getMessage());
        }
    }
}
