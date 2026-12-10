// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.DispatcherType;
import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.boot.web.servlet.DelegatingFilterProxyRegistrationBean;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.stereotype.Component;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.filter.OncePerRequestFilter;

/**
 * Filters registered every way Boot knows, each appending its name and the
 * dispatcher type it saw to X-Dispatch, so that what a registration with
 * no dispatcher types means can be read from a response: a Filter bean and
 * a FilterRegistrationBean run for REQUEST, a OncePerRequestFilter for
 * every type (skipping the error dispatch by its own default), and so on.
 */
@Configuration
@Profile("dispatch")
public class DispatchFilters {
    static void mark(ServletRequest req, ServletResponse res, String name) {
        ((HttpServletResponse) res).addHeader("X-Dispatch", name + "=" + req.getDispatcherType());
    }

    static class Plain implements Filter {
        private final String name;
        Plain(String name) { this.name = name; }
        @Override
        public void doFilter(ServletRequest req, ServletResponse res, FilterChain chain)
                throws IOException, ServletException {
            mark(req, res, name);
            chain.doFilter(req, res);
        }
    }

    static class Once extends OncePerRequestFilter {
        private final String name;
        private final boolean errorAgain;
        Once(String name, boolean errorAgain) { this.name = name; this.errorAgain = errorAgain; }
        @Override
        protected boolean shouldNotFilterErrorDispatch() { return !errorAgain; }
        @Override
        protected void doFilterInternal(HttpServletRequest req, HttpServletResponse res, FilterChain chain)
                throws ServletException, IOException {
            mark(req, res, name);
            chain.doFilter(req, res);
        }
    }

    /** A Filter bean: registered by Boot for "/*". */
    @Bean
    @Order(31)
    public Filter dispatchPlainBean() { return new Plain("plain-bean"); }

    @Bean
    public FilterRegistrationBean<Filter> dispatchRegNoTypes() {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(new Plain("reg-no-types"));
        reg.setOrder(32);
        return reg;
    }

    @Bean
    public FilterRegistrationBean<Filter> dispatchRegErrorTypes() {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(new Plain("reg-request-error"));
        reg.setDispatcherTypes(DispatcherType.REQUEST, DispatcherType.ERROR);
        reg.setOrder(33);
        return reg;
    }

    @Bean
    @Order(34)
    public Filter dispatchOnceBean() { return new Once("once-bean", false); }

    @Bean
    public FilterRegistrationBean<Filter> dispatchOnceReg() {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(new Once("once-reg", false));
        reg.setOrder(35);
        return reg;
    }

    @Bean
    @Order(36)
    public Filter dispatchOnceAgainBean() { return new Once("once-error-again", true); }

    @Bean
    public FilterRegistrationBean<Filter> dispatchRegPatterns() {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(new Plain("reg-patterns"));
        reg.setDispatcherTypes(DispatcherType.REQUEST, DispatcherType.ERROR);
        reg.addUrlPatterns("/rv/dispatch/throw", "/error");
        reg.setOrder(38);
        return reg;
    }

    /** The target of the DelegatingFilterProxy, itself not registered. */
    @Bean
    public Filter dispatchTarget() { return new Plain("delegating-proxy"); }

    @Bean
    public FilterRegistrationBean<Filter> dispatchTargetOff(Filter dispatchTarget) {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(dispatchTarget);
        reg.setEnabled(false);
        return reg;
    }

    @Bean
    public DelegatingFilterProxyRegistrationBean dispatchProxy() {
        DelegatingFilterProxyRegistrationBean reg = new DelegatingFilterProxyRegistrationBean("dispatchTarget");
        reg.setOrder(37);
        return reg;
    }

    @RestController
    @Profile("dispatch")
    @RequestMapping("/rv/dispatch")
    public static class Controller {
        @GetMapping("/ok")
        public String ok() { return "ok"; }

        @GetMapping("/send-error")
        public void sendError(HttpServletResponse res) throws IOException { res.sendError(418, "edition"); }

        @GetMapping("/throw")
        public String boom() { throw new IllegalStateException("dispatch-boom"); }
    }
}
