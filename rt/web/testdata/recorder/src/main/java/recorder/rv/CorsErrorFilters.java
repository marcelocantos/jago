// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.CrossOrigin;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * A preflight request that something denies with sendError: what the error
 * dispatch does with it. A filter answers /rv/corserr/filter/** with
 * sendError(code) before any mapping is looked at (as HTTP Basic's entry
 * point does), the handlers do it from inside; the mappings under "open"
 * have CORS configuration, those under "plain" have none. On the error
 * dispatch the request is the same one, with the error controller as its
 * handler (which has no CORS configuration of its own).
 */
@Configuration
@Profile("corserr")
public class CorsErrorFilters {
    @Bean
    public FilterRegistrationBean<Filter> corsErrorFilter() {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(new Filter() {
            @Override
            public void doFilter(ServletRequest req, ServletResponse res, FilterChain chain)
                    throws IOException, ServletException {
                String uri = ((HttpServletRequest) req).getRequestURI();
                if (uri.startsWith("/rv/corserr/filter/")) {
                    HttpServletResponse s = (HttpServletResponse) res;
                    s.setHeader("WWW-Authenticate", "Basic realm=\"recorder\"");
                    s.sendError(Integer.parseInt(uri.substring(uri.lastIndexOf('/') + 1)));
                    return;
                }
                chain.doFilter(req, res);
            }
        });
        reg.addUrlPatterns("/rv/corserr/filter/*");
        reg.setOrder(1);
        return reg;
    }

    @RestController
    @Profile("corserr")
    @RequestMapping("/rv/corserr")
    public static class Plain {
        @GetMapping("/plain/{code}")
        public void send(@PathVariable int code, HttpServletResponse res) throws IOException {
            res.sendError(code);
        }

        /** Mapped, never reached: the filter answers first. */
        @GetMapping("/filter/plain/{code}")
        public String filtered(@PathVariable int code) { return "unreachable"; }
    }

    @RestController
    @Profile("corserr")
    @CrossOrigin(origins = "https://app.example")
    @RequestMapping("/rv/corserr")
    public static class Open {
        @GetMapping("/open/{code}")
        public void send(@PathVariable int code, HttpServletResponse res) throws IOException {
            res.sendError(code);
        }

        @GetMapping("/filter/open/{code}")
        public String filtered(@PathVariable int code) { return "unreachable"; }
    }
}
